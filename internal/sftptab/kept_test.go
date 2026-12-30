package sftptab

// Phase 31 (FILE-04 to FILE-06): edits that aren't on their server, after a new start and beside their
// tab: listed, uploaded, saved elsewhere, discarded. Every file is an invented one.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// crashed is what a Portty leaves that was killed with an edit of each file: the server has "one\n", and
// this Mac "mine\n". ids are by name.
func crashed(t *testing.T, names ...string) (dir, edits string, ids map[string]string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	ids = map[string]string{}
	for _, name := range names {
		write(t, filepath.Join(dir, name), "one\n")
	}
	tab, _, f := opener(t, dir)
	for _, name := range names {
		ids[name] = openText(t, tab, f, name).Edit.ID
		if p := tab.tabs.DraftEdit(ids[name], "mine\n"); p.Code != "" {
			t.Fatalf("%+v", p)
		}
	}
	edits = filepath.Join(t.TempDir(), "edits") // the dead one's own folder isn't touched any more
	must(t, os.CopyFS(edits, os.DirFS(tab.tabs.EditsDir)))
	return dir, edits, ids
}

// started is a new Portty over edits, without a tab.
func started(t *testing.T, edits string) *Tabs {
	t.Helper()
	tabs := newTabs(t)
	tabs.EditsDir = edits
	t.Cleanup(tabs.CloseAll)
	return tabs
}

// signIn opens a tab of a connection, whose link is up for this server.
func signIn(t *testing.T, tabs *Tabs, conn, identity string, on func(byte) verdict) (*Tab, *server) {
	t.Helper()
	tab, srv := tabs.Open(sshconn.Target{Host: "h"}, conn, t.TempDir()), startServer(t)
	srv.remote.identity = identity
	srv.hook(on)
	tab.up(srv.remote, nil)
	return tab, srv
}

// gaveUp is a sign-in that the user cancels.
func gaveUp(tab *Tab) {
	tab.mu.Lock()
	tab.state.Link = LinkConnecting
	tab.mu.Unlock()
	tab.over(false, sshconn.SFTPError{Kind: sshconn.SFTPCancelled})
}

func listed(tabs *Tabs, id string) bool {
	return slices.ContainsFunc(tabs.Edits(), func(e Edit) bool { return e.ID == id })
}

// rewrite changes the record of an edit that no Portty has open.
func rewrite(t *testing.T, edits, id string, how func(*record)) {
	t.Helper()
	file := filepath.Join(edits, id, "edit.json")
	var r record
	must(t, json.Unmarshal([]byte(content(t, file)), &r))
	how(&r)
	b, err := json.Marshal(r)
	must(t, err)
	must(t, os.WriteFile(file, b, 0o600))
}

