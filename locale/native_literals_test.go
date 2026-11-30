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

// nativeLiteralNodes follows common text-building expressions without treating catalogue ids
// passed to locale.T/TL as user-facing literals.
func nativeLiteralNodes(expr ast.Expr) []*ast.BasicLit {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			return []*ast.BasicLit{e}
		}
	case *ast.BinaryExpr:
		return append(nativeLiteralNodes(e.X), nativeLiteralNodes(e.Y)...)
	case *ast.ParenExpr:
		return nativeLiteralNodes(e.X)
	case *ast.CallExpr:
		if f, ok := e.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "Sprintf" {
			if pkg, ok := f.X.(*ast.Ident); ok && pkg.Name == "fmt" {
				var out []*ast.BasicLit
				for _, a := range e.Args {
					out = append(out, nativeLiteralNodes(a)...)
				}
				return out
			}
		}
	}
	return nil
}

func nativeTextExpressions(node ast.Node) []ast.Expr {
	if k, ok := node.(*ast.KeyValueExpr); ok {
		if key, ok := k.Key.(*ast.Ident); ok && key.Name == "Title" {
			return []ast.Expr{k.Value}
		}
	}
	if c, ok := node.(*ast.CallExpr); ok {
		if f, ok := c.Fun.(*ast.SelectorExpr); ok {
			switch f.Sel.Name {
			case "SetText", "SetTitle", "SetToolTip", "MessageBox", "UTF16PtrFromString", "StringToUTF16Ptr":
				return c.Args
			}
		}
	}
	return nil
}

// Native literals reviewed for C2. Values are OS identifiers, shell verbs or brand names;
// selftest driver files are excluded explicitly, as they are test fixtures, not product UI.
func TestNativeLiteralArguments(t *testing.T) {
	allowed := map[string]string{
		"ui/webview/cmd/hostprobe/main_windows.go|hostprobe": "diagnostic tool title",
		"main.go|Local\\supcua-v2-instance":                  "OS mutex identifier",
		"ui/overlay.go|supcua_overlay":                       "OS window class",
		"ui/overlay.go|supcua-v2 Overlay":                    "brand window name",
		"ui/webview/runtime_windows.go|#32770":               "OS dialog class",
		"ui/webview/runtime_windows.go|open":                 "ShellExecute verb",
		"ui/webview/ui_windows.go|supcua_webview_host":       "OS window class",
	}
	seen := map[string]bool{}
	fs := token.NewFileSet()
	check := func(path string) {
		f, err := parser.ParseFile(fs, filepath.Join("..", path), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			for _, expr := range nativeTextExpressions(n) {
				for _, v := range nativeLiteralNodes(expr) {
					value, _ := strconv.Unquote(v.Value)
					key := path + "|" + value
					if _, ok := allowed[key]; !ok {
						t.Errorf("%s: unlocalised native text %q", fs.Position(v.Pos()), value)
					} else {
						seen[key] = true
					}
				}
			}
			return true
		})
	}
	roots, err := filepath.Glob("../*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range roots {
		if !strings.HasSuffix(p, "_test.go") {
			check(filepath.Base(p))
		}
	}
	err = filepath.WalkDir("../ui", func(path string, d os.DirEntry, err error) error {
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

func TestNativeLiteralExpressionCoverage(t *testing.T) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "startup_language.go", `package main
func f(){
 w.SetText("literal"+value)
 w.SetTitle(fmt.Sprintf("title %s",value))
 _=Window{Title:"composite"}
 w.SetText(locale.T("tray.exit"))
}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	ast.Inspect(f, func(n ast.Node) bool {
		for _, expr := range nativeTextExpressions(n) {
			for _, v := range nativeLiteralNodes(expr) {
				s, _ := strconv.Unquote(v.Value)
				values = append(values, s)
			}
		}
		return true
	})
	if strings.Join(values, "|") != "literal|title %s|composite" {
		t.Fatalf("found=%v", values)
	}
}
