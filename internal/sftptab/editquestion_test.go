package sftptab

// Phase 31 (FILE-05): the file changed on the server since the user last knew it. Nothing is written
// before an answer, and an answer counts only for what was asked. Downloads is an invented folder.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// asker is a tab with an open editor for one file, and an invented Downloads folder.
type asker struct {
	*Tab
	srv             *server
	dir, file, down string
	id              string
}

func newAsker(t *testing.T, name, text string) *asker {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	a := &asker{dir: dir, file: filepath.Join(dir, name), down: t.TempDir()}
	write(t, a.file, text)
	var f Folder
	a.Tab, a.srv, f = opener(t, filepath.Dir(a.file))
	a.tabs.Downloads = func() (string, error) { return a.down, nil }
	a.id = openText(t, a.Tab, f, filepath.Base(name)).Edit.ID
	return a
}

// asked saves text, and gives the question that comes of it.
func (a *asker) asked(t *testing.T, text string) EditQuestion {
	t.Helper()
	e := save(t, a.tabs, a.id, text)
	return a.question(t, e)
}

func (a *asker) question(t *testing.T, e Edit) EditQuestion {
	t.Helper()
	return ofKind(t, e, "changed")
}

func ofKind(t *testing.T, e Edit, kind string) EditQuestion {
	t.Helper()
	if e.State != EditWaiting || e.Question == nil || e.Reason != "" || e.Question.Kind != kind {
		t.Fatalf("no question %q: %+v, %+v", kind, e, e.Question)
	}
	return *e.Question
}

// answer answers, and gives the edit once that is over.
func (a *asker) answer(t *testing.T, q EditQuestion, action string) Edit {
	t.Helper()
	if got := a.tabs.AnswerEdit(a.id, q.ID, action); got != (EditAnswer{}) {
		t.Errorf("%+v", got)
	}
	return idle(t, a.tabs, a.id)
}

func (a *asker) overwrite(t *testing.T, q EditQuestion) Edit {
	t.Helper()
	return a.answer(t, q, "overwrite")
}

// again is a new connection to the same server, as after Reconnect: what was saved without one goes up.
func (a *asker) again(t *testing.T, args ...string) Edit {
	t.Helper()
	return a.hooked(t, nil, args...)
}

// hooked is again with a hook from the first request on.
func (a *asker) hooked(t *testing.T, on func(byte) verdict, args ...string) Edit {
	t.Helper()
	a.srv = startServer(t, args...)
	a.srv.remote.identity = "me@one:22"
	a.srv.hook(on)
	a.up(a.srv.remote, nil)
	return idle(t, a.tabs, a.id)
}

// lose ends the link.
func (a *asker) lose(t *testing.T) {
	t.Helper()
	a.srv.kill()
	a.over(false, errLost)
}

// others answers with everything but the answers of a question's own kind, which must do nothing.
func (a *asker) others(t *testing.T, q EditQuestion, own ...string) {
	t.Helper()
	for _, action := range []string{"overwrite", "server", "create", "into"} {
		if slices.Contains(own, action) {
			continue
		}
		if e := a.answer(t, q, action); e.State != EditWaiting || *e.Question != q {
			t.Errorf("%s to %q: %+v", action, q.Kind, e)
		}
	}
}

func (a *asker) fails(t *testing.T, want string) {
	t.Helper()
	if e := editOf(t, a.tabs, a.id); e.State != EditFailed || e.Reason != want || e.Question != nil {
		t.Errorf("want %q: %+v", want, e)
	}
}

func inside(t *testing.T, dir string) (names []string) {
	t.Helper()
	all, err := os.ReadDir(dir)
	must(t, err)
	for _, i := range all {
		names = append(names, i.Name())
	}
	return names
}

func stampOf(t *testing.T, file string) Stamp {
	t.Helper()
	info, err := os.Stat(file)
	must(t, err)
	return Stamp{info.Size(), info.ModTime().Unix()}
}