func TestKept_List(t *testing.T) {
	t.Parallel()
	dir, edits, ids := crashed(t, "a.conf", "clean", "cut", "damaged", "deleted")
	connections := t.TempDir()
	conn, err := sshconn.OpenCatalog(connections).Save(sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	must(t, err)
	for name, id := range ids {
		rewrite(t, edits, id, func(r *record) {
			if name != "deleted" {
				r.Conn = "id:" + conn
			}
			switch name {
			case "clean":
				r.Quiet = hashOf([]byte("mine\n"))
			case "cut":
				r.Sending = &sending{hashOf([]byte("mine\n")), true}
			}
		})
	}
	bad := filepath.Join(edits, ids["damaged"], "edit.json")
	whole := content(t, bad)
	must(t, os.WriteFile(bad, []byte(whole[:20]), 0o600))
	was := tree(t, filepath.Join(edits, ids["damaged"]))

	tabs := started(t, edits)
	tabs.Connections = connections
	var told [][]Edit
	tabs.EmitEdits = func(all []Edit) { told = append(told, all) }
	if all := tabs.Edits(); len(all) != 4 || listed(tabs, ids["clean"]) || snap(t, filepath.Join(edits, ids["clean"])) != "nothing" {
		t.Errorf("%+v", all)
	}
	e := editOf(t, tabs, ids["a.conf"])
	if e.State != EditKept || e.Tab != "" || e.Name != "a.conf" || e.Path != filepath.Join(dir, "a.conf") || e.Server != "h" || e.Conn != "id:"+conn ||
		time.Since(time.UnixMilli(e.Edited)) > time.Minute || e.Cut || e.Gone || e.Unreadable != "" {
		t.Errorf("%+v", e)
	}
	if e := editOf(t, tabs, ids["cut"]); !e.Cut || e.Gone {
		t.Errorf("%+v", e)
	}
	if e := editOf(t, tabs, ids["deleted"]); !e.Gone || e.State != EditKept {
		t.Errorf("%+v", e)
	}
	if e := editOf(t, tabs, ids["damaged"]); e.Unreadable != "what Portty noted about it is damaged" || !slices.Equal(tree(t, filepath.Join(edits, e.ID)), was) {
		t.Errorf("%+v", e)
	}
	if conn := tabs.UploadEdit(ids["deleted"]); conn != "" {
		t.Errorf("an edit of a deleted connection was sent to %q", conn)
	}
	if conn := tabs.UploadEdit(ids["damaged"]); conn != "" {
		t.Errorf("an edit that can't be read was sent to %q", conn)
	}

	// It is looked at again each time: the copy can be read by now, and the connection be deleted.
	must(t, os.WriteFile(bad, []byte(whole), 0o600))
	must(t, sshconn.OpenCatalog(connections).Delete(conn))
	told = nil
	if e := editOf(t, tabs, ids["damaged"]); e.Unreadable != "" || e.Name != "damaged" || !e.Gone || len(told) == 0 {
		t.Errorf("%+v, told %d times", e, len(told))
	}
	if e := editOf(t, tabs, ids["a.conf"]); !e.Gone {
		t.Errorf("%+v", e)
	}
	// A list that can't be read says nothing about anybody.
	must(t, os.WriteFile(sshconn.OpenCatalog(connections).Path(), []byte("{"), 0o600))
	other := started(t, edits)
	other.Connections = connections
	if e := editOf(t, other, ids["a.conf"]); e.Gone {
		t.Errorf("%+v", e)
	}
}

func TestKept_NoConnection(t *testing.T) {
	t.Parallel()
	var names []string
	for i := range 10 {
		names = append(names, fmt.Sprintf("file %d", i))
	}
	dir, edits, _ := crashed(t, names...)
	tabs := started(t, edits)
	asked := func(kind byte) verdict { t.Errorf("the server was asked for %d", kind); return pass }
	if n := len(tabs.Edits()); n != 10 {
		t.Errorf("%d edits", n)
	}
	tab, srv := signIn(t, tabs, "id:c1", "me@one:22", asked)
	tab.queue.working.Wait()
	for _, e := range tabs.Edits() {
		if e.State != EditKept || content(t, filepath.Join(dir, e.Name)) != "one\n" {
			t.Errorf("%+v", e)
		}
	}
	srv.hook(nil)
}

func TestKept_Upload(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		before bool // the tab is there when Upload is pressed
	}{"with its tab open": {true}, "without one": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, edits, ids := crashed(t, "a", "b")
			tabs := started(t, edits)
			if c.before {
				signIn(t, tabs, "id:c2", "me@one:22", nil) // of another connection
				signIn(t, tabs, "id:c1", "me@one:22", nil)
			}
			if conn := tabs.UploadEdit(ids["a"]); conn != "id:c1" {
				t.Errorf("%q", conn)
			}
			if !c.before {
				if e := editOf(t, tabs, ids["a"]); e.State != EditKept {
					t.Errorf("%+v", e)
				}
				other, _ := signIn(t, tabs, "id:c2", "me@one:22", nil)
				other.queue.working.Wait()
				if got := content(t, filepath.Join(dir, "a")); got != "one\n" {
					t.Errorf("another connection's tab uploaded it: %q", got)
				}
				signIn(t, tabs, "id:c1", "me@one:22", nil)
			}
			testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(tabs, ids["a"]) }, "still listed")
			if got := content(t, filepath.Join(dir, "a")); got != "mine\n" || !slices.Equal(inside(t, edits), []string{ids["b"]}) {
				t.Errorf("%q, %q", got, inside(t, edits))
			}
			if e := editOf(t, tabs, ids["b"]); e.State != EditKept || content(t, filepath.Join(dir, "b")) != "one\n" {
				t.Errorf("the other one: %+v", e)
			}
		})
	}

	for name, over := range map[string]func(*Tabs, *Tab){
		"the sign-in is given up": func(_ *Tabs, tab *Tab) { gaveUp(tab) },
		"the tab is closed":       func(tabs *Tabs, tab *Tab) { tabs.Close(tab.ID) },
		"no tab can be opened":    func(tabs *Tabs, _ *Tab) { tabs.GiveUp("id:c1") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, edits, ids := crashed(t, "a")
			tabs := started(t, edits)
			tab := tabs.Open(sshconn.Target{Host: "h"}, "id:c1", t.TempDir())
			tabs.UploadEdit(ids["a"])
			over(tabs, tab)
			next, srv := signIn(t, tabs, "id:c1", "me@one:22", func(kind byte) verdict { t.Errorf("the server was asked for %d", kind); return pass })
			next.queue.working.Wait()
			if e := editOf(t, tabs, ids["a"]); e.State != EditKept || e.Reason != "" {
				t.Errorf("%+v", e)
			}
			srv.hook(nil)
		})
	}

	// It fails, and stays with its reason; a lost link is made up for by the next one, and what is on this Mac goes, also newer text.
	t.Run("not at once", func(t *testing.T) {
		t.Parallel()
		dir, edits, ids := crashed(t, "a")
		tabs, id, file := started(t, edits), ids["a"], filepath.Join(dir, "a")
		tab, _ := signIn(t, tabs, "id:c1", "me@one:22", nil)
		must(t, os.Chmod(file, 0o400))
		tabs.UploadEdit(id)
		if e := idle(t, tabs, id); e.State != EditFailed || e.Reason != "you don't have permission" || e.Tab != "" {
			t.Errorf("%+v", e)
		}
		must(t, os.Chmod(file, 0o600))
		again := startServer(t)
		again.remote.identity = "me@one:22"
		again.hold(reqWrite, "")
		tab.up(again.remote, nil)
		tab.queue.working.Wait()
		if e := editOf(t, tabs, id); e.State != EditFailed || content(t, file) != "one\n" {
			t.Errorf("it tried again by itself: %+v", e)
		}
		tabs.UploadEdit(id)
		again.waiting(t, 1)
		if tabs.UploadEdit(id) != "id:c1" { // once more does nothing
			t.Error("another connection")
		}
		again.kill()
		tab.over(false, errLost)
		if e := idle(t, tabs, id); e.State != EditFailed || e.Reason != "the connection was lost" {
			t.Errorf("%+v", e)
		}
		if p := tabs.DraftEdit(id, "mine, newer\n"); p.Code != "" { // as from an editor that closed just now
			t.Errorf("%+v", p)
		}
		last := startServer(t)
		last.remote.identity = "me@one:22"
		tab.up(last.remote, nil)
		tab.queue.working.Wait()
		if e := editOf(t, tabs, id); e.State != EditKept || content(t, file) != "mine\n" {
			t.Errorf("%+v, %q", e, content(t, file))
		}
		tabs.UploadEdit(id)
		testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(tabs, id) }, "still listed")
		if content(t, file) != "mine, newer\n" {
			t.Errorf("%q", content(t, file))
		}
	})
}

