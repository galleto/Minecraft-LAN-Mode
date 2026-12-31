package core

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestReportIsAnonymous(t *testing.T) {
	a, s := newTestServer(t, "26.4.1")
	home, _ := os.UserHomeDir()
	for _, l := range []string{
		"[10:00:00] [Server thread/INFO]: UUID of player Ana_99 is 00000000-1111-2222-3333-444444444444",
		"[10:00:00] [Server thread/INFO]: Ana_99[/192.168.1.77:50123] logged in with entity id 5 at (1.0, 2.0, 3.0)",
		"[10:00:01] [Server thread/INFO]: Ana_99 joined the game",
		"[10:00:02] [Server thread/INFO]: <Ana_99> mi clave es 1234",
		"[10:00:03] [Server thread/ERROR]: no se pudo leer " + home + "/x.dat con Ana_99",
		"[10:00:04] [Server thread/INFO]: Ana_99 left the game",
		"[10:00:05] [Server thread/INFO]: escribe a ana@correo.com o a fe80::1a2b:3c4d",
		"[10:00:06] [Server thread/INFO]: Geyser started on 0.0.0.0:19132 version 2.13.0",
	} {
		s.addLine(l, DefaultSettings())
	}
	r := a.Report(s, "no abre")
	for _, no := range []string{"Ana_99", "192.168.1.77", "1234", home, "444444444444", "ana@", "fe80"} {
		if strings.Contains(r, no) {
			t.Errorf("sale %q en:\n%s", no, r)
		}
	}
	for _, yes := range []string{"no abre", "vanilla 26.4.1", "(nombre) joined the game", "~/x.dat", "0.0.0.0:19132 version 2.13.0", "[10:00:04]"} {
		if !strings.Contains(r, yes) {
			t.Errorf("falta %q en:\n%s", yes, r)
		}
	}
	if r := a.Report(nil, ""); !strings.Contains(r, "Equipo") || strings.Contains(r, "Servidor**") {
		t.Error(r)
	}
}

func TestIssueURL(t *testing.T) {
	long := "**Qué pasó**\nañ\n```\n" + strings.Repeat("vieja ñ\n", 3000) + "última\n```\n"
	link := IssueURL(long)
	u, err := url.Parse(link)
	if err != nil || len(link) > maxIssueURL {
		t.Fatal(len(link), err)
	}
	if b := u.Query().Get("body"); !strings.HasPrefix(b, "**Qué pasó**\nañ") || !strings.HasSuffix(b, "última\n```\n") {
		t.Error(b)
	}
	if len(IssueURL(strings.Repeat("ñ", 9000))) > maxIssueURL {
		t.Error("sin consola tampoco debe pasarse")
	}
}