func TestEditChanged_Asks(t *testing.T) {
	t.Parallel()
	a := newAsker(t, "a.txt", "one\n")

	// The same content with a new time is no change.
	at := time.Unix(1_700_000_000, 0)
	must(t, os.Chtimes(a.file, at, at))
	if e := save(t, a.tabs, a.id, "mine\n"); e.State != EditOpen || content(t, a.file) != "mine\n" {
		t.Errorf("a new time: %+v, %q", e, content(t, a.file))
	}

	write(t, a.file, "theirs, and longer\n")
	must(t, os.Chtimes(a.file, at, at))
	was := snap(t, a.file)
	before := time.Now().Unix()
	q := a.asked(t, "mine, too\n")
	if q.ID == 0 || q.Why != "" || q.Problem != (Problem{}) || q.Server != stampOf(t, a.file) || q.Mine.Size != 10 || q.Mine.Time < before {
		t.Errorf("%+v", q)
	}
	if snap(t, a.file) != was || len(parts(t, a.dir)) != 0 {
		t.Errorf("written before an answer: %s", snap(t, a.file))
	}
	if _, text := onDisk(t, a.tabs, a.id); text != "mine, too\n" {
		t.Errorf("on this Mac: %q", text)
	}
	// It outlives a draft, and another save asks anew.
	if p := a.tabs.DraftEdit(a.id, "mine, three\n"); p.Code != "" || *editOf(t, a.tabs, a.id).Question != q {
		t.Errorf("%+v, %+v", p, a.tabs.Edits())
	}
	if next := a.asked(t, "mine, three\n"); next.ID == q.ID || next.Server != q.Server || next.Mine.Size != 12 {
		t.Errorf("%+v", next)
	}

	// Somebody wrote what the edit has.
	write(t, a.file, "mine, three\n")
	was = snap(t, a.file)
	if e := save(t, a.tabs, a.id, "mine, three\n"); e.State != EditOpen || e.Question != nil || snap(t, a.file) != was {
		t.Errorf("the same as the edit: %+v", e)
	}

	// It has what was sent last, and nobody heard that it arrived.
	a.srv.hook(loseSwap())
	if e := save(t, a.tabs, a.id, "sent\n"); e.State != EditFailed || content(t, a.file) != "sent\n" {
		t.Errorf("%+v, %q", e, content(t, a.file))
	}
	a.again(t)
	if e := save(t, a.tabs, a.id, "newest\n"); e.State != EditOpen || content(t, a.file) != "newest\n" {
		t.Errorf("%+v, %q", e, content(t, a.file))
	}

	// Closing keeps the edit, and the question goes.
	write(t, a.file, "theirs\n")
	q = a.asked(t, "last\n")
	a.tabs.CloseEdit(a.id, true)
	if e := editOf(t, a.tabs, a.id); e.State != EditKept || e.Question != nil {
		t.Errorf("closed: %+v", e)
	}
	for _, action := range []string{"overwrite", "server", "cancel"} {
		if got := a.tabs.AnswerEdit(a.id, q.ID, action); got != (EditAnswer{}) || content(t, a.file) != "theirs\n" || editOf(t, a.tabs, a.id).State != EditKept {
			t.Errorf("%s after closing: %+v", action, got)
		}
	}
	if got := a.tabs.AnswerEdit("nope", 1, "server"); got != (EditAnswer{}) || len(inside(t, a.down)) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestEditChanged_Cancel(t *testing.T) {
	t.Parallel()
	a := newAsker(t, "a.txt", "one\n")
	write(t, a.file, "theirs\n")
	was := snap(t, a.file)
	q := a.asked(t, "mine\n")
	touched := false
	a.srv.hook(func(byte) verdict { touched = true; return pass })
	for _, wrong := range []string{"", "Overwrite", "create"} { // no answer to this question
		a.tabs.AnswerEdit(a.id, q.ID, wrong)
		if e := editOf(t, a.tabs, a.id); e.State != EditWaiting {
			t.Errorf("%q: %+v", wrong, e)
		}
	}
	if got := a.tabs.AnswerEdit(a.id, q.ID, "cancel"); got != (EditAnswer{}) {
		t.Errorf("%+v", got)
	}
	a.fails(t, "you chose Cancel")
	a.srv.hook(nil)
	if touched || snap(t, a.file) != was || len(inside(t, a.down)) != 0 {
		t.Errorf("the server was asked %v, %s", touched, snap(t, a.file))
	}
	if next := a.asked(t, "mine\n"); next.ID == q.ID || snap(t, a.file) != was {
		t.Errorf("%+v", next)
	}
}

func TestEditChanged_Overwrite(t *testing.T) {
	t.Parallel()
	a := newAsker(t, "a.txt", "one\n")
	must(t, os.Chmod(a.file, 0o640))
	write(t, a.file, "theirs\n")
	first := a.asked(t, "mine\n")
	a.others(t, first, "overwrite", "server")

	// Changed once more since the question, in the same second and with the same size.
	at := time.Unix(first.Server.Time, 0)
	write(t, a.file, "THEIRS\n")
	must(t, os.Chtimes(a.file, at, at))
	was := snap(t, a.file)
	second := a.question(t, a.overwrite(t, first))
	if second.ID == first.ID || snap(t, a.file) != was {
		t.Errorf("%+v, %s", second, snap(t, a.file))
	}
	if e := a.overwrite(t, first); e.State != EditWaiting || *e.Question != second || snap(t, a.file) != was {
		t.Errorf("an old answer: %+v, %s", e, snap(t, a.file))
	}

	if p := a.tabs.DraftEdit(a.id, "mine, and typed since\n"); p.Code != "" { // not saved, so not sent
		t.Errorf("%+v", p)
	}
	if e := a.overwrite(t, second); e.State != EditEdited || e.Question != nil || e.Saved == 0 || content(t, a.file) != "mine\n" {
		t.Errorf("%+v, %q", e, content(t, a.file))
	}
	if info, err := os.Stat(a.file); err != nil || info.Mode() != 0o640 {
		t.Errorf("%v, %v", info, err)
	}
	if e := a.overwrite(t, second); e.State != EditEdited || content(t, a.file) != "mine\n" {
		t.Errorf("answered twice: %+v", e)
	}
	if e := save(t, a.tabs, a.id, "next\n"); e.State != EditOpen || content(t, a.file) != "next\n" {
		t.Errorf("%+v, %q", e, content(t, a.file))
	}

	// The answer covers one upload. It changes between the two looks of that one: it asks once more.
	write(t, a.file, "theirs\n")
	q := a.asked(t, "mine\n")
	theirs := ""
	a.srv.onRequest(reqWrite, pass, func() { write(t, a.file, "in between\n"); theirs = snap(t, a.file) })
	if next := a.question(t, a.overwrite(t, q)); next.ID == q.ID || theirs == "" || snap(t, a.file) != theirs || len(parts(t, a.dir)) != 0 {
		t.Errorf("%+v, %s", next, snap(t, a.file))
	}
	if len(inside(t, a.down)) != 0 {
		t.Errorf("in Downloads: %q", inside(t, a.down))
	}
}

func TestEditChanged_Server(t *testing.T) {
	t.Parallel()
	a := newAsker(t, "nginx.conf", "one\r\ntwo\r\n")
	must(t, os.Chmod(a.file, 0o755))
	for i, name := range []string{"nginx (your version).conf", "nginx (your version) 2.conf"} {
		theirs := bom + "theirs " + name + "\n"
		write(t, a.file, theirs)
		was := snap(t, a.file)
		q := a.asked(t, "mine\n")
		if p := a.tabs.DraftEdit(a.id, "mine\nand more\n"); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		old := a.id
		got := a.tabs.AnswerEdit(a.id, q.ID, "server")
		if got.Edit == nil || got.Copy != name || got.Text != "theirs "+name+"\n" {
			t.Fatalf("%+v", got)
		}
		a.id = got.Edit.ID
		mine := filepath.Join(a.down, name)
		want := map[int]string{0: "mine\r\nand more\r\n", 1: bom + "mine\nand more\n"}[i] // in the form it had
		if info, err := os.Lstat(mine); err != nil || info.Mode()&^0o600 != 0 || content(t, mine) != want || !marked(mine) {
			t.Errorf("%s: %v, %v, %q, marked %v", name, info, err, content(t, mine), marked(mine))
		}
		if n := len(inside(t, a.down)); n != i+1 {
			t.Errorf("in Downloads: %q", inside(t, a.down))
		}
		all := a.tabs.Edits()
		if len(all) != 1 || all[0] != *got.Edit || all[0].State != EditOpen || all[0].Question != nil || all[0].Edited != 0 || all[0].Tab != a.ID || all[0].Name != "nginx.conf" || all[0].Path != a.file {
			t.Errorf("%+v", all)
		}
		r, text := onDisk(t, a.tabs, a.id)
		if text != theirs || r.Baseline != hashOf([]byte(theirs)) || r.Quiet != r.Baseline || r.Sending != nil || r.CRLF || !r.BOM || r.Server != "me@one:22" {
			t.Errorf("%+v, %q", r, text)
		}
		if snap(t, a.file) != was {
			t.Errorf("the server's file: %s, before %s", snap(t, a.file), was)
		}
		if again := a.tabs.AnswerEdit(old, q.ID, "server"); again != (EditAnswer{}) || len(inside(t, a.down)) != i+1 {
			t.Errorf("answered twice: %+v", again)
		}
		if p := a.tabs.SaveEdit(old, "late\n"); p.Code == "" || len(inside(t, a.tabs.EditsDir)) != 1 {
			t.Errorf("the old edit: %+v, %q", p, inside(t, a.tabs.EditsDir))
		}
	}
	if e := save(t, a.tabs, a.id, "next\n"); e.State != EditOpen || content(t, a.file) != bom+"next\n" {
		t.Errorf("%+v, %q", e, content(t, a.file))
	}

	// The server doesn't let the user write to it any more: they can still read it.
	write(t, a.file, "theirs\n")
	q := a.asked(t, "mine\n")
	must(t, os.Chmod(a.file, 0o444))
	if got := a.tabs.AnswerEdit(a.id, q.ID, "server"); got.Edit == nil || !got.Edit.ReadOnly || got.Text != "theirs\n" || got.Copy != "nginx (your version) 3.conf" ||
		len(a.tabs.Edits()) != 0 || len(inside(t, a.tabs.EditsDir)) != 0 || content(t, filepath.Join(a.down, got.Copy)) != bom+"mine\n" {
		t.Errorf("%+v, %q", got, inside(t, a.down))
	}
}

// Whatever goes wrong before the end, both versions are where they were.
func TestEditChanged_ServerFails(t *testing.T) {
	const theirs, mine = "theirs\n", "mine\n"
	setUp := func(t *testing.T) (*asker, EditQuestion) {
		t.Helper()
		a := newAsker(t, "a.txt", "one\n")
		write(t, a.file, theirs)
		return a, a.asked(t, mine)
	}
	unchanged := func(t *testing.T, a *asker, got EditAnswer) {
		t.Helper()
		if _, text := onDisk(t, a.tabs, a.id); text != mine || got != (EditAnswer{}) || content(t, a.file) != theirs || len(a.tabs.Edits()) != 1 || len(inside(t, a.tabs.EditsDir)) != 1 {
			t.Errorf("%+v, %q here, %q there, %+v", got, text, content(t, a.file), a.tabs.Edits())
		}
		if left := parts(t, a.down); len(left) != 0 {
			t.Errorf("left in Downloads: %q", left)
		}
	}
	for name, c := range map[string]struct {
		before func(t *testing.T, a *asker)
		want   Problem
		after  func(t *testing.T, a *asker) // makes it work
	}{
		"it can't be read": {
			func(t *testing.T, a *asker) { must(t, os.Chmod(a.file, 0)) }, Problem{Code: "server", Reason: "you don't have permission"},
			func(t *testing.T, a *asker) { must(t, os.Chmod(a.file, 0o644)) },
		},
		"it is gone": {
			func(t *testing.T, a *asker) { must(t, os.Rename(a.file, a.file+".away")) }, Problem{Code: "server", Reason: errGone.Error()},
			func(t *testing.T, a *asker) { must(t, os.Rename(a.file+".away", a.file)) },
		},
		"no Downloads folder": {
			func(t *testing.T, a *asker) {
				a.tabs.Downloads = func() (string, error) { return "", errors.New("this Mac didn't say where it is") }
			},
			Problem{Code: "downloads", Reason: "this Mac didn't say where it is"},
			func(t *testing.T, a *asker) { a.tabs.Downloads = func() (string, error) { return a.down, nil } },
		},
		"Downloads refuses": {
			func(t *testing.T, a *asker) { must(t, os.Chmod(a.down, 0o500)) }, Problem{Code: "downloads", Reason: "you don't have permission"},
			func(t *testing.T, a *asker) { must(t, os.Chmod(a.down, 0o700)) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, q := setUp(t)
			c.before(t, a)
			got := a.tabs.AnswerEdit(a.id, q.ID, "server")
			e := editOf(t, a.tabs, a.id)
			c.after(t, a)
			unchanged(t, a, got)
			if n := a.question(t, e); n.Problem != c.want || n.ID != q.ID || n.Server != q.Server || len(inside(t, a.down)) != 0 {
				t.Errorf("%+v, want %+v", n, c.want)
			}
			if got := a.tabs.AnswerEdit(a.id, q.ID, "server"); got.Edit == nil || content(t, filepath.Join(a.down, got.Copy)) != mine {
				t.Errorf("tried again: %+v", got)
			}
		})
	}

	// This Mac's disk refuses one write after the other.
	for n := 1; ; n++ {
		a, q := setUp(t)
		at := 0
		disk(t, func(string, []byte) (bool, error) {
			if at++; at == n {
				return n%2 == 0, syscall.ENOSPC // it can have written all the same
			}
			return false, nil
		})
		got := a.tabs.AnswerEdit(a.id, q.ID, "server")
		replaceFile = sshconn.ReplaceFile
		if at < n {
			if got.Edit == nil || n < 4 { // the new edit's two files, and what goes to Downloads
				t.Errorf("%d writes, %+v", at, got)
			}
			break
		}
		unchanged(t, a, got)
		if e := a.question(t, editOf(t, a.tabs, a.id)); e.Problem.Reason != "the disk is full" || len(inside(t, a.down)) != 0 {
			t.Errorf("write %d: %+v", n, e)
		}
	}

	t.Run("the link is lost", func(t *testing.T) {
		a, q := setUp(t)
		a.srv.onRequest(reqOpen, sever, nil)
		unchanged(t, a, a.tabs.AnswerEdit(a.id, q.ID, "server"))
		a.fails(t, "the connection was lost")

		// The same while nobody answers.
		a.again(t)
		q = a.asked(t, mine)
		a.srv.kill()
		a.over(false, errLost)
		a.fails(t, "the connection was lost")
		for _, action := range []string{"server", "overwrite"} {
			unchanged(t, a, a.tabs.AnswerEdit(a.id, q.ID, action))
		}
		a.fails(t, "the connection was lost")
	})

	// macOS asks about the folder, and that waits for the user. Nobody else does.
	for name, during := range map[string]func(t *testing.T, a *asker, q EditQuestion){
		"cancelled": func(t *testing.T, a *asker, q EditQuestion) {
			a.tabs.AnswerEdit(a.id, q.ID, "cancel")
			a.fails(t, "you chose Cancel")
		},
		"typed meanwhile": func(t *testing.T, a *asker, _ EditQuestion) {
			if p := a.tabs.DraftEdit(a.id, "mine, newer\n"); p.Code != "" {
				t.Errorf("%+v", p)
			}
		},
		"closed": func(t *testing.T, a *asker, _ EditQuestion) { a.tabs.CloseEdit(a.id, true) },
	} {
		t.Run(name, func(t *testing.T) {
			a, q := setUp(t)
			asked, allowed := make(chan bool), make(chan bool)
			a.tabs.Downloads = func() (string, error) { asked <- true; <-allowed; return a.down, nil }
			done := make(chan EditAnswer)
			go func() { done <- a.tabs.AnswerEdit(a.id, q.ID, "server") }()
			<-asked
			if again := a.tabs.AnswerEdit(a.id, q.ID, "server"); again != (EditAnswer{}) { // it is on its way
				t.Errorf("%+v", again)
			}
			during(t, a, q)
			close(allowed)
			if got := <-done; got != (EditAnswer{}) {
				t.Errorf("%+v", got)
			}
			e := editOf(t, a.tabs, a.id)
			if r, text := onDisk(t, a.tabs, a.id); r.Baseline != hashOf([]byte("one\n")) || !strings.HasPrefix(text, "mine") || content(t, a.file) != theirs || len(inside(t, a.tabs.EditsDir)) != 1 {
				t.Errorf("%+v, %q", r, text)
			}
			if name == "typed meanwhile" {
				if e.State != EditWaiting || e.Question.Problem.Code != "downloads" || e.Question.Problem.Reason != "your text changed meanwhile" {
					t.Errorf("%+v", e)
				}
			} else if e.State == EditWaiting || e.Question != nil {
				t.Errorf("%+v", e)
			}
		})
	}
}

// "Don't Save" at the end of Get Server's Version: the user's text is on its way into Downloads, and no lock is held.
func TestEditChanged_ClosedAtTheEnd(t *testing.T) { // it sets beforeCommit
	a := newAsker(t, "a.txt", "one\n")
	write(t, a.file, "theirs\n")
	q := a.asked(t, "mine\n")
	before(t, func() { a.tabs.CloseEdit(a.id, false) })
	if got := a.tabs.AnswerEdit(a.id, q.ID, "server"); got != (EditAnswer{}) {
		t.Errorf("%+v", got)
	}
	if left := inside(t, a.tabs.EditsDir); len(left) != 0 || len(a.tabs.Edits()) != 0 {
		t.Errorf("%q, %+v", left, a.tabs.Edits())
	}
	if got := content(t, filepath.Join(a.down, "a (your version).txt")); got != "mine\n" || content(t, a.file) != "theirs\n" {
		t.Errorf("%q in Downloads, %q on the server", got, content(t, a.file))
	}
}

func TestEditChanged_CantOpenHere(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ text, why string }{
		"large":        {strings.Repeat("x\n", maxText/2+1), "text_too_large"},
		"huge":         {"", "too_large"}, // made larger below
		"no text":      {"a\x00b", "not_viewable"},
		"not UTF-8":    {"caf\xe9\n", "not_utf8"},
		"mixed":        {"a\r\nb\n", "mixed_lines"},
		"one long one": {strings.Repeat("x", maxLine+1), "long_line"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAsker(t, "a.txt", "one\n")
			write(t, a.file, c.text)
			if name == "huge" {
				must(t, os.Truncate(a.file, maxOpen+1))
			}
			was := snap(t, a.file)
			q := a.asked(t, "mine\n")
			if q.Why != c.why || q.Server != stampOf(t, a.file) {
				t.Errorf("%+v", q)
			}
			if got := a.tabs.AnswerEdit(a.id, q.ID, "server"); got != (EditAnswer{}) || *editOf(t, a.tabs, a.id).Question != q || len(inside(t, a.down)) != 0 {
				t.Errorf("%+v, %+v", got, a.tabs.Edits())
			}
			if snap(t, a.file) != was {
				t.Error("written before an answer")
			}
			if e := a.overwrite(t, q); e.State != EditOpen || content(t, a.file) != "mine\n" {
				t.Errorf("%+v", e)
			}
		})
	}

	// It could be opened when it was asked about, and can't now: a question with what is there now.
	a := newAsker(t, "a.txt", "one\n")
	write(t, a.file, "theirs\n")
	q := a.asked(t, "mine\n")
	write(t, a.file, "a\x00b")
	if got := a.tabs.AnswerEdit(a.id, q.ID, "server"); got != (EditAnswer{}) {
		t.Errorf("%+v", got)
	}
	if next := a.question(t, editOf(t, a.tabs, a.id)); next.ID == q.ID || next.Why != "not_viewable" || next.Server.Size != 3 || next.Mine != q.Mine || len(inside(t, a.down)) != 0 {
		t.Errorf("%+v", next)
	}
}

