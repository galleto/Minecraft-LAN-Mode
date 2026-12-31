package firewall

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

const socketFilter = "/usr/libexec/ApplicationFirewall/socketfilterfw"

func check(ctx context.Context, t Target) Report {
	const name = "firewall de macOS"
	out, err := exec.CommandContext(ctx, socketFilter, "--getglobalstate").CombinedOutput()
	if err != nil {
		return Report{Unknown, name}
	}
	if strings.Contains(string(out), "disabled") {
		return Report{Open, name}
	}
	if out, err := exec.CommandContext(ctx, socketFilter, "--getblockall").CombinedOutput(); err == nil && strings.Contains(string(out), "enabled") {
		return Report{Blocked, name}
	}
	out, err = exec.CommandContext(ctx, socketFilter, "--getappblocked", t.Java).CombinedOutput()
	switch s := string(out); {
	case err != nil:
		return Report{Unknown, name}
	case strings.Contains(s, "permitted"):
		return Report{Open, name}
	case strings.Contains(s, "blocked"):
		return Report{Blocked, name}
	}
	return Report{Unknown, name} // macOS preguntara la primera vez
}

func Command(t Target) ([]string, error) {
	if t.Java == "" {
		return nil, errors.New(idioma.T("inicia antes el servidor"))
	}
	return []string{"sh", "-c", socketFilter + " --add " + quote(t.Java) + " && " + socketFilter + " --unblockapp " + quote(t.Java)}, nil
}

func elevated(t Target) ([]string, error) {
	argv, err := Command(t)
	if err != nil {
		return nil, err
	}
	script := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(argv[2])
	return []string{"osascript", "-e", `do shell script "` + script + `" with administrator privileges`}, nil
}

func denied(_ error, out string) bool { return strings.Contains(out, "-128") }
