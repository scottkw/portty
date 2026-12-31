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
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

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
	conn, err := sshconn.OpenCatalog(connections).Save(sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto}, nil)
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
	if p := tabs.DiscardEdit(id).Problem; p != (Problem{}) || listed(tabs, id) {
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
		if p := tabs.DiscardEdit(ids[name]).Problem; p != (Problem{}) || listed(tabs, ids[name]) || snap(t, filepath.Join(edits, ids[name])) != "nothing" {
			t.Errorf("%s: %+v", name, p)
		}
	}
	if p := tabs.DiscardEdit(ids["a"]).Problem; p != (Problem{}) { // it is gone, as asked
		t.Errorf("%+v", p)
	}
	tab, srv := signIn(t, tabs, "id:c1", "me@one:22", nil)

	// Of what is in use, nothing goes.
	keeps := func(what, id string) {
		t.Helper()
		if p := tabs.DiscardEdit(id).Problem; p.Code != "failed" || !listed(tabs, id) || content(t, filepath.Join(edits, id, "text")) == "" {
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
	if p := tabs.DiscardEdit(ids["waits"]).Problem; p != (Problem{}) || listed(tabs, ids["waits"]) {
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
	p := tabs.DiscardEdit(stuck).Problem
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
	t.Run("not while another tab uploads it", func(t *testing.T) { // that can close, and takes the upload with it
		t.Parallel()
		a := start(t, "id:c1")
		open(t, a, EditEdited)
		a.srv.hold(reqWrite, "")
		if p := a.tabs.SaveEdit(a.id, "mine, newer\n"); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		a.srv.waiting(t, 1)
		a.tabs.CloseEdit(a.id, true)
		other, _ := signIn(t, a.tabs, "id:c1", "me@one:22", nil)
		if o := other.OpenKept(a.id); o.Edit != nil || o.Problem.Reason != errInUse.Error() {
			t.Errorf("%+v", o)
		}
		a.srv.hold(0xFF, "")
		a.srv.release(t, "")
		testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(a.tabs, a.id) }, "still a row")
		if got := content(t, a.file); got != "mine, newer\n" {
			t.Errorf("%q", got)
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
	if p := tabs.DiscardEdit(second).Problem; p.Code != "" {
		t.Errorf("%+v", p)
	}
	refused("on another server", other, ids["a.conf"], "this connection leads to another server now")
	refused("none", tab, second, "the edit is no longer on this Mac")
	if o := tab.OpenKept(ids["a.conf"]); o.Edit == nil {
		t.Errorf("%+v", o)
	}
}

// Every edit counts once, for what becomes of it when a tab, a connection or the app goes.
// oldCopies are copies for a Mac app of these files, all "one\n", that nobody watches any more; the tabs are closed.
func oldCopies(t *testing.T, names ...string) (d *appDesk, dir string, ids, copies map[string]string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	for _, name := range names {
		write(t, filepath.Join(dir, name), "one\n")
	}
	d = newAppDesk(t, dir)
	ids, copies = map[string]string{}, map[string]string{}
	for _, name := range names {
		e, copy := d.opened(t, name)
		ids[name], copies[name] = e.ID, copy
	}
	d.tabs.Close(d.ID)
	if all := d.tabs.Edits(); len(all) != 0 {
		t.Fatalf("%+v", all)
	}
	return d, dir, ids, copies
}

// again is a new Portty over the same edits, with the same app and a tab of a connection.
func (d *appDesk) again(t *testing.T, conn, identity, dir string) *appDesk {
	t.Helper()
	next := &appDesk{}
	tabs := started(t, d.tabs.EditsDir)
	next.serve(t, tabs)
	tabs.Edits()
	next.sign(t, tabs, conn, identity, dir)
	return next
}

// sign gives d another tab.
func (d *appDesk) sign(t *testing.T, tabs *Tabs, conn, identity, dir string) {
	t.Helper()
	d.Tab, d.server = signIn(t, tabs, conn, identity, nil)
	d.folder = goServer(t, d.Tab, Where{Typed: dir})
}

func TestOldCopy_Found(t *testing.T) {
	t.Parallel()
	d, dir, ids, copies := oldCopies(t, "same", "start", "tab", "file", "bad")
	keptOnly := func(when string, tabs *Tabs, names ...string) {
		t.Helper()
		var want []string
		for _, name := range names {
			want = append(want, ids[name])
		}
		all := tabs.Edits()
		if !slices.Equal(slices.Sorted(slices.Values(want)), slices.Sorted(func(yield func(string) bool) {
			for _, e := range all {
				if e.State != EditKept || e.Tab != "" || e.App != "Editor" || !yield(e.ID) {
					return
				}
			}
		})) {
			t.Errorf("%s: %+v", when, all)
		}
	}
	write(t, copies["start"], "mine\n")
	next := &appDesk{}
	tabs := started(t, d.tabs.EditsDir)
	next.serve(t, tabs)
	keptOnly("at the start", tabs, "start")

	write(t, copies["tab"], "mine\n")
	other, _ := signIn(t, tabs, "id:c1", "me@two:22", nil) // the same path on another server
	other.queue.working.Wait()
	keptOnly("another server's tab opens", tabs, "start")
	if o := openHow(t, other, dir, "tab", "app"); o.Edit == nil || o.Kept != nil || len(tabs.Edits()) != 2 {
		t.Errorf("another server's file: %+v", o)
	} else {
		tabs.StopEdit(o.Edit.ID)
	}
	next.sign(t, tabs, "id:c2", "me@one:22", dir)
	testutil.WaitFor(t, 10*time.Second, func() bool { return len(tabs.Edits()) == 2 }, "not found when the tab opened")
	keptOnly("a tab opens", tabs, "start", "tab")
	next.queue.working.Wait()

	write(t, copies["file"], "mine\n")
	must(t, os.Remove(copies["bad"]))
	must(t, os.Symlink(copies["same"], copies["bad"]))
	keptOnly("nobody looked yet", tabs, "start", "tab")
	if o := openHow(t, next.Tab, dir, "file", "open"); o.Problem.Code != "open_there" || o.Other.ID != ids["file"] {
		t.Errorf("Portty's editor: %+v", o)
	}
	keptOnly("the file is opened", tabs, "start", "tab", "file")
	if o := next.in(t, "bad"); len(o.Kept) != 1 || o.Kept[0].Unreadable != errNoFile.Error() {
		t.Errorf("%+v", o)
	}
	if o := next.in(t, "file"); len(o.Kept) != 1 || o.Kept[0].ID != ids["file"] || o.Edit != nil || len(next.asked()) != 1 {
		t.Errorf("%+v, opened %q", o, next.asked())
	}
	if listed(tabs, ids["same"]) || content(t, copies["same"]) != "one\n" {
		t.Error("an unchanged one is shown, or isn't as it was")
	}
}

// While an app saves, its copy can be missing for a moment. That is neither a change nor a reason to forget it.
func TestOldCopy_Missing(t *testing.T) {
	t.Parallel()
	d, dir, ids, copies := oldCopies(t, "a.conf")
	must(t, os.Remove(copies["a.conf"]))
	for _, next := range []*appDesk{d, d.again(t, "id:c1", "me@one:22", dir)} {
		if next == d {
			d.sign(t, d.tabs, "id:c1", "me@one:22", dir)
		}
		next.queue.working.Wait()
		if n, _ := next.tabs.OldCopies(); n != 0 || len(next.tabs.Edits()) != 0 {
			t.Errorf("%d, %+v", n, next.tabs.Edits())
		}
		must(t, next.tabs.RemoveCopies())
		write(t, copies["a.conf"], "mine\n") // its folder is still there
		next.tabs.lookAtOld(func(record) bool { return true })
		if e := editOf(t, next.tabs, ids["a.conf"]); e.State != EditKept || e.Size != 5 {
			t.Errorf("%+v", e)
		}
		must(t, os.Remove(copies["a.conf"]))
	}
}

func TestOldCopy_New(t *testing.T) {
	t.Parallel()
	d, dir, ids, copies := oldCopies(t, "a.conf")
	before := tree(t, filepath.Join(d.tabs.EditsDir, ids["a.conf"]))
	for _, next := range []*appDesk{d, d.again(t, "id:c1", "me@one:22", dir)} {
		if next == d {
			d.sign(t, d.tabs, "id:c1", "me@one:22", dir)
		}
		e, copy := next.opened(t, "a.conf")
		if e.ID == ids["a.conf"] || copy == copies["a.conf"] || content(t, copy) != "one\n" {
			t.Errorf("%+v, %s", e, copy)
		}
		if now := tree(t, filepath.Join(d.tabs.EditsDir, ids["a.conf"])); !slices.Equal(now, before) {
			t.Errorf("%q, then %q", before, now)
		}
		next.tabs.StopEdit(e.ID)
	}
}

func TestOldCopy_OpenMyEdit(t *testing.T) {
	t.Parallel()
	const name = "a.conf"
	d, dir, ids, copies := oldCopies(t, name)
	id, copy := ids[name], copies[name]
	write(t, copy, "mine\n")
	// The connection it was opened by is deleted; this one leads to the same server.
	next := d.again(t, "id:c2", "me@one:22", dir)
	today := MacApp{Path: editor.Path, Bundle: "com.example.today", Name: "Today"}
	next.inApp = func() (MacApp, Problem) { return today, Problem{} }
	o := next.in(t, name)
	if len(o.Kept) != 1 || o.Kept[0].ID != id || len(next.asked()) != 0 {
		t.Fatalf("%+v", o)
	}

	stays := func(when string, o Opened, code, why string) {
		t.Helper()
		if o.Problem.Code != code || o.Problem.Reason != why || o.Edit != nil {
			t.Errorf("%s: %+v", when, o)
		}
		if e := editOf(t, next.tabs, id); e.State != EditKept || e.Tab != "" || content(t, copy) != "mine\n" {
			t.Errorf("%s: %+v", when, e)
		}
	}
	next.inApp = func() (MacApp, Problem) { return today, Problem{Code: "app_gone"} }
	stays("the app is gone", next.OpenKept(id), "app_gone", "")
	next.inApp = func() (MacApp, Problem) { return today, Problem{} }
	next.open = func(string) error { return ErrAppGone }
	stays("it goes in between", next.OpenKept(id), "app_gone", "")
	next.open = func(string) error { return errors.New("it is damaged") }
	stays("it fails", next.OpenKept(id), "app_failed", "it is damaged")
	other, _ := signIn(t, next.tabs, "id:c3", "me@two:22", nil)
	stays("another server", other.OpenKept(id), "failed", errOtherServer.Error())
	asked := len(next.asked())
	next.open = func(string) error { write(t, copy, "mine, later\n"); return nil } // before Portty watches again

	o = next.OpenKept(id)
	if o.Problem.Code != "" || o.App != "Today" || o.Edit == nil || o.Edit.ID != id || o.Text != "" || len(o.Kept) != 0 {
		t.Fatalf("%+v", o)
	}
	if e := *o.Edit; e.State != EditFailed || e.Reason != "you haven't uploaded it yet" || e.Tab != next.ID || e.Conn != "id:c2" || e.App != "Today" || e.Gone {
		t.Errorf("%+v", e)
	}
	if files := next.asked(); len(files) != asked+1 || files[asked] != copy {
		t.Errorf("opened %q", files)
	}
	if r := readEdit(filepath.Join(next.tabs.EditsDir, id)).rec; r.Conn != "id:c2" || r.App != "Today" || r.Server != "me@one:22" {
		t.Errorf("%+v", r)
	}
	if again := next.OpenKept(id); again.Edit == nil || again.Edit.Tab != next.ID || len(next.asked()) != asked+1 {
		t.Errorf("once more: %+v", again)
	}
	next.look(t, 2)
	next.saved(t, id, 0)
	if got := content(t, filepath.Join(dir, name)); got != "mine, later\n" {
		t.Errorf("%q", got)
	}
	write(t, filepath.Join(dir, name), "theirs\n") // the usual look at the server
	write(t, copy, "more\n")
	next.look(t, 2)
	ofKind(t, idle(t, next.tabs, id), "changed")
}

// An edit that Portty's editor has too is never opened in the app beside it, and several are never chosen from.
func TestOldCopy_OpenMyEditNot(t *testing.T) {
	t.Parallel()
	d, dir, ids, copies := oldCopies(t, "clean", "typed", "web.html", "gone")
	d.sign(t, d.tabs, "id:c1", "me@one:22", dir)
	here := map[string]string{}
	for _, name := range []string{"clean", "typed"} {
		here[name] = openText(t, d.Tab, d.folder, name).Edit.ID
	}
	d.tabs.DraftEdit(here["typed"], "typed\n")
	for _, copy := range copies {
		write(t, copy, "mine\n")
	}
	d.tabs.lookAtOld(func(record) bool { return true })
	if n := len(d.tabs.Edits()); n != 6 {
		t.Fatalf("%d edits", n)
	}
	if o := d.OpenKept(ids["typed"]); o.Problem.Code != "open_here" || o.Other.ID != here["typed"] {
		t.Errorf("%+v", o)
	}
	d.inApp = func() (MacApp, Problem) {
		return MacApp{Path: editor.Path, Bundle: textEdit, Name: "TextEdit"}, Problem{}
	}
	if o := d.OpenKept(ids["web.html"]); o.Problem.Code != "would_rewrite" {
		t.Errorf("%+v", o)
	}
	must(t, os.Remove(copies["gone"]))
	if o := d.OpenKept(ids["gone"]); o.Problem.Code != "failed" || o.Problem.Reason != errGone.Error() {
		t.Errorf("%+v", o)
	}
	if n := len(d.asked()); n != 4 { // from before
		t.Errorf("opened %d", n)
	}
	d.inApp = nil
	if o := d.OpenKept(ids["clean"]); o.Problem.Code != "" || o.Edit == nil || o.Closed != here["clean"] || listed(d.tabs, here["clean"]) {
		t.Errorf("%+v", o)
	}

	e, copy := d.opened(t, "clean") // the same again
	write(t, copy, "mine too\n")
	d.tabs.StopEdit(e.ID)
	must(t, os.CopyFS(filepath.Join(d.tabs.EditsDir, strings.Repeat("ab", 16)), os.DirFS(filepath.Join(d.tabs.EditsDir, e.ID))))
	next := d.again(t, "id:c1", "me@one:22", dir)
	if o := next.in(t, "clean"); len(o.Kept) != 2 {
		t.Errorf("%+v", o)
	}
	if o := next.OpenKept(e.ID); o.Problem.Reason != errSeveral.Error() || len(next.asked()) != 0 {
		t.Errorf("%+v", o)
	}
}

func TestOldCopy_Remove(t *testing.T) {
	t.Parallel()
	d, dir, ids, copies := oldCopies(t, "one", "two", "changed", "later", "unreadable", "moved", "link in it", "beside", "seen in Finder")
	secret := t.TempDir()
	write(t, filepath.Join(secret, "copy", "moved"), "one\n")
	write(t, filepath.Join(secret, "edit.json"), content(t, filepath.Join(d.tabs.EditsDir, ids["moved"], "edit.json")))
	outside := tree(t, secret)
	d.sign(t, d.tabs, "id:c1", "me@one:22", dir)
	watched, watchedCopy := d.opened(t, "one") // beside the old one
	kept := openText(t, d.Tab, d.folder, "two").Edit.ID
	d.tabs.DraftEdit(kept, "typed\n")
	d.tabs.CloseEdit(kept, true)
	if n, bytes := d.tabs.OldCopies(); n != 9 || bytes != 36 {
		t.Errorf("%d, %d", n, bytes)
	}

	write(t, copies["changed"], "mine\n")
	must(t, unix.Setxattr(copies["two"], "com.example.mark", []byte("x"), 0)) // no change of it
	beside := filepath.Join(filepath.Dir(copies["beside"]), "my own.conf")    // by Save As in the app
	write(t, beside, "one\n")
	write(t, filepath.Join(filepath.Dir(copies["seen in Finder"]), ".DS_Store"), "x")
	if n, bytes := d.tabs.OldCopies(); n != 7 || bytes != 28 {
		t.Errorf("%d, %d", n, bytes)
	}
	was, err := os.Stat(copies["later"])
	must(t, err)
	write(t, copies["later"], "two\n") // after the count, and it can't be told by size and time
	must(t, os.Chtimes(copies["later"], was.ModTime(), was.ModTime()))
	must(t, os.Chmod(copies["unreadable"], 0))
	moved := filepath.Join(d.tabs.EditsDir, ids["moved"])
	must(t, os.RemoveAll(moved))
	must(t, os.Symlink(secret, moved))
	must(t, os.Symlink(secret, filepath.Join(d.tabs.EditsDir, ids["link in it"], "elsewhere"))) // the link goes, and nothing behind it
	must(t, os.Mkdir(filepath.Join(d.tabs.EditsDir, "not mine"), 0o700))

	must(t, d.tabs.RemoveCopies())
	if n, bytes := d.tabs.OldCopies(); n != 0 || bytes != 0 {
		t.Errorf("%d, %d", n, bytes)
	}
	must(t, os.Chmod(copies["unreadable"], 0o600))
	left := inside(t, d.tabs.EditsDir)
	want := []string{ids["changed"], ids["later"], ids["unreadable"], ids["moved"], ids["beside"], watched.ID, kept, "not mine"}
	if slices.Sort(want); !slices.Equal(left, want) {
		t.Errorf("left %q, want %q", left, want)
	}
	if now := tree(t, secret); !slices.Equal(now, outside) {
		t.Errorf("before %q, after %q", outside, now)
	}
	for name, text := range map[string]string{copies["changed"]: "mine\n", copies["later"]: "two\n", copies["unreadable"]: "one\n", beside: "one\n", copies["beside"]: "one\n", watchedCopy: "one\n"} {
		if got := content(t, name); got != text {
			t.Errorf("%s: %q", name, got)
		}
	}
	for _, name := range []string{"changed", "later"} { // now the user knows of them
		if e := editOf(t, d.tabs, ids[name]); e.State != EditKept || e.Unreadable != "" {
			t.Errorf("%+v", e)
		}
	}
	if n, bytes := d.tabs.OldCopies(); n != 1 || bytes != 4 { // the list read the unreadable one again, and it is unchanged
		t.Errorf("%d, %d", n, bytes)
	}
	write(t, watchedCopy, "two\n") // and that is still looked after
	d.look(t, 2)
	d.saved(t, watched.ID, 0)
}

// An app's Save As offers the folder of the copy, so what lies there can be the only one the user has.
func TestDiscard_KeepsOtherFiles(t *testing.T) {
	t.Parallel()
	d, _, ids, copies := oldCopies(t, "a.conf")
	down := t.TempDir()
	d.tabs.Downloads = func() (string, error) { return "", errors.New("macOS said no") }
	id, in := ids["a.conf"], filepath.Dir(copies["a.conf"])
	write(t, copies["a.conf"], "mine\n")
	outside := filepath.Join(t.TempDir(), "secret")
	write(t, outside, "s\n")
	must(t, os.Symlink(outside, filepath.Join(in, "link")))
	for name, text := range map[string]string{"notes.txt": "only here\n", "Mine.rtfd/TXT.rtf": "and here\n", ".a.conf.swp": "x", "a.conf~": "x"} {
		write(t, filepath.Join(in, name), text)
	}
	write(t, filepath.Join(down, "notes.txt"), "an older one\n")
	must(t, os.Symlink(outside, filepath.Join(down, "notes 2.txt")))
	d.tabs.lookAtOld(func(record) bool { return true })
	before := tree(t, in)

	// It can't be moved, so nothing goes.
	if got := d.tabs.DiscardEdit(id); got.Problem.Reason != "macOS said no" || len(got.Moved) != 0 || !listed(d.tabs, id) || !slices.Equal(tree(t, in), before) {
		t.Errorf("%+v, %q", got, tree(t, in))
	}
	d.tabs.Downloads = func() (string, error) { return down, nil }
	must(t, os.Chmod(down, 0o500))
	got := d.tabs.DiscardEdit(id)
	must(t, os.Chmod(down, 0o700))
	if got.Problem.Reason != "you don't have permission" || !slices.Equal(tree(t, in), before) {
		t.Errorf("%+v, %q", got, tree(t, in))
	}

	got = d.tabs.DiscardEdit(id)
	if slices.Sort(got.Moved); got.Problem != (Problem{}) || !slices.Equal(got.Moved, []string{"Mine.rtfd", "notes 3.txt"}) || listed(d.tabs, id) {
		t.Errorf("%+v", got)
	}
	for name, text := range map[string]string{"notes.txt": "an older one\n", "notes 3.txt": "only here\n", "Mine.rtfd/TXT.rtf": "and here\n"} {
		if is := content(t, filepath.Join(down, name)); is != text {
			t.Errorf("%s: %q", name, is)
		}
	}
	if left := inside(t, down); len(left) != 4 || content(t, outside) != "s\n" || snap(t, filepath.Join(d.tabs.EditsDir, id)) != "nothing" {
		t.Errorf("%q", left)
	}
}

// A copy that was given another name, or another place in the edit's folder, can be the newest text there is: nothing
// that clears away removes it, whatever it is called now.
func TestDiscard_KeepsRenamedCopy(t *testing.T) {
	t.Parallel()
	for _, now := range []string{"copy/b.conf", "copy/.a.conf", "copy/a.conf~", "b.conf", ".hidden", "elsewhere/a.conf"} {
		for _, how := range []string{"watched", "after a new start", "never saved, after a new start", "an unsent edit"} {
			t.Run(now+", "+how, func(t *testing.T) {
				t.Parallel()
				w := watching(t, "one\n")
				down := t.TempDir()
				w.tabs.Downloads = func() (string, error) { return down, nil }
				dir := filepath.Join(w.tabs.EditsDir, w.id)
				if how == "an unsent edit" {
					write(t, w.copy, "mine\n")
					w.tabs.StopEdit(w.id)
				} else if how != "never saved, after a new start" {
					write(t, w.copy, "two\n")
					w.look(t, 2)
					w.arrived(t, "two\n")
				}
				full := filepath.Join(dir, now)
				if now == "elsewhere/a.conf" {
					must(t, os.Rename(filepath.Join(dir, "copy"), filepath.Join(dir, "elsewhere")))
				} else {
					must(t, os.Rename(w.copy, full))
				}
				write(t, full, "newest\n")
				write(t, filepath.Join(dir, ".DS_Store"), "x")
				write(t, filepath.Join(filepath.Dir(full), ".DS_Store"), "x")
				tabs := w.tabs
				switch how {
				case "watched":
					w.missed(t)
				case "after a new start", "never saved, after a new start":
					w.tabs.Close(w.ID)
					tabs = started(t, w.tabs.EditsDir)
					tabs.Downloads = w.tabs.Downloads
				}
				if n, _ := tabs.OldCopies(); n != 0 {
					t.Errorf("%d counted", n)
				}
				if err := tabs.RemoveCopies(); err != nil || content(t, full) != "newest\n" {
					t.Fatalf("%v", err)
				}
				if !listed(tabs, w.id) {
					t.Fatalf("%+v", tabs.Edits())
				}
				got := tabs.DiscardEdit(w.id)
				item, _, _ := strings.Cut(strings.TrimPrefix(now, "copy/"), "/")
				if got.Problem != (Problem{}) || !slices.Equal(got.Moved, []string{item}) || snap(t, dir) != "nothing" {
					t.Errorf("%+v, %q", got, tree(t, dir))
				}
				if is := content(t, filepath.Join(down, strings.TrimPrefix(now, "copy/"))); is != "newest\n" {
					t.Errorf("%q", is)
				}
			})
		}
	}
}

// Another file that lies beside a copy, or beside its folder, keeps that copy too.
func TestOldCopy_BesideItsFolder(t *testing.T) {
	t.Parallel()
	d, _, ids, copies := oldCopies(t, "a.conf")
	mine := filepath.Join(d.tabs.EditsDir, ids["a.conf"], "mine.conf")
	write(t, mine, "only here\n")
	n, _ := d.tabs.OldCopies()
	if err := d.tabs.RemoveCopies(); n != 0 || err != nil || content(t, mine) != "only here\n" || content(t, copies["a.conf"]) != "one\n" {
		t.Errorf("%d, %v", n, err)
	}
}

// It can't be removed: it says so, and it is counted again.
func TestOldCopy_RemoveFails(t *testing.T) {
	t.Parallel()
	d, _, _, _ := oldCopies(t, "a.conf")
	must(t, os.Chmod(d.tabs.EditsDir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(d.tabs.EditsDir, 0o700) })
	id := inside(t, d.tabs.EditsDir)[0]
	must(t, os.Chmod(filepath.Join(d.tabs.EditsDir, id), 0o500))
	must(t, os.Chmod(filepath.Join(d.tabs.EditsDir, id, "copy"), 0o500))
	err := d.tabs.RemoveCopies()
	if n, _ := d.tabs.OldCopies(); err == nil || n != 1 || len(d.tabs.Edits()) != 0 {
		t.Errorf("%v, %d, %+v", err, n, d.tabs.Edits())
	}
	must(t, os.Chmod(filepath.Join(d.tabs.EditsDir, id), 0o700))
	must(t, os.Chmod(filepath.Join(d.tabs.EditsDir, id, "copy"), 0o700))
}

// Upload of an edit whose copy can't be read says why, in the list.
func TestOldCopy_UploadUnreadable(t *testing.T) {
	t.Parallel()
	for what, break_ := range map[string]func(copy string) error{
		errGone.Error():             os.Remove,
		"you don't have permission": func(copy string) error { return os.Chmod(copy, 0) },
		errNoFile.Error():           func(copy string) error { return errors.Join(os.Remove(copy), os.Mkdir(copy, 0o700)) },
	} {
		d, dir, ids, copies := oldCopies(t, "a.conf")
		id, copy := ids["a.conf"], copies["a.conf"]
		write(t, copy, "mine\n")
		next := d.again(t, "id:c1", "me@one:22", dir)
		must(t, break_(copy))
		if conn := next.tabs.UploadEdit(id); conn != "" {
			t.Errorf("%s: %q", what, conn)
		}
		for range 2 { // each time the list opens
			if e := editOf(t, next.tabs, id); e.State != EditKept || e.Unreadable != what {
				t.Errorf("%s: %+v", what, e)
			}
		}
		if got := content(t, filepath.Join(dir, "a.conf")); got != "one\n" {
			t.Errorf("%s: the server has %q", what, got)
		}
		must(t, os.RemoveAll(copy))
		write(t, copy, "mine\n") // it is back
		testutil.WaitFor(t, 10*time.Second, func() bool { return editOf(t, next.tabs, id).Unreadable == "" }, "still unreadable")
		if conn := next.tabs.UploadEdit(id); conn != "id:c1" {
			t.Errorf("%s: %q", what, conn)
		}
		testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(next.tabs, id) }, "still a row")
		if got := content(t, filepath.Join(dir, "a.conf")); got != "mine\n" {
			t.Errorf("%s: %q", what, got)
		}
	}
}

// Upload in the instant in which the app has emptied its file and not written it yet.
func TestOldCopy_UploadEmptiedFirst(t *testing.T) {
	t.Parallel()
	d, dir, ids, copies := oldCopies(t, "a.conf")
	id, copy := ids["a.conf"], copies["a.conf"]
	write(t, copy, "mine\n")
	next := d.again(t, "id:c1", "me@one:22", dir)
	if e := editOf(t, next.tabs, id); e.State != EditKept {
		t.Fatalf("%+v", e)
	}
	must(t, os.Truncate(copy, 0))
	done := make(chan string)
	go func() { done <- next.tabs.UploadEdit(id) }()
	time.Sleep(lookEvery / 10)
	if e := editOf(t, next.tabs, id); e.State != EditKept { // and nobody waits for a lock
		t.Errorf("%+v", e)
	}
	write(t, copy, "mine, newer\n")
	if conn := <-done; conn != "id:c1" {
		t.Errorf("%q", conn)
	}
	testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(next.tabs, id) }, "still a row")
	if got := content(t, filepath.Join(dir, "a.conf")); got != "mine, newer\n" {
		t.Errorf("%q", got)
	}
}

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