func TestEditChanged_LinkMoved(t *testing.T) {
	t.Parallel()
	turn := func(t *testing.T, link, to string) {
		t.Helper()
		must(t, os.Remove(link))
		must(t, os.Symlink(to, link))
	}
	for name, theirs := range map[string]string{"another content": "two, and longer\n", "the same content": "same\n", "the edit's content": "mine\n"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, err := filepath.EvalSymlinks(t.TempDir())
			must(t, err)
			one, two, link := filepath.Join(dir, "v1.conf"), filepath.Join(dir, "v2.conf"), filepath.Join(dir, "current.conf")
			write(t, one, "same\n")
			write(t, two, theirs)
			must(t, os.Chmod(two, 0o600))
			at := time.Unix(1_600_000_000, 0)
			must(t, os.Chtimes(two, at, at))
			must(t, os.Symlink("v1.conf", link))
			a := &asker{dir: dir, file: link, down: t.TempDir()}
			var f Folder
			a.Tab, a.srv, f = opener(t, dir)
			a.tabs.Downloads = func() (string, error) { return a.down, nil }
			o := openText(t, a.Tab, f, "current.conf")
			a.id = o.Edit.ID
			first, was := snap(t, one), snap(t, two)

			turn(t, link, "v2.conf")
			q := a.asked(t, "mine\n")
			if q.Server != (Stamp{int64(len(theirs)), at.Unix()}) {
				t.Errorf("%+v", q)
			}
			a.tabs.AnswerEdit(a.id, q.ID, "cancel")
			if snap(t, one) != first || snap(t, two) != was {
				t.Errorf("after Cancel: %s, %s", snap(t, one), snap(t, two))
			}

			// Back before the answer: that isn't what was asked about.
			q = a.asked(t, "mine\n")
			turn(t, link, "v1.conf")
			if e := a.overwrite(t, q); e.State != EditOpen || content(t, one) != "mine\n" || snap(t, two) != was { // it is the file the edit began with
				t.Errorf("%+v, %q", e, content(t, one))
			}
			first = snap(t, one)

			turn(t, link, "v2.conf")
			q = a.asked(t, "mine, too\n")
			if e := a.overwrite(t, q); e.State != EditOpen || e.Key == o.Key || content(t, two) != "mine, too\n" || snap(t, one) != first {
				t.Errorf("%+v, %q", e, content(t, two))
			}
			if info, err := os.Stat(two); err != nil || info.Mode() != 0o600 {
				t.Errorf("%v, %v", info, err)
			}
			if r, _ := onDisk(t, a.tabs, a.id); string(r.Real) != two || r.Mode != 0o600 || string(r.Path) != link {
				t.Errorf("%+v", r)
			}
			if e := save(t, a.tabs, a.id, "next\n"); e.State != EditOpen || content(t, two) != "next\n" || snap(t, one) != first {
				t.Errorf("%+v, %q", e, content(t, two))
			}

			turn(t, link, "v1.conf")
			q = a.asked(t, "last\n")
			got := a.tabs.AnswerEdit(a.id, q.ID, "server")
			if got.Edit == nil || got.Text != "mine\n" || got.Edit.Key != o.Key || got.Edit.Name != "current.conf" || got.Copy != "current (your version).conf" ||
				content(t, filepath.Join(a.down, got.Copy)) != "last\n" || snap(t, one) != first || content(t, two) != "next\n" {
				t.Errorf("%+v", got)
			}
		})
	}
	t.Run("consent to write into the first", linkMovedInto)
	// What the link leads to has the edit's text already: after Overwrite it is the edit's file, and isn't written.
	a := newAsker(t, "v1.conf", "same\n")
	link := filepath.Join(a.dir, "current.conf")
	must(t, os.Symlink("v1.conf", link))
	a.tabs.CloseEdit(a.id, true)
	a.id = openText(t, a.Tab, goServer(t, a.Tab, Where{Typed: a.dir}), "current.conf").Edit.ID
	two := filepath.Join(a.dir, "v2.conf")
	write(t, two, "mine\n")
	turn(t, link, "v2.conf")
	was := snap(t, two)
	if e := a.overwrite(t, a.asked(t, "mine\n")); e.State != EditOpen || snap(t, two) != was {
		t.Errorf("%+v, %s", e, snap(t, two))
	}
	if e := save(t, a.tabs, a.id, "next\n"); e.State != EditOpen || content(t, two) != "next\n" || content(t, a.file) != "same\n" {
		t.Errorf("%+v, %q", e, content(t, two))
	}
}