func TestKept_OtherServer(t *testing.T) {
	t.Parallel()
	dir, edits, ids := crashed(t, "app.conf") // the second server has the same file
	tabs, id := started(t, edits), ids["app.conf"]
	tab, srv := signIn(t, tabs, "id:c1", "me@two:22", func(kind byte) verdict { t.Errorf("the other server was asked for %d", kind); return pass })
	tabs.UploadEdit(id)
	tab.queue.working.Wait()
	if e := editOf(t, tabs, id); e.State != EditFailed || e.Reason != "this connection leads to another server now" {
		t.Errorf("%+v", e)
	}
	to := filepath.Join(t.TempDir(), "mine.conf")
	if c := tabs.SaveEditCopy(id, to); c != (EditCopy{Name: "mine.conf"}) || content(t, to) != "mine\n" {
		t.Errorf("%+v", c)
	}
	if p := tabs.DiscardEdit(id); p != (Problem{}) || listed(tabs, id) {
		t.Errorf("%+v", p)
	}
	srv.hook(nil)
	if content(t, filepath.Join(dir, "app.conf")) != "one\n" {
		t.Error("written")
	}
}

func TestKept_SaveCopy(t *testing.T) {
	t.Parallel()
	_, edits, ids := crashed(t, "run.sh")
	tabs, id, to := started(t, edits), ids["run.sh"], t.TempDir()
	was := tree(t, edits)
	at := func(name string) string { return filepath.Join(to, name) }
	put(t, at("old.sh"), "#!/bin/sh\n", 0o755)
	for _, name := range []string{"new.sh", "old.sh"} {
		if c := tabs.SaveEditCopy(id, at(name)); c != (EditCopy{Name: name}) {
			t.Errorf("%+v", c)
		}
		if info, err := os.Stat(at(name)); err != nil || info.Mode() != 0o600 || content(t, at(name)) != "mine\n" || !marked(at(name)) {
			t.Errorf("%s: %v, %v", name, info, err)
		}
	}
	if e := editOf(t, tabs, id); e.State != EditKept || !slices.Equal(tree(t, edits), was) {
		t.Errorf("%+v", e)
	}

	must(t, os.Remove(at("new.sh")))
	put(t, at("old.sh"), "theirs\n", 0o644)
	before := snap(t, at("old.sh"))
	must(t, os.Chmod(to, 0o500))
	for _, name := range []string{"new.sh", "old.sh", "nowhere/new.sh"} {
		if c := tabs.SaveEditCopy(id, at(name)); c.Name != "" || c.Problem.Code != "failed" || c.Problem.Reason == "" || strings.Contains(c.Problem.Reason, to) {
			t.Errorf("%s: %+v", name, c)
		}
	}
	must(t, os.Chmod(to, 0o700))
	if snap(t, at("old.sh")) != before || !slices.Equal(inside(t, to), []string{"old.sh"}) || !listed(tabs, id) {
		t.Errorf("%q, %+v", inside(t, to), tabs.Edits())
	}
	if c := tabs.SaveEditCopy("nope", at("x")); c.Problem.Code == "" {
		t.Error("a copy of nothing")
	}

	must(t, os.Remove(filepath.Join(edits, id, "text")))
	bad := started(t, edits)
	if c := bad.SaveEditCopy(id, at("x")); c.Problem.Code == "" || !slices.Equal(inside(t, to), []string{"old.sh"}) {
		t.Errorf("a copy of what can't be read: %+v", c)
	}
}

