package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/scottkw/portty/internal/sftptab"
)

// kinds is what an invented app says of the files it opens in this role: by kind, or by "ext:" or "os:".
func kinds(role string, of ...string) string {
	lists := map[string][]string{}
	for _, k := range of {
		key := "LSItemContentTypes"
		if ext, ok := strings.CutPrefix(k, "ext:"); ok {
			key, k = "CFBundleTypeExtensions", ext
		} else if code, ok := strings.CutPrefix(k, "os:"); ok {
			key, k = "CFBundleTypeOSTypes", code
		}
		lists[key] = append(lists[key], "<string>"+k+"</string>")
	}
	s := "<dict><key>CFBundleTypeRole</key><string>" + role + "</string>"
	for key, list := range lists {
		s += "<key>" + key + "</key><array>" + strings.Join(list, "") + "</array>"
	}
	return s + "</dict>"
}

// inventedApp makes a bundle that says this of itself. Nothing in it could be started.
func inventedApp(t *testing.T, dir, name, id string, types ...string) string {
	t.Helper()
	app := filepath.Join(dir, name+".app")
	if err := os.MkdirAll(filepath.Join(app, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>` + id +
		`</string><key>CFBundleDocumentTypes</key><array>` + strings.Join(types, "") + `</array></dict></plist>`
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	return app
}

// macDefault makes path the Mac's app for text, "" for none, and records what is opened, and where.
func macDefault(t *testing.T, path string) (opened *[][2]string) {
	t.Helper()
	oldApp, oldOpen := defaultAppFunc, openInAppFunc
	t.Cleanup(func() { defaultAppFunc, openInAppFunc = oldApp, oldOpen })
	opened = &[][2]string{}
	defaultAppFunc = func() (string, error) {
		if path == "" {
			return "", errNoTextApp
		}
		return path, nil
	}
	openInAppFunc = func(app, file string) error { *opened = append(*opened, [2]string{app, file}); return nil }
	return opened
}

// picks lets the file panel answer with path.
func picks(t *testing.T, app *App, path string, err error) {
	app.openFileDialogFunc = func(_ context.Context, o wailsruntime.OpenDialogOptions) (string, error) {
		if o.DefaultDirectory != "/Applications" || len(o.Filters) != 0 || o.TreatPackagesAsDirectories {
			t.Errorf("the panel: %+v", o)
		}
		return path, err
	}
}

func TestEditorApp_Kinds(t *testing.T) {
	dir := t.TempDir()
	const text = "public.plain-text"
	for i, c := range []struct {
		what, id string
		types    []string
		ok       bool
	}{
		{"an editor for plain text", "com.example.a", []string{kinds("Editor", text)}, true},
		{"an editor for all text", "com.example.a", []string{kinds("Editor", "public.source-code", "public.text")}, true},
		{"an editor for everything", "com.example.a", []string{kinds("Editor", "public.data")}, true},
		{"an editor for everything, by ending", "com.example.a", []string{kinds("Editor", "ext:*")}, true},
		{"an editor for txt, by ending", "com.example.a", []string{kinds("Viewer", "ext:png"), kinds("Editor", "ext:TXT", "ext:md")}, true},
		{"an editor for text, by type", "com.example.a", []string{kinds("Editor", "os:TEXT")}, true},
		{"TextEdit's own words", "com.example.a", []string{kinds("Editor", "public.text"), kinds("Viewer", "public.data")}, true},
		{"a viewer", "com.example.a", []string{kinds("Viewer", text)}, false},
		{"a shell", "com.example.a", []string{kinds("Shell", text)}, false},
		{"Notes' own words: a viewer for text, whatever it edits else", "com.example.a", []string{kinds("Viewer", "public.text"), kinds("Editor", "public.data", "public.directory")}, false},
		{"an editor for something else", "com.example.a", []string{kinds("Editor", "public.html", "public.png")}, false},
		{"endings that don't count beside kinds", "com.example.a", []string{kinds("Editor", "public.png", "ext:txt")}, false},
		{"nothing", "com.example.a", nil, false},
		{"no bundle ID", "", []string{kinds("Editor", text)}, false},
		{"macOS's Terminal", "com.apple.Terminal", []string{kinds("Editor", text)}, false},
		{"the same in other letters", "COM.APPLE.terminal", []string{kinds("Editor", text)}, false},
		{"Warp, which does say so", "dev.warp.Warp-Stable", []string{kinds("Editor", text)}, false},
		{"a Ghostty of its developers", "com.mitchellh.ghostty.debug", []string{kinds("Editor", text)}, false},
		{"Portty", "app.portty.Portty", []string{kinds("Editor", text)}, false},
		{"one whose ID only begins like a terminal's", "com.apple.TerminalNotes", []string{kinds("Editor", text)}, true},
	} {
		if id, ok := editsText(inventedApp(t, dir, fmt.Sprint("App ", i), c.id, c.types...)); ok != c.ok || ok && id != c.id {
			t.Errorf("%s: %q, %v", c.what, id, ok)
		}
	}
	for _, id := range terminals {
		if _, ok := editsText(inventedApp(t, dir, "Terminal", id, kinds("Editor", text))); ok {
			t.Errorf("%s can edit text", id)
		}
	}

	good := inventedApp(t, dir, "Good", "com.example.good", kinds("Editor", text))
	for what, change := range map[string]func(app string) string{
		"a folder": func(app string) string { _ = os.RemoveAll(filepath.Join(app, "Contents")); return app },
		"no app by its name": func(app string) string {
			other := strings.TrimSuffix(app, ".app") + ".bundle"
			if err := os.Rename(app, other); err != nil {
				t.Fatal(err)
			}
			return other
		},
		"damaged": func(app string) string { return withPlist(t, app, "<plist><dict><key>") },
		"a list":  func(app string) string { return withPlist(t, app, `<plist version="1.0"><array/></plist>`) },
		"no kinds": func(app string) string {
			return withPlist(t, app, `<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.example.a</string><key>CFBundleDocumentTypes</key><string>x</string></dict></plist>`)
		},
		"wrong kinds": func(app string) string {
			return withPlist(t, app, `<plist version="1.0"><dict><key>CFBundleIdentifier</key><integer>1</integer><key>CFBundleDocumentTypes</key><array><string>x</string><dict><key>CFBundleTypeRole</key><integer>1</integer><key>LSItemContentTypes</key><array><integer>1</integer></array></dict></array></dict></plist>`)
		},
		"nothing there": func(app string) string { return app + "x.app" },
		"no path":       func(string) string { return "" },
	} {
		path := change(inventedApp(t, t.TempDir(), "Bad", "com.example.bad", kinds("Editor", text)))
		if _, ok := editsText(path); ok {
			t.Errorf("%s can edit text", what)
		}
	}
	link := filepath.Join(dir, "Link.app") // to a terminal: what it leads to counts
	if err := os.Symlink(filepath.Join(dir, "Terminal.app"), link); err != nil {
		t.Fatal(err)
	}
	if _, ok := editsText(link); ok {
		t.Error("a link to a terminal can edit text")
	}
	if id, ok := editsText(good); !ok || id != "com.example.good" {
		t.Errorf("%q, %v", id, ok)
	}
}

func withPlist(t *testing.T, app, plist string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestEditorApp_Choose(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	macs := inventedApp(t, dir, "Macs", "com.example.macs", kinds("Editor", "public.text"))
	mine := inventedApp(t, dir, "Mine", "com.example.mine", kinds("Editor", "ext:txt"))
	viewer := inventedApp(t, dir, "Viewer", "com.example.viewer", kinds("Viewer", "public.text"))
	terminal := inventedApp(t, dir, "Terminal", "com.apple.Terminal", kinds("Editor", "public.text"))
	macDefault(t, macs)
	app := &App{}
	is := func(when string, got, want EditorApp) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %+v", when, got)
		}
		if want.Error = ""; app.SFTPEditorApp() != want {
			t.Errorf("%s, asked again: %+v", when, app.SFTPEditorApp())
		}
		if name := app.SFTPTextApp(); name != want.Name {
			t.Errorf("%s: the menu names %q", when, name)
		}
	}
	is("at first", app.SFTPEditorApp(), EditorApp{Name: "Macs"})
	picks(t, app, "", nil)
	is("cancelled", app.ChooseSFTPEditorApp(), EditorApp{Name: "Macs"})
	picks(t, app, viewer, nil)
	is("a viewer", app.ChooseSFTPEditorApp(), EditorApp{Name: "Macs", Error: "Viewer can't edit text files. Choose a text editor."})
	picks(t, app, terminal, nil)
	is("a terminal", app.ChooseSFTPEditorApp(), EditorApp{Name: "Macs", Error: "Terminal can't edit text files. Choose a text editor."})
	picks(t, app, filepath.Join(viewer, "Contents", "Info.plist"), nil)
	is("a file that is no app", app.ChooseSFTPEditorApp(), EditorApp{Name: "Macs", Error: "Info can't edit text files. Choose a text editor."})
	if _, err := os.Stat(editorAppFile()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a refused app was stored: %v", err)
	}
	picks(t, app, mine, nil)
	is("chosen", app.ChooseSFTPEditorApp(), EditorApp{Name: "Mine", Chosen: true})
	picks(t, app, terminal, nil)
	is("a terminal instead", app.ChooseSFTPEditorApp(), EditorApp{Name: "Mine", Chosen: true, Error: "Terminal can't edit text files. Choose a text editor."})
	picks(t, app, "", errors.New("no panel"))
	is("no panel", app.ChooseSFTPEditorApp(), EditorApp{Name: "Mine", Chosen: true})

	at := filepath.Dir(editorAppFile())
	if err := os.Chmod(at, 0o500); err != nil {
		t.Fatal(err)
	}
	picks(t, app, macs, nil)
	const no = "Couldn't save the choice: you don't have permission."
	is("can't be written", app.ChooseSFTPEditorApp(), EditorApp{Name: "Mine", Chosen: true, Error: no})
	is("can't be removed", app.ResetSFTPEditorApp(), EditorApp{Name: "Mine", Chosen: true, Error: no})
	if err := os.Chmod(at, 0o700); err != nil {
		t.Fatal(err)
	}
	is("back to the default", app.ResetSFTPEditorApp(), EditorApp{Name: "Macs"})
	is("once more", app.ResetSFTPEditorApp(), EditorApp{Name: "Macs"})

	for _, name := range []string{"SFTPEditorApp", "ChooseSFTPEditorApp", "ResetSFTPEditorApp"} { // no path from the page
		if m, ok := reflect.TypeFor[*App]().MethodByName(name); !ok || m.Type.NumIn() != 1 {
			t.Errorf("%s: %v", name, m.Type)
		}
	}
}

// The check is the same whenever an app is asked for a file, not only in Settings.
func TestEditorApp_Missing(t *testing.T) {
	app, _ := sftpApp(t)
	app.emitEventFunc = func(string, any) {}
	dir := t.TempDir()
	macs := inventedApp(t, dir, "Macs", "com.example.macs", kinds("Editor", "public.text"))
	mine := inventedApp(t, dir, "Mine", "com.example.mine", kinds("Editor", "public.text"))
	opened := macDefault(t, macs)
	tab, serverDir, _, _ := editing(t, app)
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(serverDir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	folder := app.OpenSFTPFolder(tab, "server", sftptab.Where{Typed: serverDir}).Folder
	open := func(name string) sftptab.Opened {
		t.Helper()
		*opened = nil
		return app.OpenSFTPFile(tab, folder.ID, folder.Items[slices.IndexFunc(folder.Items, func(i sftptab.Item) bool { return i.Name == name })].ID, "app")
	}
	picks(t, app, mine, nil)
	if now := app.ChooseSFTPEditorApp(); now.Error != "" {
		t.Fatalf("%+v", now)
	}
	if o := open("a.txt"); o.Problem.Code != "" || len(*opened) != 1 || (*opened)[0][0] != mine {
		t.Fatalf("%+v, opened %q", o, *opened)
	}
	gone := func(when string) {
		t.Helper()
		if now := app.SFTPEditorApp(); now != (EditorApp{Name: "Mine", Chosen: true, Missing: true}) {
			t.Errorf("%s: %+v", when, now)
		}
		if name := app.SFTPTextApp(); name != "Mine" {
			t.Errorf("%s: the menu names %q", when, name)
		}
		for _, name := range []string{"a.txt", "b.txt"} { // open there already, and not
			if o := open(name); o.Problem.Code != "app_gone" || o.App != "Mine" || o.Edit != nil || len(*opened) != 0 {
				t.Errorf("%s, %s: %+v, opened %q", when, name, o, *opened)
			}
		}
	}
	if err := os.RemoveAll(mine); err != nil {
		t.Fatal(err)
	}
	gone("removed")
	inventedApp(t, dir, "Mine", "com.example.other", kinds("Editor", "public.text"))
	gone("another app at its place")
	inventedApp(t, dir, "Mine", "com.example.mine", kinds("Shell", "public.text"))
	gone("it edits text no more")
	inventedApp(t, dir, "Mine", "com.example.mine", kinds("Editor", "public.text"))
	if o := open("a.txt"); o.Problem.Code != "" || len(*opened) != 1 || (*opened)[0][0] != mine {
		t.Errorf("it is back: %+v, opened %q", o, *opened)
	}

	// A file that is open there stays there; another one goes to the new choice.
	picks(t, app, macs, nil)
	app.ChooseSFTPEditorApp()
	if o := open("a.txt"); o.App != "Mine" || len(*opened) != 1 || (*opened)[0][0] != mine {
		t.Errorf("%+v, opened %q", o, *opened)
	}
	if o := open("b.txt"); o.App != "Macs" || len(*opened) != 1 || (*opened)[0][0] != macs {
		t.Errorf("%+v, opened %q", o, *opened)
	}
}

func TestEditorApp_Default(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	for what, path := range map[string]string{
		"none":          "",
		"a terminal":    inventedApp(t, dir, "Terminal", "com.googlecode.iterm2", kinds("Editor", "public.text")),
		"a viewer":      inventedApp(t, dir, "Viewer", "com.example.viewer", kinds("Viewer", "public.text")),
		"a damaged one": withPlist(t, inventedApp(t, dir, "Bad", "com.example.bad"), "x"),
	} {
		macDefault(t, path)
		app := &App{}
		if a, p := textApp(); p.Code != "no_app" || a != (sftptab.MacApp{}) {
			t.Errorf("%s: %+v, %+v", what, a, p)
		}
		if now := app.SFTPEditorApp(); now != (EditorApp{}) || app.SFTPTextApp() != "" {
			t.Errorf("%s: %+v, %q", what, now, app.SFTPTextApp())
		}
	}
}

func TestEditorApp_File(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	macs := inventedApp(t, dir, "Macs", "com.example.macs", kinds("Editor", "public.text"))
	mine := inventedApp(t, dir, "Mine", "com.example.mine", kinds("Editor", "public.text"))
	macDefault(t, macs)
	app := &App{}
	for _, damaged := range []string{"", "{", "null", "[]", `{"path":"","bundle":"com.example.mine"}`, `{"path":"Mine.app","bundle":"com.example.mine"}`, `{"path":"` + mine + `"}`} {
		if err := os.WriteFile(editorAppFile(), []byte(damaged), 0o600); err != nil {
			t.Fatal(err)
		}
		if now := app.SFTPEditorApp(); now != (EditorApp{Name: "Macs"}) {
			t.Errorf("%q: %+v", damaged, now)
		}
		if b, err := os.ReadFile(editorAppFile()); err != nil || string(b) != damaged {
			t.Errorf("%q is %q, %v", damaged, b, err)
		}
	}
	before, err := os.Stat(editorAppFile())
	if err != nil {
		t.Fatal(err)
	}
	picks(t, app, mine, nil)
	if now := app.ChooseSFTPEditorApp(); now != (EditorApp{Name: "Mine", Chosen: true}) {
		t.Errorf("%+v", now)
	}
	after, err := os.Stat(editorAppFile())
	if err != nil || after.Mode().Perm() != 0o600 || os.SameFile(before, after) { // another file took its place in one step
		t.Errorf("%v, %v", after, err)
	}
	var has map[string]string
	b, err := os.ReadFile(editorAppFile())
	if err == nil {
		err = json.Unmarshal(b, &has)
	}
	if err != nil || !reflect.DeepEqual(has, map[string]string{"path": mine, "bundle": "com.example.mine"}) {
		t.Errorf("%q, %v", has, err)
	}
	if left, err := filepath.Glob(editorAppFile() + "?*"); err != nil || len(left) != 0 {
		t.Errorf("%q, %v", left, err)
	}
}

// Settings counts the copies that nobody watches, and removes them. What changed stays, as an edit.
func TestEditorApp_Copies(t *testing.T) {
	app, _ := sftpApp(t)
	app.emitEventFunc = func(string, any) {}
	tab, dir, _, _ := editing(t, app, "a.conf", "b.conf")
	macDefault(t, inventedApp(t, t.TempDir(), "Macs", "com.example.macs", kinds("Editor", "public.text")))
	folder := app.OpenSFTPFolder(tab, "server", sftptab.Where{Typed: dir}).Folder
	copies := map[string]string{}
	for _, item := range folder.Items {
		o := app.OpenSFTPFile(tab, folder.ID, item.ID, "app")
		if o.Edit == nil {
			t.Fatalf("%+v", o)
		}
		copies[item.Name] = filepath.Join(editsDir(), o.Edit.ID, "copy", item.Name)
		if now := app.SFTPEditorApp(); now.Copies != len(copies)-1 {
			t.Errorf("%s is watched: %+v", item.Name, now)
		}
		app.StopSFTPEdit(o.Edit.ID)
	}
	want := EditorApp{Name: "Macs", Copies: 2, Bytes: 8}
	if now := app.SFTPEditorApp(); now != want {
		t.Errorf("%+v", now)
	}
	if err := os.WriteFile(copies["b.conf"], []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(copies["a.conf"]), 0o500); err != nil {
		t.Fatal(err)
	}
	now := app.RemoveSFTPCopies()
	if err := os.Chmod(filepath.Dir(copies["a.conf"]), 0o700); err != nil {
		t.Fatal(err)
	}
	if now.Error != "Couldn't remove all copies: you don't have permission." || now.Name != "Macs" {
		t.Errorf("%+v", now)
	}
	if now := app.RemoveSFTPCopies(); now != (EditorApp{Name: "Macs"}) {
		t.Errorf("%+v", now)
	}
	if b, err := os.ReadFile(copies["b.conf"]); err != nil || string(b) != "mine\n" {
		t.Errorf("%q, %v", b, err)
	}
	if all := app.SFTPEdits(); len(all) != 1 || all[0].Name != "b.conf" || all[0].State != sftptab.EditKept {
		t.Errorf("%+v", all)
	}
	if _, err := os.Stat(filepath.Dir(copies["a.conf"])); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%v", err)
	}
}