// The answer to write into a file is about that file, not about the next one that the link leads to.
func linkMovedInto(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	one, two, link := filepath.Join(dir, "one", "a.conf"), filepath.Join(dir, "two", "a.conf"), filepath.Join(dir, "current.conf")
	turn := func(to string) {
		t.Helper()
		_ = os.Remove(link)
		must(t, os.Symlink(to, link))
	}
	for _, file := range []string{one, two} {
		write(t, file, "same\n")
		locked(t, filepath.Dir(file))
	}
	turn(one)
	a := &asker{dir: dir, file: link, down: t.TempDir()}
	var f Folder
	a.Tab, a.srv, f = opener(t, dir)
	a.id = openText(t, a.Tab, f, "current.conf").Edit.ID
	q := ofKind(t, save(t, a.tabs, a.id, "mine\n"), "into")
	if e := a.answer(t, q, "into"); e.State != EditOpen || content(t, one) != "mine\n" {
		t.Fatalf("%+v, %q", e, content(t, one))
	}

	first, second := snap(t, one), snap(t, two)
	turn(two)
	q = ofKind(t, a.overwrite(t, a.asked(t, "next\n")), "into")
	if q.Folder != "two" || q.Cause != "folder" || snap(t, one) != first || snap(t, two) != second {
		t.Errorf("%+v, %s, %s", q, snap(t, one), snap(t, two))
	}
	if e := a.answer(t, q, "into"); e.State != EditOpen || content(t, two) != "next\n" || snap(t, one) != first {
		t.Errorf("%+v, %q", e, content(t, two))
	}
	second = snap(t, two)
	turn(one)
	if q = ofKind(t, a.overwrite(t, a.asked(t, "last\n")), "into"); q.Folder != "one" || snap(t, one) != first || snap(t, two) != second {
		t.Errorf("back at the first: %+v", q)
	}
}

// A tab that closes during an answer waits for nobody, and keeps the user's version.
func TestEditChanged_TabCloses(t *testing.T) {
	t.Parallel()
	a := newAsker(t, "a.txt", "one\n")
	write(t, a.file, "theirs\n")
	q := a.asked(t, "mine\n")
	a.srv.hold(reqOpen, "")
	done := make(chan EditAnswer)
	go func() { done <- a.tabs.AnswerEdit(a.id, q.ID, "server") }()
	a.srv.waiting(t, 1)
	go func() { <-a.ctx.Done(); a.srv.kill() }() // as ssh ends
	a.tabs.Close(a.ID)
	if got := <-done; got != (EditAnswer{}) {
		t.Errorf("%+v", got)
	}
	testutil.WaitFor(t, 10*time.Second, func() bool { return slices.Equal(inside(t, a.tabs.EditsDir), []string{a.id}) }, "more than the one edit is left")
	if _, text := onDisk(t, a.tabs, a.id); text != "mine\n" || editOf(t, a.tabs, a.id).State != EditKept || content(t, a.file) != "theirs\n" {
		t.Errorf("%q, %+v", text, a.tabs.Edits())
	}
	if _, err := os.Stat(filepath.Join(a.tabs.EditsDir, a.id, "mine")); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}

// Portty is killed when the server's version is here and the user's isn't in Downloads yet.
func TestEditChanged_Crash(t *testing.T) {
	t.Parallel()
	a := newAsker(t, "a.txt", "one\n")
	write(t, a.file, "theirs\n")
	q := a.asked(t, "mine\n")
	left := t.TempDir()
	a.tabs.Downloads = func() (string, error) {
		must(t, os.CopyFS(left, os.DirFS(a.tabs.EditsDir)))
		return a.down, nil
	}
	if got := a.tabs.AnswerEdit(a.id, q.ID, "server"); got.Edit == nil || len(inside(t, left)) != 2 {
		t.Fatalf("%+v, %q", got, inside(t, left))
	}
	next := &Tabs{EditsDir: left}
	all := next.Edits()
	if len(all) != 1 || all[0].ID != a.id || all[0].State != EditKept || all[0].Question != nil || all[0].Unreadable != "" {
		t.Fatalf("%+v", all)
	}
	if r, text := onDisk(t, next, a.id); text != "mine\n" || r.Baseline != hashOf([]byte("one\n")) {
		t.Errorf("%+v, %q", r, text)
	}
}

// The file is gone (FILE-06).

