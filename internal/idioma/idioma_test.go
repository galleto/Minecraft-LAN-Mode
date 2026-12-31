package idioma

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Lo que se escribe igual en los dos idiomas.
var same = map[string]bool{"no": true}

var verbs = regexp.MustCompile(`%[#+.0-9]*[a-zA-Z%]`)

// TestComplete revisa que cada texto del codigo tenga su traduccion y que encaje igual.
func TestComplete(t *testing.T) {
	used := map[string]bool{}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (fn.Sel.Name != "T" && fn.Sel.Name != "Error") {
				return true
			}
			if x, ok := fn.X.(*ast.Ident); !ok || x.Name != "idioma" {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok {
				s, _ := strconv.Unquote(lit.Value)
				used[s] = true
				if english[s] == "" && !same[s] {
					t.Errorf("%s: falta en ingles %q", set.Position(lit.Pos()), s)
				}
			}
			return true
		})
		return nil
	})
	if err != nil || len(used) < 900 {
		t.Fatal(len(used), err)
	}
	edge := func(s string) string {
		return s[:len(s)-len(strings.TrimLeft(s, " "))] + "|" + s[len(strings.TrimRight(s, " ")):]
	}
	for es, en := range english {
		if a, b := verbs.FindAllString(es, -1), verbs.FindAllString(en, -1); strings.Join(a, " ") != strings.Join(b, " ") {
			t.Errorf("%q y %q no llevan los mismos datos", es, en)
		}
		if a, b := edge(es), edge(en); a != b && !strings.HasSuffix(es, "   ") {
			t.Errorf("%q y %q no llevan los mismos espacios", es, en)
		}
	}
}

func TestSwitch(t *testing.T) {
	defer SetEnglish(false)
	err := Error("no se dio permiso, así que el firewall sigue igual")
	if T("Jugadores") != "Jugadores" || Other() != "English" || !strings.HasPrefix(err.Error(), "no se dio") {
		t.Error("de fabrica tiene que ser español")
	}
	SetEnglish(true)
	if T("Jugadores") != "Players" || T("Servidor de Ana") != "Servidor de Ana" || Other() != "Español" || !strings.HasPrefix(err.Error(), "permission") {
		t.Error("no cambió a inglés")
	}
}
