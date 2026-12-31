package firewall

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Usa la interfaz del propio Windows (HNetCfg). No se lanza PowerShell ni netsh: los
// antivirus desconfian de los programas que abren consolas ocultas.

const helperFlag = "--abrir-firewall"

func check(ctx context.Context, t Target) Report {
	const name = "firewall de Windows"
	t.Java = longPath(t.Java)
	done := make(chan State, 1)
	go func() {
		state := Unknown
		if err := withPolicy(func(policy *ole.IDispatch) error {
			p, err := readPolicy(policy)
			if err != nil {
				return err
			}
			var rules []winRule
			if err := eachRule(policy, func(d *ole.IDispatch) error {
				r, err := readRule(d)
				rules = append(rules, r)
				return err
			}); err != nil {
				return err
			}
			state = windowsState(p, rules, t)
			return nil
		}); err != nil {
			state = Unknown
		}
		done <- state
	}()
	select {
	case s := <-done:
		return Report{s, name}
	case <-ctx.Done():
		return Report{Unknown, name}
	}
}

// withPolicy prepara COM en un hilo propio y abre las reglas del firewall.
func withPolicy(f func(*ole.IDispatch) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const alreadyInitialized, otherMode = 1, 0x80010106
	var oe *ole.OleError
	switch err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); {
	case err == nil || errors.As(err, &oe) && oe.Code() == alreadyInitialized:
		defer ole.CoUninitialize()
	case oe != nil && oe.Code() == otherMode:
	default:
		return err
	}
	policy, err := create("HNetCfg.FwPolicy2")
	if err != nil {
		return err
	}
	defer policy.Release()
	return f(policy)
}

func create(id string) (*ole.IDispatch, error) {
	u, err := oleutil.CreateObject(id)
	if err != nil {
		return nil, err
	}
	defer u.Release()
	return u.QueryInterface(ole.IID_IDispatch)
}

func get(d *ole.IDispatch, name string, params ...any) (any, error) {
	v, err := oleutil.GetProperty(d, name, params...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	defer v.Clear()
	return v.Value(), nil
}

// reader junta el primer error para no comprobar cada propiedad.
type reader struct {
	d   *ole.IDispatch
	err error
}

func (r *reader) value(name string, params ...any) any {
	if r.err != nil {
		return nil
	}
	v, err := get(r.d, name, params...)
	r.err = err
	return v
}

func (r *reader) num(name string, params ...any) int {
	n, ok := r.value(name, params...).(int32)
	if !ok && r.err == nil {
		r.err = errors.New(name + idioma.T(": no es un número"))
	}
	return int(n)
}

func (r *reader) flag(name string, params ...any) bool {
	b, ok := r.value(name, params...).(bool)
	if !ok && r.err == nil {
		r.err = errors.New(name + idioma.T(": no es sí o no"))
	}
	return b
}

func (r *reader) text(name string) string {
	s, _ := r.value(name).(string) // vacio si la regla no lo usa
	return s
}

func readPolicy(d *ole.IDispatch) (winPolicy, error) {
	r := reader{d: d}
	p := winPolicy{profiles: r.num("CurrentProfileTypes"), open: true}
	for _, x := range []int32{1, 2, 4} { // dominio, privada y publica
		if p.profiles&int(x) == 0 || !r.flag("FirewallEnabled", x) {
			continue
		}
		p.on = true
		if r.flag("BlockAllInboundTraffic", x) {
			p.blockAll = true
		}
		if r.num("DefaultInboundAction", x) != 1 {
			p.open = false
		}
	}
	return p, r.err
}

func eachRule(policy *ole.IDispatch, f func(*ole.IDispatch) error) error {
	v, err := oleutil.GetProperty(policy, "Rules")
	if err != nil {
		return err
	}
	defer v.Clear()
	return oleutil.ForEach(v.ToIDispatch(), func(item *ole.VARIANT) error {
		defer item.Clear()
		d := item.ToIDispatch()
		if d == nil {
			return errors.New(idioma.T("regla ilegible"))
		}
		return f(d)
	})
}

func readRule(d *ole.IDispatch) (winRule, error) {
	r := reader{d: d}
	w := winRule{inbound: r.num("Direction") == 1, enabled: r.flag("Enabled")}
	if !w.inbound || !w.enabled || r.err != nil {
		return w, r.err // el resto no importa
	}
	w.allow = r.num("Action") == 1
	w.protocol = r.num("Protocol")
	w.profiles = r.num("Profiles")
	w.program = program(r.text("ApplicationName"))
	w.service = r.text("ServiceName")
	if w.protocol == 6 || w.protocol == 17 {
		w.ports = r.text("LocalPorts")
	}
	w.remote = r.text("RemoteAddresses")
	if v, err := get(d, "LocalAppPackageId"); err == nil { // no existe en Windows antiguos
		w.pkg, _ = v.(string)
	}
	return w, r.err
}

// program quita variables como %SystemRoot%.
func program(p string) string {
	if full, err := registry.ExpandString(p); err == nil {
		return full
	}
	return p
}

// allowRule necesita permiso de administrador. Apaga los bloqueos que deja Windows si
// alguien pulso "Cancelar" en su aviso, y solo permite la red local.
func allowRule(t Target) error {
	t.Java = longPath(t.Java)
	return withPolicy(func(policy *ole.IDispatch) error {
		if err := unblock(policy, t.Java); err != nil {
			return err
		}
		v, err := oleutil.GetProperty(policy, "Rules")
		if err != nil {
			return err
		}
		defer v.Clear()
		rules := v.ToIDispatch()
		// La regla que ponia la app con su nombre anterior; si no existe no importa.
		oleutil.CallMethod(rules, "Remove", fmt.Sprintf("Minecraft LAN Mode (puerto %d)", t.Port))
		for _, h := range t.holes() {
			if err := addRule(rules, t, h); err != nil {
				return err
			}
		}
		return nil
	})
}

// unblock apaga los bloqueos de un programa. No los borra: Windows borra por nombre, y
// otro programa puede tener una regla que se llame igual.
func unblock(policy *ole.IDispatch, exe string) error {
	return eachRule(policy, func(d *ole.IDispatch) error {
		w, err := readRule(d)
		if err != nil || !w.inbound || !w.enabled || w.allow || !strings.EqualFold(w.program, exe) {
			return err
		}
		_, err = oleutil.PutProperty(d, "Enabled", false)
		return err
	})
}

func addRule(rules *ole.IDispatch, t Target, h hole) error {
	name := fmt.Sprintf("CraftEnCasa (puerto %d %s)", h.port, strings.ToUpper(h.proto))
	oleutil.CallMethod(rules, "Remove", name) // sin permiso falla Add
	return putRule(rules, name, "Deja entrar a los amigos de la red local al servidor de Minecraft.", t.Java, h, "LocalSubnet")
}

func putRule(rules *ole.IDispatch, name, about, exe string, h hole, from string) error {
	rule, err := create("HNetCfg.FWRule")
	if err != nil {
		return err
	}
	defer rule.Release()
	for _, p := range []struct {
		name  string
		value any
	}{
		{"Name", name},
		{"Description", about},
		{"ApplicationName", exe},
		{"Protocol", int32(h.number())}, // antes que los puertos
		{"LocalPorts", strconv.Itoa(h.port)},
		{"RemoteAddresses", from},
		{"Direction", int32(1)},
		{"Action", int32(1)},
		{"Profiles", int32(allProfiles)},
		{"Enabled", true},
	} {
		if _, err := oleutil.PutProperty(rule, p.name, p.value); err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}
	}
	_, err = oleutil.CallMethod(rules, "Add", rule)
	return err
}