func TestKept_Discard(t *testing.T) {
	t.Parallel()
	dir, edits, ids := crashed(t, "a", "damaged", "waits", "goes up")
	must(t, os.WriteFile(filepath.Join(edits, ids["damaged"], "edit.json"), nil, 0o600))
	tabs := started(t, edits)
	for _, name := range []string{"a", "damaged"} {
		if p := tabs.DiscardEdit(ids[name]); p != (Problem{}) || listed(tabs, ids[name]) || snap(t, filepath.Join(edits, ids[name])) != "nothing" {
			t.Errorf("%s: %+v", name, p)
		}
	}
	if p := tabs.DiscardEdit(ids["a"]); p != (Problem{}) { // it is gone, as asked
		t.Errorf("%+v", p)
	}
	tab, srv := signIn(t, tabs, "id:c1", "me@one:22", nil)

	// Of what is in use, nothing goes.
	keeps := func(what, id string) {
		t.Helper()
		if p := tabs.DiscardEdit(id); p.Code != "failed" || !listed(tabs, id) || content(t, filepath.Join(edits, id, "text")) == "" {
			t.Errorf("%s: %+v", what, p)
		}
	}
	srv.hold(reqWrite, "")
	tabs.UploadEdit(ids["goes up"])
	srv.waiting(t, 1)
	keeps("being uploaded", ids["goes up"])
	srv.hold(0xFF, "")
	srv.release(t, "")
	testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(tabs, ids["goes up"]) }, "still listed")

	write(t, filepath.Join(dir, "open"), "one\n")
	open := openText(t, tab, goServer(t, tab, Where{Typed: dir}), "open").Edit.ID
	keeps("open in an editor", open)

	// A question goes with its edit.
	write(t, filepath.Join(dir, "waits"), "theirs\n")
	tabs.UploadEdit(ids["waits"])
	q := ofKind(t, idle(t, tabs, ids["waits"]), "changed")
	if p := tabs.DiscardEdit(ids["waits"]); p != (Problem{}) || listed(tabs, ids["waits"]) {
		t.Errorf("%+v", p)
	}
	if a := tabs.AnswerEdit(ids["waits"], q.ID, "overwrite"); a != (EditAnswer{}) || content(t, filepath.Join(dir, "waits")) != "theirs\n" {
		t.Errorf("%+v", a)
	}

	// What macOS doesn't let go is said, and isn't lost.
	stuck := openText(t, tab, goServer(t, tab, Where{Typed: dir}), "a").Edit.ID
	if p := tabs.DraftEdit(stuck, "mine\n"); p.Code != "" {
		t.Errorf("%+v", p)
	}
	tabs.CloseEdit(stuck, true)
	must(t, os.Chmod(filepath.Join(edits, stuck), 0o500))
	p := tabs.DiscardEdit(stuck)
	must(t, os.Chmod(filepath.Join(edits, stuck), 0o700))
	if p.Reason != "you don't have permission" || !listed(tabs, stuck) {
		t.Errorf("%+v, %+v", p, tabs.Edits())
	}
	if _, err := os.Stat(filepath.Join(edits, stuck, "text")); errors.Is(err, fs.ErrNotExist) {
		t.Error("the text is gone")
	}
}
