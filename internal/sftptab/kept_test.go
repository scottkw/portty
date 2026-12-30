package sftptab

// Phase 31 (FILE-04 to FILE-06): edits that aren't on their server, after a new start and beside their
// tab: listed, uploaded, saved elsewhere, discarded. Every file is an invented one.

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
	tab, _, _ := opener(t, dir)
	for _, name := range names {
		full := filepath.Join(dir, name)
		ids[name] = openText(t, tab, goServer(t, tab, Where{Typed: filepath.Dir(full)}), filepath.Base(full)).Edit.ID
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
			testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(tabs, ids["a"]) && slices.Equal(inside(t, edits), []string{ids["b"]}) }, "still there")
			if got := content(t, filepath.Join(dir, "a")); got != "mine\n" {
				t.Errorf("%q", got)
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

// unseen are the ways in which an edit without an editor can meet a question: Upload in the list, and Keep for Later
// while it was being uploaded. what changes the file on the server beforehand.
var unseen = map[string]func(t *testing.T, what func(t *testing.T, file string)) *asker{
	"Upload": func(t *testing.T, what func(*testing.T, string)) *asker {
		dir, edits, ids := crashed(t, "etc/a.conf")
		a := &asker{dir: dir, file: filepath.Join(dir, "etc/a.conf"), down: t.TempDir(), id: ids["etc/a.conf"]}
		tabs := started(t, edits)
		tabs.Downloads = func() (string, error) { return a.down, nil }
		a.Tab, a.srv = signIn(t, tabs, "id:c1", "me@one:22", nil)
		what(t, a.file)
		tabs.UploadEdit(a.id)
		idle(t, tabs, a.id)
		return a
	},
	"Keep for Later": func(t *testing.T, what func(*testing.T, string)) *asker {
		a := newAsker(t, "etc/a.conf", "one\n")
		what(t, a.file)
		a.srv.hold(reqLstat, "")
		if p := a.tabs.SaveEdit(a.id, "mine\n"); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		a.srv.waiting(t, 1)
		a.tabs.CloseEdit(a.id, true)
		a.srv.hold(0xFF, "")
		a.srv.release(t, "")
		idle(t, a.tabs, a.id)
		return a
	},
}

// causes are what makes an upload ask, by the question's kind.
var causes = map[string]func(t *testing.T, file string){
	"changed": func(t *testing.T, file string) { write(t, file, "theirs\n") },
	"gone":    func(t *testing.T, file string) { must(t, os.Remove(file)) },
	"into": func(t *testing.T, file string) {
		must(t, os.Chmod(filepath.Dir(file), 0o500))
		t.Cleanup(func() { _ = os.Chmod(filepath.Dir(file), 0o700) })
	},
}

func TestKept_Answers(t *testing.T) {
	t.Parallel()
	for way, asker := range unseen {
		for _, c := range []struct {
			kind, action string
			server       string // what it has then; "" for no file
			stays        bool   // the edit, as a row
		}{
			{"changed", "cancel", "theirs\n", true},
			{"changed", "overwrite", "mine\n", false},
			{"changed", "server", "theirs\n", false},
			{"gone", "cancel", "", true},
			{"gone", "create", "mine\n", false},
			{"into", "cancel", "one\n", true},
			{"into", "into", "mine\n", false},
		} {
			t.Run(way+", "+c.kind+", "+c.action, func(t *testing.T) {
				t.Parallel()
				a := asker(t, causes[c.kind])
				was := editOf(t, a.tabs, a.id)
				if was.Tab != "" || was.Conn != "id:c1" {
					t.Errorf("%+v", was)
				}
				q := ofKind(t, was, c.kind)
				got := a.tabs.AnswerEdit(a.id, q.ID, c.action)
				a.queue.working.Wait()
				if a.tabs.AnswerEdit(a.id, q.ID, c.action) != (EditAnswer{}) {
					t.Error("it was answered twice")
				}
				a.queue.working.Wait()
				if _, err := os.Stat(a.file); c.server == "" && !errors.Is(err, fs.ErrNotExist) || c.server != "" && content(t, a.file) != c.server {
					t.Errorf("the server has %q, %v", content(t, a.file), err)
				}
				if c.stays {
					e := editOf(t, a.tabs, a.id)
					if _, text := onDisk(t, a.tabs, a.id); text != "mine\n" || e.State != EditFailed || e.Reason != "you chose Cancel" || e.Question != nil || e.Tab != "" {
						t.Errorf("%+v, %q", e, text)
					}
					a.tabs.UploadEdit(a.id) // asks again
					ofKind(t, idle(t, a.tabs, a.id), c.kind)
					return
				}
				if listed(a.tabs, a.id) {
					t.Errorf("%+v", a.tabs.Edits())
				}
				if c.action != "server" {
					if got != (EditAnswer{}) || len(inside(t, a.tabs.EditsDir)) != 0 {
						t.Errorf("%+v, %q", got, inside(t, a.tabs.EditsDir))
					}
					return
				}
				if got.Edit == nil || got.Edit.ID == a.id || got.Edit.Tab != a.ID || got.Edit.State != EditOpen || got.Text != "theirs\n" || content(t, filepath.Join(a.down, got.Copy)) != "mine\n" {
					t.Fatalf("%+v", got)
				}
				a.tabs.CloseEdit(got.Edit.ID, true)
				if len(inside(t, a.tabs.EditsDir)) != 0 {
					t.Errorf("without changes, and still there: %+v", a.tabs.Edits())
				}
			})
		}
	}

	// The link goes: the question goes with it, and the edit stays. The tab goes: both do, for the row.
	t.Run("the link", func(t *testing.T) {
		t.Parallel()
		a := unseen["Upload"](t, causes["changed"])
		a.lose(t)
		a.fails(t, "the connection was lost")
		a.tabs.Close(a.ID)
		if e := editOf(t, a.tabs, a.id); e.State != EditKept {
			t.Errorf("%+v", e)
		}
	})
	// Of two questions the one that came first has the lower ID.
	t.Run("in order", func(t *testing.T) {
		t.Parallel()
		dir, edits, ids := crashed(t, "a", "b")
		tabs := started(t, edits)
		signIn(t, tabs, "id:c1", "me@one:22", nil)
		var last int
		for _, name := range []string{"b", "a"} {
			write(t, filepath.Join(dir, name), "theirs\n")
			tabs.UploadEdit(ids[name])
			q := ofKind(t, idle(t, tabs, ids[name]), "changed")
			if q.ID <= last {
				t.Errorf("%d after %d", q.ID, last)
			}
			last = q.ID
		}
	})
}

// openHow opens a file of dir.
func openHow(t *testing.T, tab *Tab, dir, name, how string) Opened {
	t.Helper()
	f := goServer(t, tab, Where{Typed: dir})
	return tab.Open(f.ID, find(t, f, name).ID, how)
}

func TestKept_OpenAsks(t *testing.T) {
	t.Parallel()
	dir, edits, ids := crashed(t, "a.conf")
	must(t, os.Symlink("a.conf", filepath.Join(dir, "link")))
	id := ids["a.conf"]
	tabs := started(t, edits)
	tab, srv := signIn(t, tabs, "id:c1", "me@one:22", nil)
	asks := func(what string) {
		t.Helper()
		was := inside(t, edits)
		for _, name := range []string{"a.conf", "link"} {
			o := openHow(t, tab, dir, name, "open")
			if o.Kind != "text" || o.Edit != nil || o.Text != "" || o.Data != nil || o.Problem.Code != "" || len(o.Kept) != 1 || o.Kept[0].ID != id {
				t.Errorf("%s, %s: %+v", what, name, o)
			}
		}
		if now := inside(t, edits); !slices.Equal(now, was) {
			t.Errorf("%s: %q, then %q", what, was, now)
		}
	}
	asks("kept")
	must(t, os.Chmod(filepath.Join(dir, "a.conf"), 0o400))
	asks("read-only")
	tabs.UploadEdit(id)
	if e := idle(t, tabs, id); e.State != EditFailed {
		t.Errorf("%+v", e)
	}
	asks("failed")
	must(t, os.Chmod(filepath.Join(dir, "a.conf"), 0o600))
	write(t, filepath.Join(dir, "a.conf"), "theirs\n")
	tabs.UploadEdit(id)
	ofKind(t, idle(t, tabs, id), "changed")
	asks("waiting")
	tabs.AnswerEdit(id, editOf(t, tabs, id).Question.ID, "cancel")

	// The same path on another server is another file.
	other, _ := signIn(t, tabs, "id:c2", "me@two:22", nil)
	if o := openHow(t, other, dir, "a.conf", "open"); o.Edit == nil || o.Kept != nil || o.Text != "theirs\n" {
		t.Errorf("%+v", o)
	}

	srv.hold(reqWrite, "")
	write(t, filepath.Join(dir, "a.conf"), "one\n")
	tabs.UploadEdit(id)
	srv.waiting(t, 1)
	asks("uploading")
	srv.hold(0xFF, "")
	srv.release(t, "")
	testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(tabs, id) }, "still listed")
	if o := openHow(t, tab, dir, "a.conf", "open"); o.Edit == nil || o.Kept != nil || o.Text != "mine\n" {
		t.Errorf("%+v", o)
	}

	t.Run("a preview", func(t *testing.T) {
		t.Parallel()
		dir, edits, ids := crashed(t, "a.conf")
		must(t, os.Rename(filepath.Join(dir, "a.conf"), filepath.Join(dir, "README.md")))
		rewrite(t, edits, ids["a.conf"], func(r *record) {
			r.Path = []byte(filepath.Join(dir, "README.md"))
			r.Real = r.Path
		})
		tab, _ := signIn(t, started(t, edits), "id:c1", "me@one:22", nil)
		if o := openHow(t, tab, dir, "README.md", "open"); o.Kind != "markdown" || string(o.Data) != "one\n" || o.Kept != nil {
			t.Errorf("%+v", o)
		}
		if o := openHow(t, tab, dir, "README.md", "edit"); len(o.Kept) != 1 || o.Data != nil {
			t.Errorf("%+v", o)
		}
	})
}

