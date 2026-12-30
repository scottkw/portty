package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The rule for every navigation of the window (31-01): only Portty's own page in the page, only a
// preview's blob: in a frame.
func TestNavigation_Rule(t *testing.T) {
	for url, want := range map[string][2]bool{ // page, frame
		"wails://wails/":                       {true, false},
		"wails://wails/#x":                     {true, false},
		"wails://wails/?a=b":                   {true, false},
		"wails://wails.localhost:34115/":       {true, false},
		"wails://wails":                        {false, false},
		"wails://wails.localhost/":             {false, false},
		"wails://wails.localhost:/":            {false, false},
		"wails://wails.localhost:80@evil/":     {false, false},
		"wails://wails@evil/":                  {false, false},
		"wails://wails.evil/":                  {false, false},
		"wails://other/":                       {false, false},
		"https://example.com/":                 {false, false},
		"http://127.0.0.1:7799/":               {false, false},
		"http://wails/":                        {false, false},
		"file:///etc/hosts":                    {false, false},
		"data:text/html,x":                     {false, false},
		"javascript:alert(1)":                  {false, false},
		"blob:wails://wails/0b9c":              {false, true},
		"about:blank":                          {false, true},
		"about:srcdoc":                         {false, false},
		"":                                     {false, false},
		"%zz":                                  {false, false},
		"https://example.com/#wails://wails/":  {false, false},
		"\nwails://wails/":                     {false, false},
		"https://example.com/\nwails://wails/": {false, false},
	} {
		if got := [2]bool{mayNavigate(url, true), mayNavigate(url, false)}; got != want {
			t.Errorf("mayNavigate(%q) page, frame = %v, want %v", url, got, want)
		}
	}
}

// Wails brings no rule of its own (an update that does fails here, and the two have to be
// reconciled), and guardNavigation adds Portty's to the class that Wails makes the delegate.
// A test binary has no web view, so another class stands in for it.
func TestNavigation_Installed(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/wailsapp/wails/v2").Output()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "internal/frontend/desktop/darwin/WailsContext.m"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(src); !strings.Contains(s, "@implementation "+navigationDelegate) || !strings.Contains(s, "setNavigationDelegate:self") || strings.Contains(s, "decidePolicyForNavigation") {
		t.Fatal("Wails' navigation delegate changed: reconcile it with navigation_darwin.m")
	}

	was := navigationDelegate
	t.Cleanup(func() { navigationDelegate = was; navigationGuarded.Store(false) })
	navigationDelegate = "PorttyNoSuchClass"
	if guardNavigation() || navigationGuarded.Load() {
		t.Fatal("the rule counts as installed without a class to carry it")
	}
	navigationDelegate = "NSUndoManager"
	for i := range 2 {
		if !guardNavigation() || !navigationGuarded.Load() {
			t.Fatalf("call %d: the rule isn't installed", i+1)
		}
	}
}

// WebKit asks a delegate only once which methods it has, so the rule comes before the web view.
func TestNavigation_BeforeRun(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var guard, run token.Pos
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "runGUI" {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch x := c.Fun.(type) {
			case *ast.Ident:
				if x.Name == "guardNavigation" {
					guard = c.Pos()
				}
			case *ast.SelectorExpr:
				if p, ok := x.X.(*ast.Ident); ok && p.Name == "wails" && x.Sel.Name == "Run" {
					run = c.Pos()
				}
			}
			return true
		})
	}
	if guard == 0 || run == 0 || guard > run {
		t.Fatalf("runGUI must call guardNavigation before wails.Run (at %d and %d)", guard, run)
	}
}
