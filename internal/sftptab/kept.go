package sftptab

import (
	"cmp"
	"context"
	"errors"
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
	unwatched := e.page.App != "" && e.page.Tab == "" && e.bad == nil
	t.edits.mu.Unlock()
	if unwatched { // the app can have saved since it was read
		e.disk.Lock()
		content, now, err := e.readCopy()
		if err == nil {
			e.known = now
			t.take(e, content, false)
		}
		e.disk.Unlock()
		if err != nil {
			return ""
		}
	}
	t.edits.mu.Lock()
	if e.page.Tab != "" || e.page.Gone || e.bad != nil {
		t.edits.mu.Unlock()
		return ""
	}
	conn = e.page.Conn
	under := e.busy || e.page.Question != nil
	if !under {
		e.saved, e.wanted, e.tab, e.into = e.content, true, nil, "" // whether to write into the file is asked anew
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
	var src *os.File
	var err error
	if e.page.App == "" {
		src, err = os.Open(e.file("text")) // whole: a newer text would be another file
	} else {
		var content []byte
		if content, _, err = e.readCopy(); err == nil { // an app can write into its copy at any time
			src, err = e.asFile(content)
		}
	}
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

// asksFor answers with the edits of the file key that have no editor, if there are any: opening it anew beside
// them would make a second version. t.edits.mu is held.
func (t *Tabs) asksFor(key, name string) (Opened, bool) {
	var kept []Edit
	for _, e := range t.edits.all {
		if e.page.Tab == "" && e.page.Key == key && e.page.App == "" {
			kept = append(kept, e.page)
		}
	}
	return Opened{Kind: "text", Name: name, Key: key, Kept: kept}, kept != nil
}

var (
	errEditGone = errors.New("the edit is no longer on this Mac")
	errSeveral  = errors.New("there are several edits of it")
)

// OpenKept opens an editor in this tab for an edit that has none, with its text, its state and its question. What
// it began with stays, so its next upload checks as ever. It goes by this tab's connection from now on, which leads
// to the same server.
func (t *Tab) OpenKept(id string) Opened {
	e := t.tabs.edit(id)
	if e == nil {
		return Opened{Problem: failed(errEditGone, "")}
	}
	e.disk.Lock()
	defer e.disk.Unlock()
	o, open, err := t.takeKept(e, false)
	if err == nil && !open {
		if e.rec.Conn != t.key {
			err = e.note(func(r *record) { r.Conn = t.key })
		}
		if err == nil {
			o, _, err = t.takeKept(e, true)
		}
	}
	if err != nil {
		return Opened{Problem: failed(err, e.page.Name)}
	}
	return o
}

// takeKept says whether an editor of this tab can have e, and gives it one with take. open: it has one already,
// also of another tab. e.disk is held.
func (t *Tab) takeKept(e *edit, take bool) (o Opened, open bool, err error) {
	p := t.pane(Server)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tabs.edits.mu.Lock()
	defer t.tabs.edits.mu.Unlock()
	kept, _ := t.tabs.asksFor(e.page.Key, "")
	q := e.page.Question
	switch {
	case !slices.Contains(t.tabs.edits.all, e):
		return o, false, errEditGone
	case e.page.Tab != "":
		return e.opened(), true, nil
	case e.bad != nil:
		return o, false, e.bad
	case t.tabs.inApp(e.page.Key):
		return o, false, errInApp
	case p == nil || t.queue.closing:
		return o, false, errLost
	case p.side.(remote).identity != e.rec.Server:
		return o, false, errOtherServer
	case len(kept.Kept) > 1:
		return o, false, errSeveral
	case q != nil && q.ID == e.getting:
		return o, false, errInUse
	}
	if take {
		e.tab, e.keep, e.page.Tab, e.page.Conn, e.page.Gone = t, true, t.ID, t.key, false
		if e.page.State == EditKept {
			e.turn(EditEdited, "")
		}
		if !e.busy {
			e.into = "" // that was agreed to until its last editor closed
		}
		t.tabs.tell()
	}
	return e.opened(), false, nil
}

// EditCounts is what the questions before an end say of edits.
type EditCounts struct {
	Unsent  int      `json:"unsent"`  // files whose edits aren't on their server, and are kept on this Mac
	InApps  int      `json:"inApps"`  // files that are open in Mac apps
	App     string   `json:"app"`     // the app, when it is one
	Writing []string `json:"writing"` // the files that are being written into right now, as shown
	Cut     []string `json:"cut"`     // the others that may be cut short on their server
	Unsafe  int      `json:"unsafe"`  // edits whose newest text isn't on this Mac's disk; none of Unsent
	Reason  string   `json:"reason"`  // why, of the first
}

// CountEdits counts what an SFTP tab takes with it, or what a connection or, with neither, the app has. Rows that
// nobody is uploading lose nothing with their tab. unkept are the edits, by ID, whose newest text the page has but
// couldn't put on the disk, and why. A save in a Mac app counts from the moment it is made.
func (t *Tabs) CountEdits(tab, conn string, unkept map[string]string) EditCounts {
	t.load()
	var of *Tab
	if tab != "" {
		if of = t.Get(tab); of == nil {
			return EditCounts{Writing: []string{}, Cut: []string{}}
		}
	}
	t.lastLooks()
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	return t.countEdits(of, conn, unkept)
}

// countEdits is CountEdits; t.edits.mu is held.
func (t *Tabs) countEdits(of *Tab, conn string, unkept map[string]string) EditCounts {
	c := EditCounts{Writing: []string{}, Cut: []string{}}
	files, unkept := map[string]bool{}, maps.Clone(unkept)
	for _, e := range t.edits.all {
		why, lost := unkept[e.page.ID]
		delete(unkept, e.page.ID)
		if of != nil && e.tab != of || conn != "" && e.page.Conn != conn {
			continue
		}
		switch {
		case lost, e.page.Unsafe != "":
			c.Unsafe++
			c.Reason = cmp.Or(c.Reason, e.page.Unsafe, why)
		case e.page.State == EditOpen && !e.ahead, e.page.State == EditOpening:
			continue
		default:
			files[cmp.Or(e.page.Key, e.page.ID)] = true // one file can have several
		}
		if e.writing {
			c.Writing = append(c.Writing, e.page.Name)
		} else if e.page.Cut {
			c.Cut = append(c.Cut, e.page.Name)
		}
	}
	c.Unsent = len(files)
	for _, why := range unkept { // text of an edit that isn't there any more
		c.Unsafe++
		c.Reason = cmp.Or(c.Reason, why)
	}
	return c
}

// any reports whether there is something to say.
func (c EditCounts) any() bool { return c.Unsent > 0 || c.Unsafe > 0 }