// Helper atiende a la copia de la app que se abre con permiso de administrador: cambia
// solo esa regla y termina. Devuelve false si la app se abrio normal.
func Helper(args []string) (code int, ok bool) {
	if len(args) > 0 && args[0] == brieflyFlag {
		return brieflyHelper(args[1:]), true
	}
	if len(args) == 0 || args[0] != helperFlag {
		return 0, false
	}
	if len(args) != 4 {
		return 2, true
	}
	port, err := strconv.Atoi(args[1])
	bedrock, err2 := strconv.Atoi(args[2])
	java := args[3]
	info, statErr := os.Stat(java)
	if err != nil || err2 != nil || port < 1 || port > 65535 || bedrock < 0 || bedrock > 65535 ||
		statErr != nil || info.IsDir() || !filepath.IsAbs(java) {
		return 2, true
	}
	if err := allowRule(Target{Port: port, Bedrock: bedrock, Java: java}); err != nil {
		var oe *ole.OleError
		if errors.As(err, &oe) && oe.Code() != 0 {
			return int(int32(oe.Code())), true
		}
		return 1, true
	}
	return 0, true
}

type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	hwnd       windows.Handle
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instApp    windows.Handle
	idList     uintptr
	class      *uint16
	keyClass   windows.Handle
	hotKey     uint32
	icon       windows.Handle
	process    windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// allow vuelve a abrir la app con el aviso de permiso de Windows, solo para la regla.
func allow(ctx context.Context, t Target) error {
	if t.Java == "" {
		return errors.New(idioma.T("inicia antes el servidor"))
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	java, err := filepath.Abs(t.Java)
	if err != nil {
		return err
	}
	params := strings.Join([]string{helperFlag, strconv.Itoa(t.Port), strconv.Itoa(t.Bedrock), syscall.EscapeArg(java)}, " ")
	code, err := runAs(ctx, exe, params)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return ErrDenied
	}
	if err != nil {
		return fmt.Errorf(idioma.T("no se pudo cambiar el firewall: %w"), err)
	}
	if code != 0 {
		return fmt.Errorf(idioma.T("no se pudo cambiar el firewall (código %#x)"), code)
	}
	return nil
}

func runAs(ctx context.Context, exe, params string) (uint32, error) {
	process, err := startAs(exe, params)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(process)
	for {
		s, err := windows.WaitForSingleObject(process, 200)
		if s == windows.WAIT_OBJECT_0 {
			break
		}
		if s != uint32(windows.WAIT_TIMEOUT) {
			return 0, err
		}
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
	}
	var code uint32
	err = windows.GetExitCodeProcess(process, &code)
	return code, err
}

// startAs abre exe con el aviso de permiso de Windows. Quien llama cierra el proceso.
func startAs(exe, params string) (windows.Handle, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err == nil {
		defer ole.CoUninitialize()
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	args, err := windows.UTF16PtrFromString(params)
	if err != nil {
		return 0, err
	}
	const noCloseProcess, noAsync = 0x40, 0x100
	info := shellExecuteInfo{mask: noCloseProcess | noAsync, verb: verb, file: file, parameters: args, show: windows.SW_HIDE}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0, err
	}
	if info.process == 0 {
		return 0, errors.New(idioma.T("Windows no abrió la app con permiso"))
	}
	return info.process, nil
}

// Command no se usa en Windows: el permiso se pide siempre con su propia ventana.
func Command(Target) ([]string, error) {
	return nil, errors.New(idioma.T("en Windows el permiso se pide en una ventana"))
}