func TestKept_OpenMyEdit(t *testing.T) {
	t.Parallel()
	start := func(t *testing.T, conn string) *asker {
		dir, edits, ids := crashed(t, "a.conf")
		a := &asker{dir: dir, file: filepath.Join(dir, "a.conf"), down: t.TempDir(), id: ids["a.conf"]}
		a.Tab, a.srv = signIn(t, started(t, edits), conn, "me@one:22", nil)
		return a
	}
	// open opens it, in this state.
	open := func(t *testing.T, a *asker, state string) Edit {
		t.Helper()
		o := a.OpenKept(a.id)
		if o.Edit == nil || o.Kind != "text" || o.Text != "mine\n" || o.Kept != nil || o.Edit.ID != a.id || o.Edit.Tab != a.ID || o.Edit.State != state {
			t.Fatalf("%+v, %+v", o, o.Edit)
		}
		if o = openHow(t, a.Tab, a.dir, "a.conf", "open"); o.Edit == nil || o.Edit.ID != a.id || o.Kept != nil {
			t.Errorf("%+v", o)
		}
		return *o.Edit
	}

	t.Run("goes through the usual check", func(t *testing.T) {
		t.Parallel()
		a := start(t, "id:c1")
		was, _ := onDisk(t, a.tabs, a.id)
		open(t, a, EditEdited)
		if now, _ := onDisk(t, a.tabs, a.id); now.Baseline != was.Baseline || now.Edited != was.Edited {
			t.Errorf("%+v, then %+v", was, now)
		}
		write(t, a.file, "theirs\n")
		if e := a.overwrite(t, a.asked(t, "mine, newer\n")); e.State != EditOpen || content(t, a.file) != "mine, newer\n" {
			t.Errorf("%+v, %q", e, content(t, a.file))
		}
		a.tabs.CloseEdit(a.id, true)
		if listed(a.tabs, a.id) {
			t.Error("still listed")
		}
	})
	t.Run("by another connection to its server", func(t *testing.T) {
		t.Parallel()
		a := start(t, "id:c2")
		if e := open(t, a, EditEdited); e.Conn != "id:c2" {
			t.Errorf("%+v", e)
		}
		if r, _ := onDisk(t, a.tabs, a.id); r.Conn != "id:c2" || r.Server != "me@one:22" {
			t.Errorf("%+v", r)
		}
		if e := save(t, a.tabs, a.id, "mine, newer\n"); e.State != EditOpen || content(t, a.file) != "mine, newer\n" {
			t.Errorf("%+v, %q", e, content(t, a.file))
		}
	})
	t.Run("with its question", func(t *testing.T) {
		t.Parallel()
		a := start(t, "id:c1")
		write(t, a.file, "theirs\n")
		a.tabs.UploadEdit(a.id)
		q := a.question(t, idle(t, a.tabs, a.id))
		if e := open(t, a, EditWaiting); *e.Question != q {
			t.Errorf("%+v", e)
		}
		if e := a.answer(t, q, "overwrite"); e.State != EditOpen || e.Tab != a.ID || content(t, a.file) != "mine\n" {
			t.Errorf("%+v, %q", e, content(t, a.file))
		}
	})
	t.Run("while it is uploaded", func(t *testing.T) {
		t.Parallel()
		a := start(t, "id:c1")
		a.srv.hold(reqWrite, "")
		a.tabs.UploadEdit(a.id)
		a.srv.waiting(t, 1)
		open(t, a, EditUploading)
		a.srv.hold(0xFF, "")
		a.srv.release(t, "")
		if e := idle(t, a.tabs, a.id); e.State != EditOpen || e.Tab != a.ID || content(t, a.file) != "mine\n" {
			t.Errorf("%+v, %q", e, content(t, a.file))
		}
	})
	t.Run("not when this Mac can't note it", func(t *testing.T) {
		t.Parallel()
		a := start(t, "id:c2")
		must(t, os.Chmod(filepath.Join(a.tabs.EditsDir, a.id), 0o500))
		o := a.OpenKept(a.id)
		must(t, os.Chmod(filepath.Join(a.tabs.EditsDir, a.id), 0o700))
		if e := editOf(t, a.tabs, a.id); o.Edit != nil || o.Problem.Reason != "you don't have permission" || e.State != EditKept || e.Tab != "" || e.Conn != "id:c1" {
			t.Errorf("%+v, %+v", o, e)
		}
	})
}

