package sftptab

// Phase 31 (FILE-05): the file changed on the server since the user last knew it. Nothing is written
// before an answer, and an answer counts only for what was asked. Downloads is an invented folder.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	a.Tab, a.srv, f = opener(t, dir)
	a.tabs.Downloads = func() (string, error) { return a.down, nil }
	a.id = openText(t, a.Tab, f, name).Edit.ID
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
	if e.State != EditWaiting || e.Question == nil || e.Reason != "" || e.Question.Kind != "changed" {
		t.Fatalf("no question: %+v", e)
	}
	return *e.Question
}

// overwrite answers, and gives the edit once that is over.
func (a *asker) overwrite(t *testing.T, q EditQuestion) Edit {
	t.Helper()
	if got := a.tabs.AnswerEdit(a.id, q.ID, "overwrite"); got != (EditAnswer{}) {
		t.Errorf("%+v", got)
	}
	return idle(t, a.tabs, a.id)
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
	again := startServer(t)
	again.remote.identity = "me@one:22"
	a.up(again.remote, nil)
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
		again := startServer(t)
		again.remote.identity = "me@one:22"
		a.up(again.remote, nil)
		q = a.asked(t, mine)
		again.kill()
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