func TestEditGone(t *testing.T) {
	t.Parallel()
	asksGone := func(t *testing.T, a *asker, text string) EditQuestion {
		t.Helper()
		q := ofKind(t, save(t, a.tabs, a.id, text), "gone")
		if q.Server != (Stamp{}) || q.Mine.Size != int64(len(text)) || q.Why != "" || len(parts(t, a.dir)) != 0 {
			t.Errorf("%+v", q)
		}
		return q
	}
	for name, away := range map[string]func(t *testing.T, file string){
		"deleted": func(t *testing.T, file string) { must(t, os.Remove(file)) },
		"renamed": func(t *testing.T, file string) { must(t, os.Rename(file, file+".old")) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAsker(t, "a.txt", "one\n")
			must(t, os.Chmod(a.file, 0o644))
			a.again(t, "-u", "022")
			must(t, os.Chmod(a.file, 0o664)) // after it was opened: the mode counts that it had last
			save(t, a.tabs, a.id, "two\n")
			away(t, a.file)
			q := asksGone(t, a, "mine\n")
			a.others(t, q, "create")
			if snap(t, a.file) != "nothing" {
				t.Error("made before an answer")
			}
			a.answer(t, q, "cancel")
			a.fails(t, "you chose Cancel")
			if snap(t, a.file) != "nothing" {
				t.Error("made after Cancel")
			}
			q = asksGone(t, a, "mine\n")
			if e := a.answer(t, q, "create"); e.State != EditOpen || e.Saved == 0 || content(t, a.file) != "mine\n" || len(parts(t, a.dir)) != 0 {
				t.Errorf("%+v", e)
			}
			if info, err := os.Lstat(a.file); err != nil || info.Mode() != 0o664 {
				t.Errorf("%v, %v", info, err)
			}
			if e := save(t, a.tabs, a.id, "next\n"); e.State != EditOpen || content(t, a.file) != "next\n" {
				t.Errorf("%+v", e)
			}
		})
	}

	t.Run("somebody else has the name", func(t *testing.T) {
		t.Parallel()
		a := newAsker(t, "a.txt", "one\n")
		must(t, os.Remove(a.file))
		q := asksGone(t, a, "mine\n")
		write(t, a.file, "theirs\n")
		was := snap(t, a.file)
		if next := a.question(t, a.answer(t, q, "create")); next.Server.Size != 7 || snap(t, a.file) != was {
			t.Errorf("%+v, %s", next, snap(t, a.file))
		}
		// In the instant before it gets the name.
		must(t, os.Remove(a.file))
		q = asksGone(t, a, "mine\n")
		a.srv.onRequest(reqRename, pass, func() { write(t, a.file, "in between\n"); was = snap(t, a.file) })
		if next := a.question(t, a.answer(t, q, "create")); next.Server.Size != 11 || snap(t, a.file) != was || len(parts(t, a.dir)) != 0 {
			t.Errorf("%+v, %s", next, snap(t, a.file))
		}
	})

	t.Run("its link leads nowhere", func(t *testing.T) {
		t.Parallel()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		must(t, err)
		one, two, link := filepath.Join(dir, "v1.conf"), filepath.Join(dir, "v2.conf"), filepath.Join(dir, "current.conf")
		write(t, one, "one\n")
		must(t, os.Chmod(one, 0o640))
		must(t, os.Symlink("v1.conf", link))
		a := &asker{dir: dir, file: link}
		var f Folder
		a.Tab, a.srv, f = opener(t, dir)
		o := openText(t, a.Tab, f, "current.conf")
		a.id = o.Edit.ID
		must(t, os.Remove(one))
		if e := a.answer(t, asksGone(t, a, "mine\n"), "create"); e.State != EditOpen || content(t, one) != "mine\n" || e.Key != o.Key {
			t.Errorf("%+v", e)
		}
		first := snap(t, one)
		must(t, os.Remove(link))
		must(t, os.Symlink("v2.conf", link))
		if e := a.answer(t, asksGone(t, a, "two\n"), "create"); e.State != EditOpen || content(t, two) != "two\n" || snap(t, one) != first || e.Key == o.Key {
			t.Errorf("%+v", e)
		}
		if info, err := os.Lstat(two); err != nil || info.Mode() != 0o640 {
			t.Errorf("%v, %v", info, err)
		}
		if to, err := os.Readlink(link); err != nil || to != "v2.conf" {
			t.Errorf("the link: %q, %v", to, err)
		}
		if e := save(t, a.tabs, a.id, "next\n"); e.State != EditOpen || content(t, two) != "next\n" {
			t.Errorf("%+v", e)
		}
		// Nobody can say where these lead to.
		for to, why := range map[string]string{"current.conf": errGone.Error(), "no/v3.conf": "the folder “no” is no longer there"} {
			must(t, os.Remove(link))
			must(t, os.Symlink(to, link))
			if e := save(t, a.tabs, a.id, "last\n"); e.State != EditFailed || e.Reason != why {
				t.Errorf("to %s: %+v", to, e)
			}
		}
	})

	t.Run("the folder is gone too, or takes nothing new", func(t *testing.T) {
		t.Parallel()
		a := newAsker(t, "sub/a.txt", "one\n")
		sub := filepath.Dir(a.file)
		must(t, os.Remove(a.file))
		must(t, os.Chmod(sub, 0o500))
		e := a.answer(t, asksGone(t, a, "mine\n"), "create")
		must(t, os.Chmod(sub, 0o700))
		if e.State != EditFailed || e.Reason != errFolder.Error() {
			t.Errorf("%+v", e)
		}
		must(t, os.Remove(sub))
		if e := save(t, a.tabs, a.id, "mine\n"); e.State != EditFailed || e.Reason != "the folder “sub” is no longer there" {
			t.Errorf("%+v", e)
		}
		write(t, sub, "a file of that name\n")
		if e := save(t, a.tabs, a.id, "mine\n"); e.State != EditFailed || e.Reason != "the folder “sub” is no longer there" {
			t.Errorf("%+v", e)
		}
	})

	t.Run("nobody hears that it arrived", func(t *testing.T) {
		t.Parallel()
		a := newAsker(t, "a.txt", "one\n")
		must(t, os.Remove(a.file))
		q := asksGone(t, a, "mine\n")
		a.srv.onRequest(reqRename, lose, nil)
		if e := a.answer(t, q, "create"); e.State != EditFailed || e.Reason != errLost.Error() || content(t, a.file) != "mine\n" {
			t.Errorf("%+v", e)
		}
		a.again(t)
		if e := save(t, a.tabs, a.id, "newer\n"); e.State != EditOpen || content(t, a.file) != "newer\n" {
			t.Errorf("%+v", e)
		}
	})
}

// The file can only be written into (FILE-06).

// locked is a folder that takes no new file until the test is over.
func locked(t *testing.T, dir string) {
	t.Helper()
	must(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

// newInto is an asker whose file is in a folder that takes no new one, so it can only be written into.
func newInto(t *testing.T, text string) *asker {
	t.Helper()
	a := newAsker(t, "etc/a.conf", text)
	locked(t, filepath.Dir(a.file))
	return a
}

// theirs is an asker for the file of another user or group.
func theirs(t *testing.T, o *owned) *asker {
	t.Helper()
	a := &asker{Tab: openTab(t, t.TempDir()), file: "/name"}
	a.tabs.EditsDir = filepath.Join(t.TempDir(), "edits")
	server := served(t, o)
	server.identity = "me@one:22"
	a.up(server, nil)
	opened, err := a.begin(textFile{server: server, full: "/name", real: "/name", mode: 0o644, data: []byte("one\n")}, "key")
	must(t, err)
	a.id = opened.Edit.ID
	return a
}

func TestEditInto_Asks(t *testing.T) {
	t.Parallel()
	refuses := func(what, _ string) error {
		if what == "own" {
			return errors.New("Failure")
		}
		return nil
	}
	for name, c := range map[string]struct {
		uid, gid uint32
		lies     bool
	}{"another owner": {0, 50, false}, "another group": {40, 8, false}, "it only says yes": {40, 8, true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := &owned{uid: 40, gid: 50, lies: c.lies, files: map[string]*ownedFile{"/name": {data: []byte("one\n"), mode: 0o666, uid: c.uid, gid: c.gid, at: time.Unix(1e9, 0)}}}
			if !c.lies {
				o.refuse = refuses
			}
			o.shared = true
			a := theirs(t, o)
			q := ofKind(t, save(t, a.tabs, a.id, "mine\n"), "into")
			if q.Cause != "owner" || string(o.files["/name"].data) != "one\n" || len(o.files) != 1 {
				t.Errorf("%+v, %+v", q, o.files)
			}
			a.others(t, q, "into")
			if e := a.answer(t, q, "into"); e.State != EditOpen || e.Cut || string(o.files["/name"].data) != "mine\n" || o.files["/name"].uid != c.uid || o.files["/name"].gid != c.gid || len(o.files) != 1 {
				t.Errorf("%+v, %+v", e, o.files)
			}
		})
	}
	for name, c := range map[string]struct {
		set   func(t *testing.T) *asker
		cause string
	}{
		"the folder takes no new file": {func(t *testing.T) *asker { return newInto(t, "one\n") }, "folder"},
		"the server can't swap": {func(t *testing.T) *asker {
			a := newAsker(t, "etc/a.conf", "one\n")
			a.again(t, "-P", "posix-rename")
			return a
		}, "no_swap"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := c.set(t)
			was := snap(t, a.file)
			q := ofKind(t, save(t, a.tabs, a.id, "mine\n"), "into")
			if q.Cause != c.cause || q.Folder != "etc" || snap(t, a.file) != was || len(parts(t, a.dir)) != 0 {
				t.Errorf("%+v, %s", q, snap(t, a.file))
			}
			a.others(t, q, "into")
			a.answer(t, q, "cancel")
			a.fails(t, "you chose Cancel")
			next := ofKind(t, save(t, a.tabs, a.id, "mine\n"), "into")
			a.answer(t, q, "into") // the old one
			if e := editOf(t, a.tabs, a.id); next.ID == q.ID || e.State != EditWaiting || e.Cut || snap(t, a.file) != was {
				t.Errorf("%+v, %s", e, snap(t, a.file))
			}
		})
	}
}

