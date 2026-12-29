package relay

// Phase 28 (SSHT-09): a hub is locked until the engine marks it as the user's
// own shell, so nothing another program prints can open a file or a port of
// this Mac.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHub_LockedByDefault(t *testing.T) {
	file := pcWrite(t, t.TempDir(), "note.txt", []byte("hello\n"))
	output := "Serving on http://localhost:8000/\r\n" + file + "\r\n"

	// Not cwdHub: that one is marked.
	fresh := NewHub("new", strings.NewReader(""), io.Discard, DefaultScrollbackBytes, nil)
	resizeHub(t, fresh, 200, 24)
	feedHubs(output, 4096, fresh)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close(); _ = r.Close() })
	orig := NewHub("locked", r, io.Discard, DefaultScrollbackBytes, nil)
	// A marked hub that is handed over must still arrive locked: the lock is
	// not part of the state, the engine decides it again.
	orig.MarkShell()
	resizeHub(t, orig, 200, 24)
	feedHubs(output, 4096, orig)
	freezeIdle(t, orig)
	st, err := orig.Export()
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	imported, err := NewHubFromState(gobRoundTrip(t, st), nil, io.Discard, nil)
	if err != nil {
		t.Fatalf("NewHubFromState: %v", err)
	}

	for name, hub := range map[string]*Hub{"new": fresh, "from state": imported} {
		ch := pcSeam(hub)
		sub, _ := previewSub()
		if hub.Join(sub, 0, false).PathClick {
			t.Errorf("%s: locked hub offers path clicks", name)
		}
		if hub.PathClick(sub, []byte(file)) {
			t.Errorf("%s: locked hub started a path click", name)
		}
		if hub.PortPrinted(8000) {
			t.Errorf("%s: locked hub reports a printed port", name)
		}
		hub.MarkShell()
		if !hub.Join(sub, 0, false).PathClick {
			t.Errorf("%s: shell hub offers no path clicks", name)
		}
		pcClick(t, hub, ch, sub, file)
		if !hub.PortPrinted(8000) {
			t.Errorf("%s: shell hub does not report the printed port", name)
		}
	}
}

// The replay meta says "locked" to every viewer of a locked session, one that
// can't write included, and nothing to the viewers of a shell.
func TestHub_ReplayMetaSSH(t *testing.T) {
	hub := NewHub("meta", strings.NewReader(""), io.Discard, DefaultScrollbackBytes, nil)
	for _, shell := range []bool{false, true} {
		if shell {
			hub.MarkShell()
		}
		for _, readOnly := range []bool{false, true} {
			sub, _ := previewSub()
			sub.ReadOnly = readOnly
			meta := string(hub.Join(sub, 0, false).Frames()[0][1:])
			if got := strings.Contains(meta, `"ssh":true`); got == shell {
				t.Errorf("shell %v, read-only %v: replay meta %s", shell, readOnly, meta)
			}
			if shell && strings.Contains(meta, "ssh") {
				t.Errorf("shell replay meta holds an ssh key: %s", meta)
			}
		}
	}
}

// parseProduct calls fn for every Go file of the product, tests left out.
func parseProduct(t *testing.T, fn func(rel string, f *ast.File)) {
	t.Helper()
	const root = "../.."
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if path != root && (strings.HasPrefix(n, ".") || n == "spike" || n == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		fn(filepath.ToSlash(rel), f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Only the engine (and the browser-test fixture) may unlock a hub, and no
// product code may set the spawn command that the engine takes for a shell.
func TestMarkShell_OnlyTheEngine(t *testing.T) {
	var marks []string
	parseProduct(t, func(rel string, f *ast.File) {
		ast.Inspect(f, func(n ast.Node) bool {
			switch sel, _ := n.(*ast.SelectorExpr); {
			case sel == nil:
			case sel.Sel.Name == "MarkShell":
				marks = append(marks, rel)
			case sel.Sel.Name == "SetSpawnCommandForTest":
				t.Errorf("%s calls SetSpawnCommandForTest", rel)
			}
			return true
		})
	})
	slices.Sort(marks)
	want := []string{"cmd/playwright-fixture/main.go", "internal/daemon/engine.go"}
	if got := slices.Compact(marks); !slices.Equal(got, want) {
		t.Errorf("MarkShell is called from %v, want exactly %v", got, want)
	}
}

// A read pump that builds its own absorber would let clipboard replies through
// in a locked session: only Hub.NewInputAbsorber builds one.
func TestLockdown_NoBareAbsorber(t *testing.T) {
	const name = "InputAbsorber"
	named := func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.Ident:
			return x.Name == name
		case *ast.SelectorExpr:
			return x.Sel.Name == name
		}
		return false
	}
	built := 0
	parseProduct(t, func(rel string, f *ast.File) {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.StarExpr:
				return !named(x.X) // a pointer type builds nothing
			case *ast.TypeSpec:
				if x.Name.Name == name {
					return false
				}
			case *ast.Ident:
				if x.Name != name {
					break
				}
				if rel != "internal/relay/hub.go" {
					t.Errorf("%s builds or holds an %s", rel, name)
				}
				built++
			}
			return true
		})
	})
	if built != 1 {
		t.Errorf("%s is built %d times, want once", name, built)
	}
}
