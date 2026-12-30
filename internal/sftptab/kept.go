package sftptab

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/scottkw/portty/internal/sshconn"
)

// Edits without an editor: what an earlier run, a closed tab or Keep for Later left. Nothing of it is uploaded
// before the user asks for it, and what was asked for is on no disk, so another start does nothing of it.

// readAgain takes those edits over that couldn't be read and can be by now. No lock is held.
func (t *Tabs) readAgain() {
	t.edits.mu.Lock()
	bad := slices.DeleteFunc(slices.Clone(t.edits.all), func(e *edit) bool { return e.bad == nil || e.page.Tab != "" })
	t.edits.mu.Unlock()
	for _, e := range bad {
		next := readEdit(e.dir)
		if next.page.Unreadable == e.page.Unreadable {
			continue
		}
		t.edits.mu.Lock()
		i := slices.Index(t.edits.all, e) // else it was discarded meanwhile
		if i >= 0 {
			t.edits.all[i] = next
			t.tell()
		}
		clean := i >= 0 && next.onServer()
		t.edits.mu.Unlock()
		if clean {
			_ = t.settle(next, false)
		}
	}
}

// markGone looks which edits have lost their saved connection. A list that can't be read says nothing. No lock is
// held.
func (t *Tabs) markGone() {
	if t.Connections == "" {
		return
	}
	entries, status := sshconn.OpenCatalog(t.Connections).List()
	if status == sshconn.CatalogUnreadable {
		return
	}
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	changed := false
	for _, e := range t.edits.all {
		id, saved := strings.CutPrefix(e.page.Conn, "id:")
		gone := saved && !slices.ContainsFunc(entries, func(c sshconn.Entry) bool { return c.ID == id })
		changed = changed || gone != e.page.Gone
		e.page.Gone = gone
	}
	if changed {
		t.tell()
	}
}

// UploadEdit uploads an edit that has no editor, with the checks and questions of every upload: at once when a tab
// of its connection has a link, else as soon as one has. conn is the connection, "" when nothing will come of it.
func (t *Tabs) UploadEdit(id string) (conn string) {
	e := t.edit(id)
	if e == nil {
		return ""
	}
	t.markGone()
	t.edits.mu.Lock()
	if e.page.Tab != "" || e.page.Gone || e.bad != nil {
		t.edits.mu.Unlock()
		return ""
	}
	conn = e.page.Conn
	under := e.busy || e.page.Question != nil
	if !under {
		e.saved, e.wanted, e.tab = e.content, true, nil
	}
	t.edits.mu.Unlock()
	if under {
		return conn
	}
	t.mu.Lock()
	open := slices.Collect(maps.Values(t.open))
	t.mu.Unlock()
	for _, tab := range open {
		tab.mu.Lock()
		if tab.key == conn && tab.state.Link == LinkUp {
			tab.uploadWanted()
		}
		tab.mu.Unlock()
	}
	return conn
}

// GiveUp takes back what UploadEdit promised for a connection: its sign-in was given up. The edits stay as they
// are. A tab's lock may be held.
func (t *Tabs) GiveUp(conn string) {
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	for _, e := range t.edits.all {
		if e.page.Tab == "" && e.page.Conn == conn && !e.busy {
			e.wanted = false
		}
	}
}

// EditCopy is what a copy of an edit is called, or why there is none; both are empty when none was wanted.
type EditCopy struct {
	Name    string  `json:"name"` // as shown
	Problem Problem `json:"problem"`
}

// SaveEditCopy writes the text of an edit into the file to, which the user chose and agreed to replace, as a
// download that can't be run. The edit stays as it is.
func (t *Tabs) SaveEditCopy(id, to string) EditCopy {
	dir, name := filepath.Split(to)
	if err := t.saveCopy(id, dir, name); err != nil {
		return EditCopy{Problem: failed(err, name)}
	}
	name, _ = shown(name)
	return EditCopy{Name: name}
}

func (t *Tabs) saveCopy(id, dir, name string) error {
	e := t.edit(id)
	if e == nil {
		return errGone
	}
	if e.bad != nil {
		return e.bad
	}
	src, err := os.Open(e.file("text")) // whole: a newer text would be another file
	if err != nil {
		return err
	}
	defer src.Close()
	at, err := openMacPlace(dir)
	if err != nil {
		return err
	}
	defer at.close()
	defer t.give(at.real(), name)()
	var was *seen
	if now, err := at.lstat(name); err == nil {
		was = &now
	} else if !gone(err) {
		return err
	}
	if err = writeFile(context.Background(), src, at, name, was, "", nil); err == nil {
		err = at.root.Chmod(name, 0o600) // what it replaced could be run, or read by others
	}
	return err
}

// DiscardEdit deletes an edit from this Mac for good, unless it has an editor or is on its way to the server. One
// that is gone already is fine.
func (t *Tabs) DiscardEdit(id string) Problem {
	if e := t.edit(id); e != nil {
		if err := t.settle(e, true); err != nil {
			return failed(err, "")
		}
	}
	return Problem{}
}

func (t *Tab) OpenKept(id string) Opened { return Opened{} }
