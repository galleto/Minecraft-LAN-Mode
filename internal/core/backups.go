package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/backup"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// Backup es una copia del mundo guardada en la carpeta de la app.
type Backup struct {
	backup.Meta
	Path string
	Time time.Time
	Size int64
	Bad  bool // no se puede abrir
}

const (
	backupTime = "2006-01-02_15-04-05"
	restoreDir = ".restaurando"
	oldDir     = ".anterior"
)

// BackupsDir guarda las copias de todos los servidores, tambien las de los eliminados.
func (a *App) BackupsDir() string { return filepath.Join(a.dataDir, "backups") }

func (s *Server) backupsDir() string { return filepath.Join(s.app.BackupsDir(), s.id) }

// worldDirs son las carpetas del mundo: la principal y las que Paper guarda aparte.
func (s *Server) worldDirs() ([]string, error) {
	w, err := s.worldDir()
	if err != nil {
		return nil, err
	}
	dirs := []string{w}
	for suffix := range world.SplitDims {
		if st, err := os.Lstat(w + suffix); err == nil && st.IsDir() {
			dirs = append(dirs, w+suffix)
		}
	}
	return dirs, nil
}

// joinDims pone lo que Paper guarda aparte donde lo buscan los demas servidores.
// Quien llama ya ha copiado el mundo.
func (s *Server) joinDims() error {
	w, err := s.worldDir()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(w))
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(w)
	for suffix, dim := range world.SplitDims {
		from, to := filepath.Join(name+suffix, dim), filepath.Join(name, dim)
		if st, err := root.Lstat(from); err != nil || !st.IsDir() {
			continue
		}
		// Paper es quien uso el mundo por ultima vez: lo suyo es lo actual.
		if err := removeTree(root, to); err != nil {
			return err
		}
		if err := root.Rename(from, to); err != nil {
			return err
		}
		if err := removeTree(root, name+suffix); err != nil {
			return err
		}
	}
	return world.FromPaper(root, name)
}

// backupWorld copia el mundo, que nadie debe estar modificando.
func (s *Server) backupWorld(ctx context.Context, reason string) (string, error) {
	return s.backupFiles(ctx, reason, nil)
}

// backupFiles copia solo esos archivos; con nil, el mundo entero.
func (s *Server) backupFiles(ctx context.Context, reason string, files []backup.File) (string, error) {
	dirs, err := s.worldDirs()
	if err != nil {
		return "", err
	}
	set, err := s.Settings()
	if err != nil {
		return "", err
	}
	v := s.Snapshot()
	base := filepath.Join(s.backupsDir(), time.Now().Format(backupTime))
	dst := base + ".zip"
	for i := 2; ; i++ {
		if _, err := os.Stat(dst); err != nil {
			break // libre, o un fallo que explicara Create
		}
		dst = fmt.Sprintf("%s-%d.zip", base, i)
	}
	meta := backup.Meta{Reason: reason, Provider: v.Provider, Version: v.Version, NonPremium: set.NonPremium}
	if files != nil {
		err = backup.CreateFiles(ctx, files, dst, meta, s.copied)
	} else {
		err = backup.Create(ctx, dirs, dst, meta, s.copied)
	}
	if err != nil {
		return "", err
	}
	return dst, nil
}

func (s *Server) copied(done, total int64) {
	s.mu.Lock()
	if s.state == Working || s.saving != nil {
		s.done, s.total = done, total
	}
	s.mu.Unlock()
	s.changed()
}

// Backup copia el mundo ahora, tambien con gente jugando, y devuelve la ruta. Tarda lo
// que tarde la copia. Apagar el servidor la cancela.
func (s *Server) Backup() (string, error) {
	if !s.HasWorld() {
		return "", errors.New(idioma.T("este servidor todavía no tiene mundo; inícialo una vez"))
	}
	if s.Snapshot().State == Running {
		return s.backupOnline()
	}
	ctx, err := s.begin(idioma.T("Copiando el mundo"))
	if err != nil {
		return "", err
	}
	path, err := s.backupWorld(ctx, "")
	s.finish("", nil)
	if errors.Is(err, context.Canceled) {
		err = errors.New(idioma.T("copia cancelada"))
	}
	return path, err
}

var savedRE = regexp.MustCompile(logPrefix + `(?:System chat: )?Saved the game$`)

var saveTimeout = 2 * time.Minute