func TestEditInto_Writes(t *testing.T) {
	t.Parallel()
	a := newInto(t, "one, and more\n")
	must(t, os.Chmod(a.file, 0o640))
	info, err := os.Stat(a.file)
	must(t, err)
	for i, text := range []string{"mine\n", "", "a longer one than before\n"} {
		e := save(t, a.tabs, a.id, text)
		if i == 0 {
			e = a.answer(t, ofKind(t, e, "into"), "into")
		}
		now, err := os.Stat(a.file)
		if err != nil || e.State != EditOpen || e.Cut || content(t, a.file) != text || !os.SameFile(info, now) || now.Mode() != 0o640 {
			t.Errorf("%+v, %v, %v", e, now, err)
		}
		if r, _ := onDisk(t, a.tabs, a.id); r.Sending != nil || r.Baseline != hashOf([]byte(text)) {
			t.Errorf("%+v", r)
		}
	}
	// The folder takes new files by now: then nothing is written into the file any more.
	must(t, os.Chmod(filepath.Dir(a.file), 0o700))
	if e := save(t, a.tabs, a.id, "swapped\n"); e.State != EditOpen || content(t, a.file) != "swapped\n" {
		t.Errorf("%+v", e)
	}
	if now, err := os.Stat(a.file); err != nil || os.SameFile(info, now) {
		t.Errorf("it was written into: %v", err)
	}

	// Until the file is closed.
	must(t, os.Chmod(filepath.Dir(a.file), 0o500))
	a.tabs.CloseEdit(a.id, true)
	a.id = openText(t, a.Tab, goServer(t, a.Tab, Where{Typed: filepath.Dir(a.file)}), "a.conf").Edit.ID
	ofKind(t, save(t, a.tabs, a.id, "after it was opened again\n"), "into")
	if content(t, a.file) != "swapped\n" {
		t.Errorf("%q", content(t, a.file))
	}
}

func TestEditInto_ChangedMeanwhile(t *testing.T) { // it sets beforeCommit
	a := newInto(t, "one\n")
	at := time.Unix(1_700_000_000, 0)
	must(t, os.Chtimes(a.file, at, at))
	q := ofKind(t, save(t, a.tabs, a.id, "mine\n"), "into")
	write(t, a.file, "two\n") // the same size, in the same second
	must(t, os.Chtimes(a.file, at, at))
	was := snap(t, a.file)
	next := a.question(t, a.answer(t, q, "into"))
	if snap(t, a.file) != was || editOf(t, a.tabs, a.id).Cut {
		t.Errorf("%s", snap(t, a.file))
	}
	// The answer still counts: it was about how, not about what.
	if e := a.overwrite(t, next); e.State != EditOpen || content(t, a.file) != "mine\n" {
		t.Errorf("%+v", e)
	}

	// Right before the file is emptied.
	before(t, func() {
		beforeCommit = nil
		write(t, a.file, "in between\n")
		was = snap(t, a.file)
	})
	a.question(t, save(t, a.tabs, a.id, "next\n"))
	if snap(t, a.file) != was || editOf(t, a.tabs, a.id).Cut {
		t.Errorf("%s, before %s", snap(t, a.file), was)
	}
	if r, _ := onDisk(t, a.tabs, a.id); r.Sending == nil || r.Sending.Into {
		t.Errorf("nothing was written into it: %+v", r.Sending)
	}
}

// lines is a text of n lines, of which no two are alike.
func lines(what string, n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "%s, line %d\n", what, i)
	}
	return b.String()
}

// nth does v to the n-th request of a kind.
func nth(want byte, n int, v verdict) func(byte) verdict {
	return func(kind byte) verdict {
		if kind == want {
			if n--; n == 0 {
				return v
			}
		}
		return pass
	}
}

func TestEditInto_Cut(t *testing.T) {
	t.Parallel()
	first, second, third := lines("first", 5000), lines("second", 5000), lines("third", 4000)
	// cut is an edit whose consented upload of first broke off after two pieces.
	cut := func(t *testing.T) *asker {
		t.Helper()
		a := newInto(t, "one\n")
		q := ofKind(t, save(t, a.tabs, a.id, first), "into")
		a.srv.hook(nth(reqWrite, 3, sever))
		e := a.answer(t, q, "into")
		a.lose(t)
		if e.State != EditFailed || e.Reason != errLost.Error() || !e.Cut || content(t, a.file) != first[:2*pieceSize] {
			t.Fatalf("%+v, %d bytes", e, len(content(t, a.file)))
		}
		if r, text := onDisk(t, a.tabs, a.id); text != first || r.Sending == nil || *r.Sending != (sending{hashOf([]byte(first)), true}) {
			t.Fatalf("%+v", r)
		}
		return a
	}
	whole := func(t *testing.T, a *asker, e Edit, text string) {
		t.Helper()
		if e.State != EditOpen || e.Cut || content(t, a.file) != text {
			t.Errorf("%+v, %d bytes", e, len(content(t, a.file)))
		}
		if r, _ := onDisk(t, a.tabs, a.id); r.Sending != nil || len(r.Parts) != 0 || len(parts(t, a.dir)) != 0 {
			t.Errorf("%+v, %q", r, parts(t, a.dir))
		}
	}

	t.Run("the next one repairs it", func(t *testing.T) {
		t.Parallel()
		a := cut(t)
		whole(t, a, a.again(t), first)
		a = cut(t)
		save(t, a.tabs, a.id, second)
		whole(t, a, a.again(t), second)
	})
	t.Run("cut again, before and in the middle", func(t *testing.T) {
		t.Parallel()
		a := cut(t)
		save(t, a.tabs, a.id, second)
		e := a.hooked(t, nth(reqOpen, 3, sever)) // to ask whether it may be written, to read it, and a part that its folder refuses
		if e.State != EditFailed || !e.Cut || content(t, a.file) != first[:2*pieceSize] {
			t.Errorf("%+v, %d bytes", e, len(content(t, a.file)))
		}
		a.lose(t)
		save(t, a.tabs, a.id, third)
		e = a.hooked(t, nth(reqWrite, 2, sever))
		a.lose(t)
		if e.State != EditFailed || !e.Cut || content(t, a.file) != third[:pieceSize] {
			t.Errorf("%+v, %d bytes", e, len(content(t, a.file)))
		}
		save(t, a.tabs, a.id, second)
		whole(t, a, a.again(t), second)
	})
	t.Run("emptied, and nothing more", func(t *testing.T) {
		t.Parallel()
		a := cut(t)
		must(t, os.Truncate(a.file, 0))
		save(t, a.tabs, a.id, second)
		whole(t, a, a.again(t), second)
	})
	t.Run("somebody else wrote to it", func(t *testing.T) {
		t.Parallel()
		for _, theirs := range []string{"theirs\n", first[:2*pieceSize] + "\n", first + "and more\n"} {
			a := cut(t)
			write(t, a.file, theirs)
			q := a.question(t, a.again(t))
			if content(t, a.file) != theirs || !editOf(t, a.tabs, a.id).Cut {
				t.Errorf("%d bytes", len(content(t, a.file)))
			}
			whole(t, a, a.overwrite(t, q), first)
		}
	})
	t.Run("the link leads elsewhere by then", func(t *testing.T) {
		t.Parallel()
		a := cut(t)
		// Not the edit's file, although it has the beginning too.
		other := filepath.Join(a.dir, "other")
		must(t, os.Mkdir(other, 0o700))
		write(t, filepath.Join(other, "a.conf"), first[:100])
		must(t, os.Rename(filepath.Dir(a.file), filepath.Join(a.dir, "was")))
		must(t, os.Chmod(filepath.Join(a.dir, "was"), 0o700)) // so that the test's folder can go
		must(t, os.Symlink("other", filepath.Dir(a.file)))
		q := a.question(t, a.again(t))
		if e := a.overwrite(t, q); e.State != EditOpen || e.Cut || content(t, a.file) != first || content(t, filepath.Join(a.dir, "was", "a.conf")) != first[:2*pieceSize] {
			t.Errorf("%+v", e)
		}
	})
	t.Run("the app starts anew", func(t *testing.T) {
		t.Parallel()
		a := cut(t)
		tab, _ := restart(t, a.tabs.EditsDir)
		if e := editOf(t, tab.tabs, a.id); e.State != EditKept || !e.Cut {
			t.Errorf("%+v", e)
		}
		adopt(t, tab, a.id)
		a.Tab = tab
		q := ofKind(t, save(t, a.tabs, a.id, second), "into")
		if e := editOf(t, a.tabs, a.id); !e.Cut || content(t, a.file) != first[:2*pieceSize] {
			t.Errorf("%+v", e)
		}
		whole(t, a, a.answer(t, q, "into"), second)
	})
}

