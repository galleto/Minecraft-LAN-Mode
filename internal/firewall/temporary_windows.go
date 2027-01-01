package firewall

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

const (
	brieflyFlag = "--prueba-distancia"
	brieflyRule = "CraftEnCasa (prueba de conexión)"
	brieflyMax  = 41 * 24 * time.Hour // WaitForMultipleObjects no cuenta mas de 49 dias
)

func needsPermission() bool { return true }

// openBriefly abre la app otra vez con permiso. Esa copia pone la regla, avisa y espera a
// que la prueba termine, a que esta app se cierre o a que pase el tiempo; luego la quita.
func openBriefly(ctx context.Context, port int, limit time.Duration, program string, _ []string) (func(), error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if program == "" {
		program = exe
	}
	id := rand.Text()
	ready, err := event(id + "-listo")
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(ready)
	stop, err := event(id + "-fin")
	if err != nil {
		return nil, err
	}
	process, err := startAs(exe, strings.Join([]string{brieflyFlag, strconv.Itoa(port), strconv.Itoa(int(limit.Seconds())),
		strconv.Itoa(os.Getpid()), id, syscall.EscapeArg(longPath(program))}, " "))
	if err != nil {
		windows.CloseHandle(stop)
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return nil, ErrDenied
		}
		return nil, fmt.Errorf(idioma.T("no se pudo abrir el firewall: %w"), err)
	}
	release := func() {
		windows.SetEvent(stop)
		windows.WaitForSingleObject(process, 5000)
		windows.CloseHandle(process)
		windows.CloseHandle(stop)
	}
	for {
		s, err := windows.WaitForMultipleObjects([]windows.Handle{ready, process}, false, 200)
		switch {
		case s == windows.WAIT_OBJECT_0:
			return release, nil
		case s == windows.WAIT_OBJECT_0+1:
			var code uint32
			windows.GetExitCodeProcess(process, &code)
			release()
			return nil, fmt.Errorf(idioma.T("no se pudo abrir el firewall (código %#x)"), code)
		case s != uint32(windows.WAIT_TIMEOUT):
			release()
			return nil, err
		case ctx.Err() != nil:
			release()
			return nil, ctx.Err()
		}
	}
}

func eventName(name string) *uint16 {
	p, _ := windows.UTF16PtrFromString(`Local\CraftEnCasa-` + name)
	return p
}

func event(name string) (windows.Handle, error) {
	return windows.CreateEvent(nil, 1, 0, eventName(name))
}

func brieflyHelper(args []string) int {
	if len(args) != 5 {
		return 2
	}
	port, err := strconv.Atoi(args[0])
	secs, err2 := strconv.Atoi(args[1])
	pid, err3 := strconv.Atoi(args[2])
	id, exe := args[3], args[4]
	limit := time.Duration(secs) * time.Second
	own, _ := os.Executable()
	if err != nil || err2 != nil || err3 != nil || port < 1024 || port > 65535 || limit <= 0 || limit > brieflyMax ||
		pid <= 0 || !strings.EqualFold(longPath(own), exe) && !bedrockServer(exe) {
		return 2
	}
	const synchronize, modify = 0x100000, 0x2
	ready, err := windows.OpenEvent(modify, false, eventName(id+"-listo"))
	if err != nil {
		return 3
	}
	defer windows.CloseHandle(ready)
	wait := make([]windows.Handle, 0, 2)
	stop, err := windows.OpenEvent(synchronize, false, eventName(id+"-fin"))
	if err != nil {
		return 3
	}
	defer windows.CloseHandle(stop)
	wait = append(wait, stop)
	if parent, err := windows.OpenProcess(synchronize, false, uint32(pid)); err == nil {
		defer windows.CloseHandle(parent)
		wait = append(wait, parent)
	}
	name := ruleName(own, exe, port)
	defer withPolicy(func(policy *ole.IDispatch) error { return removeBriefly(policy, name) })
	if err := withPolicy(func(policy *ole.IDispatch) error { return addBriefly(policy, name, exe, port) }); err != nil {
		return 1
	}
	windows.SetEvent(ready)
	windows.WaitForMultipleObjects(wait, false, uint32(limit.Milliseconds()))
	return 0
}

// bedrockServer evita que se use el permiso para otro programa.
func bedrockServer(exe string) bool {
	info, err := os.Stat(exe)
	return err == nil && !info.IsDir() && filepath.IsAbs(exe) && strings.EqualFold(filepath.Base(exe), "bedrock_server.exe")
}

// ruleName: la prueba y cada servidor tienen la suya, para que cerrar una no cierre otra.
func ruleName(own, exe string, port int) string {
	if strings.EqualFold(longPath(own), exe) {
		return brieflyRule
	}
	return fmt.Sprintf("CraftEnCasa (a distancia, puerto %d)", port)
}

func removeBriefly(policy *ole.IDispatch, name string) error {
	v, err := oleutil.GetProperty(policy, "Rules")
	if err != nil {
		return err
	}
	defer v.Clear()
	_, err = oleutil.CallMethod(v.ToIDispatch(), "Remove", name)
	return err
}

func addBriefly(policy *ole.IDispatch, name, exe string, port int) error {
	removeBriefly(policy, name) // por si quedo de un apagon
	if err := unblock(policy, exe); err != nil {
		return err
	}
	v, err := oleutil.GetProperty(policy, "Rules")
	if err != nil {
		return err
	}
	defer v.Clear()
	return putRule(v.ToIDispatch(), name, "Entrada temporal desde internet. Se quita sola al terminar.", exe, hole{port, "tcp"}, "*")
}