func (s *Server) backupOnline() (path string, err error) {
	resume := "save-on"
	if s.pure() {
		resume = "save resume"
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.mu.Lock()
	if s.state != Running || s.saving != nil {
		s.mu.Unlock()
		return "", errors.New(idioma.T("ya se está haciendo una copia"))
	}
	s.saving, s.done, s.total = cancel, 0, 0
	s.mu.Unlock()
	s.changed()
	defer func() {
		s.mu.Lock()
		s.saving = nil
		if s.state == Running {
			s.done, s.total = 0, 0
			io.WriteString(s.stdin, resume+"\n") // vuelve a guardar solo
		}
		s.mu.Unlock()
		s.changed()
	}()

	canceled := errors.New(idioma.T("la copia se canceló porque el servidor se apagó"))
	if s.pure() {
		files, err := s.bedrockFiles(ctx)
		if err == nil {
			path, err = s.backupFiles(ctx, "", files)
		}
		if errors.Is(err, context.Canceled) {
			err = canceled
		}
		return path, err
	}
	saved := make(chan struct{}, 1)
	defer s.app.Subscribe(func(e Event) {
		if e.Kind == EventLog && e.Server == s && savedRE.MatchString(logline.Clean(e.Line)) {
			select {
			case saved <- struct{}{}:
			default:
			}
		}
	})()
	// Sin guardado automatico, los archivos del mundo no cambian mientras se copian.
	for _, c := range []string{"save-off", "save-all flush"} {
		if err := s.Command(c); err != nil {
			return "", err
		}
	}
	select {
	case <-saved:
	case <-ctx.Done():
		return "", canceled
	case <-time.After(saveTimeout):
		return "", errors.New(idioma.T("el servidor no respondió al guardar; inténtalo otra vez"))
	}
	path, err = s.backupWorld(ctx, "")
	if errors.Is(err, context.Canceled) {
		err = canceled
	}
	return path, err
}

// Backups devuelve las copias de este servidor, de la mas nueva a la mas antigua.
func (s *Server) Backups() ([]Backup, error) {
	entries, err := os.ReadDir(s.backupsDir())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Backup
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".zip") {
			continue
		}
		b := Backup{Path: filepath.Join(s.backupsDir(), e.Name()), Time: info.ModTime(), Size: info.Size()}
		if len(e.Name()) >= len(backupTime) {
			if t, err := time.ParseInLocation(backupTime, e.Name()[:len(backupTime)], time.Local); err == nil {
				b.Time = t
			}
		}
		if b.Meta, err = backup.ReadMeta(b.Path); err != nil {
			b.Bad = true
		}
		out = append(out, b)
	}
	slices.SortStableFunc(out, func(a, b Backup) int {
		return cmp.Or(b.Time.Compare(a.Time), strings.Compare(b.Path, a.Path))
	})
	return out, nil
}

// Label dice cuando y por que se hizo la copia.
func (b Backup) Label() (when, what string) {
	months := [...]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}
	month := months[b.Time.Month()-1]
	if idioma.English() {
		month = b.Time.Format("Jan")
	}
	when = fmt.Sprintf("%d %s %d, %s", b.Time.Day(), month, b.Time.Year(), b.Time.Format("15:04"))
	what = b.Reason
	if what == "" {
		what = idioma.T("copia manual")
	}
	if b.Provider == "" {
		what = idioma.T("copia del mundo")
	}
	if b.Bad {
		what = idioma.T("dañada")
	}
	return when, what
}

// RestoreText explica lo que pasara al restaurar b.
func (s *Server) RestoreText(b Backup) string {
	when, _ := b.Label()
	v := s.Snapshot()
	text := idioma.T("El mundo volverá a como estaba el ") + when + "."
	if s.HasWorld() {
		text += idioma.T(" Lo jugado después se quita, pero antes se guarda una copia del mundo actual.")
	}
	if b.Provider != "" && !v.Pure() && (b.Provider != v.Provider || b.Version != v.Version) {
		name := b.Provider
		if p, err := provider.Get(b.Provider); err == nil {
			name = p.Name()
		}
		text += fmt.Sprintf(idioma.T("\n\nLa copia es de %s %s: el servidor volverá también a esa versión."), name, b.Version)
	}
	if set, err := s.Settings(); err == nil && b.Provider != "" && set.NonPremium != b.NonPremium {
		mode := "premium"
		if b.NonPremium {
			mode = idioma.T("no premium")
		}
		text += idioma.T("\n\nCuando se hizo, el servidor estaba en modo ") + mode + idioma.T(". Cambia ese ajuste para que los jugadores recuperen su inventario.")
	}
	return text
}