func TestKept_TwoEdits(t *testing.T) {
	t.Parallel()
	dir, edits, ids := crashed(t, "a.conf", "b.conf")
	second := strings.Repeat("c", 32)
	must(t, os.CopyFS(filepath.Join(edits, second), os.DirFS(filepath.Join(edits, ids["a.conf"]))))
	rewrite(t, edits, ids["b.conf"], func(r *record) { r.Version++ })
	tabs := started(t, edits)
	tab, _ := signIn(t, tabs, "id:c1", "me@one:22", nil)
	other, _ := signIn(t, tabs, "id:c2", "me@two:22", nil)
	was := tree(t, edits)
	refused := func(what string, tab *Tab, id, reason string) {
		t.Helper()
		if o := tab.OpenKept(id); o.Edit != nil || o.Kept != nil || o.Problem.Code != "failed" || o.Problem.Reason != reason {
			t.Errorf("%s: %+v", what, o)
		}
	}
	if o := openHow(t, tab, dir, "a.conf", "open"); len(o.Kept) != 2 || o.Edit != nil {
		t.Errorf("%+v", o)
	}
	refused("one of two", tab, ids["a.conf"], "there are several edits of it")
	refused("the other", tab, second, "there are several edits of it")
	if o := openHow(t, tab, dir, "b.conf", "open"); len(o.Kept) != 1 || o.Kept[0].Unreadable == "" || o.Edit != nil {
		t.Errorf("%+v", o)
	}
	refused("a broken one", tab, ids["b.conf"], "it was made by a newer version of Portty")
	if now := tree(t, edits); !slices.Equal(now, was) {
		t.Errorf("before %q, after %q", was, now)
	}
	if p := tabs.DiscardEdit(second); p.Code != "" {
		t.Errorf("%+v", p)
	}
	refused("on another server", other, ids["a.conf"], "this connection leads to another server now")
	refused("none", tab, second, "the edit is no longer on this Mac")
	if o := tab.OpenKept(ids["a.conf"]); o.Edit == nil {
		t.Errorf("%+v", o)
	}
}