// Files that are open in Mac apps: of a tab, of a connection and of all, and with the app's name when it is one.
func TestEditCounts_InApps(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	for _, name := range []string{"a", "b", "c", "here"} {
		write(t, filepath.Join(dir, name), "one\n")
	}
	d := newAppDesk(t, dir)
	first := d.Tab
	count := func(when, tab, conn string, unsent, inApps int, app string) {
		t.Helper()
		want := EditCounts{Unsent: unsent, InApps: inApps, App: app, Writing: []string{}, Cut: []string{}}
		if got := d.tabs.CountEdits(tab, conn, nil); !reflect.DeepEqual(got, want) || got.any() != (unsent+inApps > 0) {
			t.Errorf("%s: %+v, want %+v", when, got, want)
		}
	}
	openText(t, d.Tab, d.folder, "here") // Portty's own doesn't count
	count("nothing", "", "", 0, 0, "")
	starting, answer := make(chan bool), make(chan error)
	d.open = func(string) error { starting <- true; return <-answer }
	opened := make(chan Opened)
	go func() { opened <- d.in(t, "a") }()
	<-starting
	count("not open yet", first.ID, "", 0, 0, "")
	answer <- nil
	a := (<-opened).Edit
	d.open = nil
	count("one", first.ID, "", 0, 1, "Editor")

	d.sign(t, d.tabs, "id:c2", "me@one:22", dir)
	d.inApp = func() (MacApp, Problem) {
		return MacApp{Path: editor.Path, Bundle: "com.example.other", Name: "Other"}, Problem{}
	}
	b := d.in(t, "b").Edit
	count("of the first tab", first.ID, "", 0, 1, "Editor")
	count("of the second", d.ID, "", 0, 1, "Other")
	count("of its connection", "", "id:c2", 0, 1, "Other")
	count("of two apps", "", "", 0, 2, "")
	d.in(t, "c")
	count("of three files in two apps", "", "", 0, 3, "")
	count("two in one", d.ID, "", 0, 2, "Other")

	must(t, os.Chmod(filepath.Join(dir, "b"), 0o400))
	write(t, filepath.Join(d.tabs.EditsDir, b.ID, "copy", "b"), "mine\n")
	d.look(t, 2)
	idle(t, d.tabs, b.ID)
	count("not uploaded too", d.ID, "", 1, 2, "Other")
	d.tabs.StopEdit(b.ID)
	count("no longer watched", d.ID, "", 0, 1, "Other")
	count("but not lost", "", "", 1, 2, "")
	d.tabs.Close(d.ID)
	d.tabs.Close(first.ID)
	count("closed", "", "", 1, 0, "")
	if text := content(t, filepath.Join(d.tabs.EditsDir, a.ID, "copy", "a")); text != "one\n" {
		t.Errorf("%q", text)
	}
}

