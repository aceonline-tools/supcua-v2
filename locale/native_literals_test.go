package locale

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Native literals reviewed for C2. Values are OS identifiers, shell verbs or brand names;
// selftest driver files are excluded explicitly, as they are test fixtures, not product UI.
func TestNativeLiteralArguments(t *testing.T) {
	allowed := map[string]string{
		"main.go|Local\\supcua-v2-instance":            "OS mutex identifier",
		"ui/overlay.go|supcua_overlay":                 "OS window class",
		"ui/overlay.go|supcua-v2 Overlay":              "brand window name",
		"ui/webview/runtime_windows.go|#32770":         "OS dialog class",
		"ui/webview/runtime_windows.go|open":           "ShellExecute verb",
		"ui/webview/ui_windows.go|supcua_webview_host": "OS window class",
	}
	seen := map[string]bool{}
	fs := token.NewFileSet()
	check := func(path string) {
		f, err := parser.ParseFile(fs, filepath.Join("..", path), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			s, ok := c.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch s.Sel.Name {
			case "SetText", "SetToolTip", "MessageBox", "UTF16PtrFromString", "StringToUTF16Ptr":
			default:
				return true
			}
			for _, arg := range c.Args {
				v, ok := arg.(*ast.BasicLit)
				if !ok || v.Kind != token.STRING {
					continue
				}
				value, _ := strconv.Unquote(v.Value)
				key := path + "|" + value
				if _, ok := allowed[key]; !ok {
					t.Errorf("%s: unlocalised %s argument %q", fs.Position(v.Pos()), s.Sel.Name, value)
				} else {
					seen[key] = true
				}
			}
			return true
		})
	}
	check("main.go")
	err := filepath.WalkDir("../ui", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		p := filepath.ToSlash(path)
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") && !strings.Contains(p, "selftest") {
			check(strings.TrimPrefix(p, "../"))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for k := range allowed {
		if !seen[k] {
			t.Errorf("stale native literal allowance: %s", k)
		}
	}
}