// ownBackup evita tocar nada que no sea una copia de este servidor.
func (s *Server) ownBackup(b Backup) error {
	if filepath.Dir(b.Path) != s.backupsDir() || !strings.EqualFold(filepath.Ext(b.Path), ".zip") {
		return errors.New(idioma.T("esa copia no es de este servidor"))
	}
	return nil
}

func (s *Server) DeleteBackup(b Backup) error {
	if err := s.ownBackup(b); err != nil {
		return err
	}
	return os.Remove(b.Path)
}

// Restore pone el mundo de una copia en segundo plano, con el servidor apagado. Antes
// copia el actual; si algo falla, el mundo se queda como estaba.
func (s *Server) Restore(b Backup) error {
	if err := s.ownBackup(b); err != nil {
		return err
	}
	if s.pure() != (b.Provider == provider.BedrockID) {
		return errors.New(idioma.T("esa copia es de la otra edición de Minecraft: los mundos de Java y de Bedrock son distintos"))
	}
	ctx, err := s.begin(idioma.T("Restaurando la copia"))
	if err != nil {
		return err
	}
	go func() { s.finish(s.restore(ctx, b)) }()
	return nil
}

func (s *Server) restore(ctx context.Context, b Backup) (message string, err error) {
	set, err := s.Settings()
	if err != nil {
		return "", err
	}
	target, err := s.worldDir()
	if err != nil {
		return "", err
	}
	if world.InUse(target) {
		return "", errors.New(idioma.T("otro programa tiene abierto el mundo de este servidor; ciérralo antes"))
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := removeTree(root, restoreDir); err != nil { // de un intento cortado
		return "", err
	}
	defer removeTree(root, restoreDir)
	main, err := backup.Extract(ctx, b.Path, filepath.Join(s.dir, restoreDir), s.copied)
	if err != nil {
		return "", err
	}
	if s.HasWorld() {
		s.say(idioma.T("Copiando el mundo actual"))
		if _, err := s.backupWorld(ctx, idioma.T("antes de restaurar otra copia")); err != nil {
			return "", fmt.Errorf(idioma.T("no se restauró nada porque falló la copia del mundo actual: %w"), err)
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.say(idioma.T("Restaurando la copia"))
	if err := s.swapWorld(root, target, main); err != nil {
		return "", fmt.Errorf(idioma.T("no se pudo restaurar; el mundo sigue como estaba: %w"), err)
	}

	when, _ := b.Label()
	message = idioma.T("Mundo restaurado: ") + when + "."
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	if _, err := provider.Get(b.Provider); err == nil && b.Version != "" && b.Provider != provider.BedrockID && (p.Provider != b.Provider || p.Version != b.Version) {
		if err := s.removeProgram(); err != nil {
			return "", err
		}
		p.Provider, p.Version, p.JavaMajor = b.Provider, b.Version, 0
		if err := s.saveProfile(p); err != nil {
			return "", err
		}
		message += idioma.T(" Vuelve a usar la versión ") + b.Version + "."
	}
	return message, s.write(set)
}

// swapWorld cambia las carpetas del mundo por las de restoreDir. Si falla, deshace.
func (s *Server) swapWorld(root *os.Root, target, main string) (err error) {
	level, err := filepath.Rel(s.dir, target)
	if err != nil {
		return err
	}
	if err := removeTree(root, oldDir); err != nil {
		return err
	}
	if err := root.Mkdir(oldDir, 0o755); err != nil {
		return err
	}
	if err := root.MkdirAll(filepath.Dir(level), 0o755); err != nil { // Bedrock usa worlds/
		return err
	}
	var undo [][2]string
	defer func() {
		if err != nil {
			for _, m := range slices.Backward(undo) {
				err = errors.Join(err, root.Rename(m[1], m[0]))
			}
		}
	}()
	move := func(from, to string) error {
		if _, err := root.Lstat(from); os.IsNotExist(err) {
			return nil
		}
		if err := root.Rename(from, to); err != nil {
			return err
		}
		undo = append(undo, [2]string{from, to})
		return nil
	}
	suffixes := []string{""}
	for x := range world.SplitDims {
		suffixes = append(suffixes, x)
	}
	for _, x := range suffixes {
		if err := move(level+x, filepath.Join(oldDir, "world"+x)); err != nil {
			return err
		}
		if err := move(filepath.Join(restoreDir, main+x), level+x); err != nil {
			return err
		}
	}
	removeTree(root, oldDir) // lo que quede ya esta en la copia; se reintenta otro dia
	return nil
}