// The app is gone at each step of a write into the file. The edit is whole on this Mac, its record tells
// when the server's file may be short, and no question comes but the one about writing into it.
func TestEditInto_CrashAnywhere(t *testing.T) { // it sets replaceFile
	mine, newer := lines("mine", 3000), lines("newer", 3000)
	short := 0
	for _, how := range []string{"a request never arrives", "a request isn't answered", "before the disk", "after the disk"} {
		reached := true
		for n := 0; reached && !t.Failed(); n++ {
			t.Run(fmt.Sprintf("%s, %d", how, n), func(t *testing.T) {
				a := newInto(t, "one\n")
				q := ofKind(t, save(t, a.tabs, a.id, mine), "into")
				var dead atomic.Bool
				requests, writes := 0, 0
				a.srv.hook(func(byte) verdict {
					if dead.Load() {
						return sever
					}
					if requests++; requests-1 != n || strings.Contains(how, "disk") {
						return pass
					}
					dead.Store(true)
					return map[bool]verdict{true: sever, false: lose}[strings.Contains(how, "never")]
				})
				disk(t, func(path string, b []byte) (bool, error) {
					over := errors.New("the app is gone")
					if dead.Load() {
						return true, over
					}
					if writes++; writes-1 != n || !strings.Contains(how, "disk") {
						return false, nil
					}
					dead.Store(true)
					if how == "after the disk" {
						must(t, sshconn.ReplaceFile(path, b))
					}
					return true, over
				})
				a.answer(t, q, "into")
				a.srv.kill()
				replaceFile = sshconn.ReplaceFile
				if !dead.Load() {
					reached = false
					return
				}
				has := content(t, a.file)
				tab, _ := restart(t, a.tabs.EditsDir)
				a.Tab = tab
				if len(tab.tabs.Edits()) == 0 {
					if has != mine {
						t.Errorf("the edit is gone, and the server has %d bytes", len(has))
					}
					return
				}
				e := editOf(t, tab.tabs, a.id)
				if _, text := onDisk(t, tab.tabs, a.id); text != mine || !strings.HasPrefix(mine, has) && has != "one\n" {
					t.Errorf("%d bytes here, %d there", len(text), len(has))
				}
				if has != "one\n" && has != mine {
					if short++; !e.Cut {
						t.Errorf("nobody knows that it is short: %d bytes", len(has))
					}
				}
				adopt(t, tab, a.id)
				if e = a.answer(t, ofKind(t, save(t, tab.tabs, a.id, newer), "into"), "into"); e.State != EditOpen || e.Cut || content(t, a.file) != newer {
					t.Errorf("%+v", e)
				}
			})
		}
	}
	if short < 4 {
		t.Errorf("only %d of them left it short", short)
	}
}

func TestEditInto_SpecialBits(t *testing.T) {
	t.Parallel()
	a := newInto(t, "one\n")
	for _, special := range []fs.FileMode{fs.ModeSetuid, fs.ModeSetgid} {
		must(t, os.Chmod(a.file, 0o755|special))
		was := snap(t, a.file)
		if e := save(t, a.tabs, a.id, "mine\n"); e.State != EditFailed || e.Reason != "the server can't keep its special permissions" || e.Question != nil || snap(t, a.file) != was {
			t.Errorf("%+v, %s", e, snap(t, a.file))
		}
	}
	// It gets them after the user agreed.
	must(t, os.Chmod(a.file, 0o755))
	a.answer(t, ofKind(t, save(t, a.tabs, a.id, "mine\n"), "into"), "into")
	must(t, os.Chmod(a.file, 0o755|fs.ModeSetuid))
	was := snap(t, a.file)
	if e := save(t, a.tabs, a.id, "next\n"); e.State != EditFailed || e.Reason != errBits.Error() || e.Cut || snap(t, a.file) != was {
		t.Errorf("%+v, %s", e, snap(t, a.file))
	}
}

// The same questions for a file in an app of this Mac.