// Each failure and each question of a file in a Mac app is told once, after the page has it.
func TestNotice_Once(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	var mu sync.Mutex
	var told []string
	var page []string
	w.tabs.edits.mu.Lock()
	w.tabs.EmitEdits = func(all []Edit) {
		mu.Lock()
		defer mu.Unlock()
		page = nil
		for _, e := range all {
			page = append(page, e.ID+e.State)
		}
	}
	w.tabs.Notice = func(e Edit) {
		mu.Lock()
		defer mu.Unlock()
		if !slices.Contains(page, e.ID+e.State) {
			t.Errorf("before the page: %+v", e)
		}
		told = append(told, e.Name+" "+e.State)
	}
	w.tabs.edits.mu.Unlock()
	hears := func(when string, want ...string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if !slices.Equal(told, want) {
			t.Errorf("%s: %q, want %q", when, told, want)
		}
		told = nil
	}
	saves := func(text string) Edit {
		t.Helper()
		write(t, w.copy, text)
		w.look(t, 2)
		return idle(t, w.tabs, w.id)
	}
	saves("two\n")
	hears("a success")
	must(t, os.Chmod(w.target, 0o400))
	saves("three\n")
	w.look(t, 2)
	w.tabs.edits.mu.Lock()
	w.tabs.tell() // something else changed
	w.tabs.edits.mu.Unlock()
	hears("a failure", "a.conf failed")
	saves("four\n")
	hears("the next one", "a.conf failed")
	must(t, os.Chmod(w.target, 0o600))
	write(t, w.target, "theirs\n")
	q := ofKind(t, saves("five\n"), "changed")
	w.look(t, 2)
	hears("a question", "a.conf waiting")
	w.tabs.AnswerEdit(w.id, q.ID, "cancel")
	if e := editOf(t, w.tabs, w.id); e.State != EditFailed {
		t.Errorf("%+v", e)
	}
	hears("Cancel")
	q = ofKind(t, saves("six\n"), "changed")
	hears("the next question", "a.conf waiting")
	w.tabs.AnswerEdit(w.id, q.ID, "overwrite")
	w.saved(t, w.id, 0)
	hears("its answer")

	write(t, filepath.Join(filepath.Dir(w.target), "here"), "one\n") // Portty's own editor says it in its tab
	w.folder = goServer(t, w.Tab, Where{Typed: filepath.Dir(w.target)})
	here := openText(t, w.Tab, w.folder, "here").Edit.ID
	must(t, os.Chmod(filepath.Join(filepath.Dir(w.target), "here"), 0o400))
	if e := save(t, w.tabs, here, "mine\n"); e.State != EditFailed {
		t.Errorf("%+v", e)
	}
	hears("Portty's editor")
	write(t, w.copy, "seven\n")
	w.tabs.Close(w.ID)
	hears("a tab that closes")
}