// Every edit counts once, for what becomes of it when a tab, a connection or the app goes.
func TestEditCounts(t *testing.T) { // it sets replaceFile
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	names := []string{"typed", "saving", "asks", "kept", "full", "etc/into"}
	for _, name := range names {
		write(t, filepath.Join(dir, name), "one\n")
	}
	tab, srv, _ := opener(t, dir)
	tabs, ids := tab.tabs, map[string]string{}
	for _, name := range names {
		full := filepath.Join(dir, name)
		ids[name] = openText(t, tab, goServer(t, tab, Where{Typed: filepath.Dir(full)}), filepath.Base(full)).Edit.ID
	}
	locked(t, filepath.Join(dir, "etc"))
	other, _ := signIn(t, tabs, "id:c1", "me@one:22", nil)
	signIn(t, tabs, "id:c2", "me@two:22", nil)

	var unkept map[string]string
	count := func(when string, all, here EditCounts) {
		t.Helper()
		for i, want := range []EditCounts{all, all, here} {
			args := [][2]string{{"", ""}, {"", "id:c1"}, {tab.ID, ""}}[i]
			if want.Writing == nil {
				want.Writing = []string{}
			}
			if want.Cut == nil {
				want.Cut = []string{}
			}
			if got := tabs.CountEdits(args[0], args[1], unkept); !reflect.DeepEqual(got, want) {
				t.Errorf("%s, %q: %+v, want %+v", when, args, got, want)
			}
		}
		for _, args := range [][2]string{{"", "id:c2"}, {"nope", ""}} {
			if got := tabs.CountEdits(args[0], args[1], nil); got.Unsent != 0 || got.Unsafe != 0 {
				t.Errorf("%s, %q: %+v", when, args, got)
			}
		}
	}
	draft := func(name, text string) Problem { return tabs.DraftEdit(ids[name], text) }
	both := func(when string, c EditCounts) { t.Helper(); count(when, c, c) }

	both("nothing typed", EditCounts{})
	draft("typed", "mine\n")
	both("typed", EditCounts{Unsent: 1})
	srv.hold(reqWrite, "")
	if p := tabs.SaveEdit(ids["saving"], "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	srv.waiting(t, 1)
	both("an upload", EditCounts{Unsent: 2})
	write(t, filepath.Join(dir, "asks"), "theirs\n")
	ofKind(t, save(t, tabs, ids["asks"], "mine\n"), "changed")
	both("a question", EditCounts{Unsent: 3})
	draft("kept", "mine\n")
	tabs.CloseEdit(ids["kept"], true)
	count("one without an editor", EditCounts{Unsent: 4}, EditCounts{Unsent: 3})

	q := ofKind(t, save(t, tabs, ids["etc/into"], "mine\n"), "into")
	count("before it is written into", EditCounts{Unsent: 5}, EditCounts{Unsent: 4})
	tabs.AnswerEdit(ids["etc/into"], q.ID, "into")
	srv.waiting(t, 2)
	count("while it is", EditCounts{Unsent: 5, Writing: []string{"into"}}, EditCounts{Unsent: 4, Writing: []string{"into"}})

	disk(t, func(path string, _ []byte) (bool, error) {
		if strings.Contains(path, ids["full"]) {
			return false, errors.New("the disk is full")
		}
		return false, nil
	})
	if p := draft("full", "mine\n"); p.Code == "" {
		t.Error("the disk took it")
	}
	lost := func(n int) (all, here EditCounts) {
		c := EditCounts{Unsent: 5, Writing: []string{"into"}, Unsafe: n, Reason: "the disk is full"}
		all, here = c, c
		here.Unsent--
		return all, here
	}
	all, here := lost(1)
	count("a full disk", all, here)
	// What the page couldn't give away isn't kept either, whatever Go has of it, and also when Go has nothing.
	unkept = map[string]string{ids["full"]: "x", ids["typed"]: "it took too long", "nope": "Portty made a mistake"}
	all, here = lost(3)
	all.Unsent, here.Unsent = 4, 3
	all.Reason, here.Reason = "it took too long", "it took too long" // of the first
	count("the page has more", all, here)
	unkept = nil

	// The tab goes; the other one has its edits as rows, and closing that costs none of them anything.
	context.AfterFunc(tab.ctx, srv.kill) // as ssh ends
	tabs.Close(tab.ID)
	gone, same := EditCounts{Unsent: 5, Cut: []string{"into"}}, EditCounts{}
	tab = other
	count("closed", gone, same)
	write(t, filepath.Join(dir, "asks"), "theirs again\n")
	tabs.UploadEdit(ids["asks"])
	other.queue.working.Wait()
	same.Unsent = 1
	count("a row that asks", gone, same)

	// Two edits of one file are one file.
	tabs.edits.mu.Lock()
	for _, e := range tabs.edits.all {
		if e.page.ID == ids["kept"] {
			e.page.Key = fileKey("me@one:22", filepath.Join(dir, "typed"))
		}
	}
	tabs.edits.mu.Unlock()
	gone.Unsent = 4
	count("two of one file", gone, same)
}