func TestAppQuestion_Server(t *testing.T) {
	t.Parallel()
	const theirs, mine = "theirs, caf\xe9\r\n\n", "mine\n" // no text for Portty's editor
	type both struct {
		*watched
		down string
		q    EditQuestion
	}
	setUp := func(t *testing.T) *both {
		t.Helper()
		b := &both{watched: watching(t, "one\n"), down: t.TempDir()}
		b.tabs.Downloads = func() (string, error) { return b.down, nil }
		write(t, b.target, theirs)
		write(t, b.copy, mine)
		b.look(t, 2)
		b.q = ofKind(t, idle(t, b.tabs, b.id), "changed")
		if b.q.Why != "" {
			t.Fatalf("%+v", b.q)
		}
		b.states()
		return b
	}
	answer := func(b *both) EditAnswer { return b.tabs.AnswerEdit(b.id, b.q.ID, "server") }
	// as before: the server has its version, and the app's copy the user's, which is still watched.
	asBefore := func(t *testing.T, b *both) {
		t.Helper()
		if got := content(t, b.target); got != theirs || content(t, b.copy) != mine || len(b.tabs.Edits()) != 1 {
			t.Errorf("%q, %q, %+v", got, content(t, b.copy), b.tabs.Edits())
		}
		write(t, b.copy, "next\n")
		b.look(t, 2)
		q := ofKind(t, idle(t, b.tabs, b.id), "changed")
		b.tabs.AnswerEdit(b.id, q.ID, "overwrite")
		if e := idle(t, b.tabs, b.id); e.State != EditOpen || content(t, b.target) != "next\n" {
			t.Errorf("%+v, %q", e, content(t, b.target))
		}
	}

	t.Run("both versions", func(t *testing.T) {
		b := setUp(t)
		was := snap(t, b.copy)
		got := answer(b)
		next := got.Edit
		if next == nil || got.Copy != "a (your version).conf" || got.App != "Editor" || got.Text != "" || got.Problem != (Problem{}) {
			t.Fatalf("%+v", got)
		}
		if next.ID == b.id || next.App != "Editor" || next.Tab != b.ID || next.State != EditOpen || next.Name != "a.conf" || next.Path != b.target || next.Edited != 0 || next.Size != int64(len(theirs)) {
			t.Errorf("%+v", next)
		}
		if all := b.tabs.Edits(); len(all) != 1 || all[0] != *next {
			t.Errorf("%+v", all)
		}
		down := filepath.Join(b.down, got.Copy)
		if info, err := os.Lstat(down); err != nil || info.Mode()&0o111 != 0 || content(t, down) != mine || !marked(down) {
			t.Errorf("%v, %v", info, err)
		}
		files := b.asked()
		copy := files[len(files)-1]
		if len(files) != 2 || copy == b.copy || content(t, copy) != theirs || len(inside(t, filepath.Dir(copy))) != 1 || snap(t, b.copy) != was || content(t, b.target) != theirs {
			t.Errorf("%q, %s", files, snap(t, b.copy))
		}
		unmarked(t, copy)
		if info, err := os.Lstat(copy); err != nil || info.Mode() != 0o600 {
			t.Errorf("%v, %v", info, err)
		}

		write(t, b.copy, "in the older window\n")
		b.look(t, 3)
		b.states()
		b.writes.Store(0)
		b.quiet(t, "the older window")
		write(t, copy, "in the newer one\n")
		b.look(t, 2)
		b.saved(t, next.ID, 0)
		if got := content(t, b.target); got != "in the newer one\n" {
			t.Errorf("%q", got)
		}
		later := started(t, b.tabs.EditsDir).Edits()
		if len(later) != 1 || later[0].ID != b.id || later[0].State != EditKept || later[0].Size != int64(len("in the older window\n")) {
			t.Errorf("after a new start: %+v", later)
		}
	})

	t.Run("the app saves while the other one opens", func(t *testing.T) {
		b := setUp(t)
		b.open = func(string) error {
			write(t, b.copy, "in the older window\n")
			b.look(t, 2)
			return nil
		}
		got := answer(b)
		if got.Edit == nil || content(t, filepath.Join(b.down, got.Copy)) != mine {
			t.Fatalf("%+v", got)
		}
		if e := editOf(t, b.tabs, b.id); e.State != EditKept || e.Tab != "" || content(t, b.target) != theirs {
			t.Errorf("%+v", e)
		}
	})

	t.Run("the app saves before that", func(t *testing.T) {
		b := setUp(t)
		b.tabs.Downloads = func() (string, error) {
			write(t, b.copy, "mine too\n")
			b.look(t, 2)
			return b.down, nil
		}
		if got := answer(b); got != (EditAnswer{}) || len(b.asked()) != 1 {
			t.Errorf("%+v, %q", got, b.asked())
		}
		e := editOf(t, b.tabs, b.id)
		if q := ofKind(t, e, "changed"); q.Problem != (Problem{Code: "server", Reason: "your text changed meanwhile"}) && q.Problem != (Problem{Code: "downloads", Reason: "your text changed meanwhile"}) || q.ID != b.q.ID {
			t.Errorf("%+v", q)
		}
		b.tabs.AnswerEdit(b.id, b.q.ID, "overwrite")
		if e := idle(t, b.tabs, b.id); e.State != EditOpen || content(t, b.target) != "mine too\n" {
			t.Errorf("%+v, %q", e, content(t, b.target))
		}
	})

	t.Run("the app fails", func(t *testing.T) {
		b := setUp(t)
		b.open = func(string) error { return errors.New("it is damaged") }
		got := answer(b)
		if got != (EditAnswer{Copy: "a (your version).conf", App: "Editor", Problem: Problem{Code: "app_failed", Reason: "it is damaged", Name: "a.conf"}}) {
			t.Errorf("%+v", got)
		}
		if e := editOf(t, b.tabs, b.id); e.State != EditFailed || e.Reason != "it changed on the server" || e.Tab != b.ID {
			t.Errorf("%+v", e)
		}
		asBefore(t, b)
	})

	t.Run("the app is gone", func(t *testing.T) {
		b := setUp(t)
		b.open = func(string) error { return ErrAppGone }
		if got := answer(b); got != (EditAnswer{Copy: "a (your version).conf", App: "Editor", Problem: Problem{Code: "app_gone", Name: "a.conf"}}) {
			t.Errorf("%+v", got)
		}
		asBefore(t, b)
	})

	t.Run("Downloads fails", func(t *testing.T) {
		b := setUp(t)
		b.tabs.Downloads = func() (string, error) { return "", errors.New("macOS said no") }
		if got := answer(b); got != (EditAnswer{}) || len(b.asked()) != 1 {
			t.Errorf("%+v, %q", got, b.asked())
		}
		if q := ofKind(t, editOf(t, b.tabs, b.id), "changed"); q.ID != b.q.ID || q.Problem != (Problem{Code: "downloads", Reason: "macOS said no"}) || len(inside(t, b.tabs.EditsDir)) != 1 {
			t.Errorf("%+v", q)
		}
		asBefore(t, b)
	})

	t.Run("no writing there any more", func(t *testing.T) {
		b := setUp(t)
		must(t, os.Chmod(b.target, 0o444))
		if got := answer(b); got != (EditAnswer{}) || len(b.asked()) != 1 || len(inside(t, b.down)) != 0 {
			t.Errorf("%+v, %q", got, b.asked())
		}
		if q := ofKind(t, editOf(t, b.tabs, b.id), "changed"); q.Problem.Code != "server" || q.Problem.Reason != "the server doesn't let you change it any more" {
			t.Errorf("%+v", q)
		}
	})

	for end, over := range map[string]func(b *both){
		"Cancel":    func(b *both) { b.tabs.AnswerEdit(b.id, b.q.ID, "cancel") },
		"the close": func(b *both) { b.tabs.Close(b.ID) },
	} {
		t.Run(end+" while macOS waits", func(t *testing.T) {
			b := setUp(t)
			starting, open := make(chan bool, 1), make(chan error, 1)
			b.open = func(string) error { starting <- true; return <-open }
			got := make(chan EditAnswer, 1)
			go func() { got <- answer(b) }()
			<-starting
			began := time.Now()
			over(b)
			if took := time.Since(began); took > EndWithin+time.Second {
				t.Errorf("took %v", took)
			}
			open <- nil
			if a := <-got; a.Edit != nil || a.Problem.Code != "" {
				t.Errorf("%+v", a)
			}
			e := editOf(t, b.tabs, b.id)
			if end == "Cancel" && (e.State != EditFailed || e.Reason != "you chose Cancel") || end != "Cancel" && e.State != EditKept || content(t, b.target) != theirs || content(t, b.copy) != mine {
				t.Errorf("%+v", e)
			}
			files := b.asked()
			if got := content(t, files[len(files)-1]); got != theirs { // the app may have it
				t.Errorf("%q", got)
			}
		})
	}

	t.Run("an edit of an earlier run", func(t *testing.T) {
		b := setUp(t)
		b.tabs.Close(b.ID)
		tab, srv := restart(t, b.tabs.EditsDir)
		d := &appDesk{Tab: tab, server: srv}
		d.serve(t, tab.tabs)
		tab.tabs.Downloads = func() (string, error) { return b.down, nil }
		ask := func() EditQuestion {
			t.Helper()
			if conn := tab.tabs.UploadEdit(b.id); conn != "id:c1" {
				t.Fatalf("%q", conn)
			}
			return ofKind(t, idle(t, tab.tabs, b.id), "changed")
		}
		q := ask()
		d.inApp = func() (MacApp, Problem) { return MacApp{}, Problem{Code: "no_app"} }
		if got := tab.tabs.AnswerEdit(b.id, q.ID, "server"); got.Edit != nil || got.Problem.Code != "no_app" || got.Copy != "" || editOf(t, tab.tabs, b.id).State != EditFailed {
			t.Errorf("%+v", got)
		}
		d.inApp = nil
		got := tab.tabs.AnswerEdit(b.id, ask().ID, "server")
		if got.Edit == nil || got.Edit.Tab != tab.ID || got.App != "Editor" || len(tab.tabs.Edits()) != 1 {
			t.Fatalf("%+v", got)
		}
		files := d.asked()
		write(t, files[0], "next\n")
		d.look(t, 2)
		d.saved(t, got.Edit.ID, 0)
		if got := content(t, b.target); got != "next\n" {
			t.Errorf("%q", got)
		}
	})
}

func TestAppQuestion_Rest(t *testing.T) {
	t.Parallel()
	saves := func(t *testing.T, w *watched, text string) Edit {
		t.Helper()
		write(t, w.copy, text)
		w.look(t, 2)
		return idle(t, w.tabs, w.id)
	}
	t.Run("changed", func(t *testing.T) {
		w := watching(t, "one\n")
		write(t, w.target, "theirs\n")
		q := ofKind(t, saves(t, w, "mine\n"), "changed")
		if q.Mine.Size != 5 || q.Server.Size != 7 || q.Mine.Time == 0 {
			t.Errorf("%+v", q)
		}
		w.tabs.AnswerEdit(w.id, q.ID, "cancel")
		w.failed(t, "you chose Cancel")
		w.look(t, 3)
		w.failed(t, "you chose Cancel")
		next := ofKind(t, saves(t, w, "mine\n"), "changed") // the same content, saved again
		w.tabs.AnswerEdit(w.id, next.ID, "overwrite")
		if e := idle(t, w.tabs, w.id); e.State != EditOpen || content(t, w.target) != "mine\n" {
			t.Errorf("%+v, %q", e, content(t, w.target))
		}
	})
	t.Run("what no text editor can have", func(t *testing.T) {
		for text, why := range map[string]string{"a\x00b": "not_viewable", "%PDF-1.4\n": "not_viewable", "caf\xe9\r\n\n": "", strings.Repeat("x", 600_000): ""} {
			w := watching(t, "one\n")
			write(t, w.target, text)
			if q := ofKind(t, saves(t, w, "mine\n"), "changed"); q.Why != why {
				t.Errorf("%.9q: %+v", text, q)
			}
		}
		w := watching(t, "one\n")
		must(t, os.Truncate(w.target, maxOpen+1))
		q := ofKind(t, saves(t, w, "mine\n"), "changed")
		if got := w.tabs.AnswerEdit(w.id, q.ID, "server"); q.Why != "too_large" || got != (EditAnswer{}) || len(w.asked()) != 1 {
			t.Errorf("%+v, %+v", q, got)
		}
	})
	t.Run("gone", func(t *testing.T) {
		w := watching(t, "one\n")
		must(t, os.Remove(w.target))
		q := ofKind(t, saves(t, w, "mine\n"), "gone")
		w.tabs.AnswerEdit(w.id, q.ID, "create")
		if e := idle(t, w.tabs, w.id); e.State != EditOpen || content(t, w.target) != "mine\n" {
			t.Errorf("%+v", e)
		}
	})
	t.Run("into", func(t *testing.T) {
		w := watching(t, "one, and more\n")
		locked(t, filepath.Dir(w.target))
		info, err := os.Stat(w.target)
		must(t, err)
		q := ofKind(t, saves(t, w, "mine\n"), "into")
		w.tabs.AnswerEdit(w.id, q.ID, "into")
		idle(t, w.tabs, w.id)
		if e := saves(t, w, "next\n"); e.State != EditOpen || content(t, w.target) != "next\n" { // it asks once
			t.Errorf("%+v", e)
		}
		if now, err := os.Stat(w.target); err != nil || !os.SameFile(info, now) {
			t.Errorf("%v", err)
		}
		w.tabs.StopEdit(w.id)
		var e Edit
		e, w.copy = w.opened(t, "a.conf")
		w.id = e.ID
		ofKind(t, saves(t, w, "after it was opened again\n"), "into")
	})
}
