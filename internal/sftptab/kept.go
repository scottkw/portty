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
	"syscall"
	"time"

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
// of its connection has a link, else as soon as one has. It gives the connection, "" when nothing will come of it.
func (t *Tabs) UploadEdit(id string) string {
	conn, early := t.uploadEdit(id, false)
	if early { // an app empties its file and then writes it
		time.Sleep(lookEvery)
		conn, _ = t.uploadEdit(id, true)
	}
	return conn
}

// uploadEdit is UploadEdit; early: it did nothing, because the copy in a Mac app is empty now and wasn't. With empty
// that counts too.
func (t *Tabs) uploadEdit(id string, empty bool) (conn string, early bool) {
	e := t.edit(id)
	if e == nil {
		return "", false
	}
	t.markGone()
	t.edits.mu.Lock()
	unwatched, had := e.page.App != "" && e.page.Tab == "" && e.bad == nil, len(e.content) > 0
	t.edits.mu.Unlock()
	if unwatched { // the app can have saved since it was read
		e.disk.Lock()
		content, now, err := e.readCopy()
		if early = err == nil && len(content) == 0 && had && !empty; err == nil && !early {
			e.known = now
			t.take(e, content, false)
		}
		e.disk.Unlock()
		if early {
			return "", true
		}
		if err != nil {
			if e = t.unreadable(e, err); e == nil {
				return "", false
			}
		}
	}
	t.edits.mu.Lock()
	if e.page.Tab != "" || e.page.Gone || e.bad != nil {
		t.edits.mu.Unlock()
		return "", false
	}
	conn = e.page.Conn
	under := e.busy || e.page.Question != nil
	if !under {
		e.saved, e.wanted, e.tab, e.into = e.content, true, nil, "" // whether to write into the file is asked anew
	}
	t.edits.mu.Unlock()
	if under {
		return conn, false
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
	return conn, false
}

// unreadable puts what the disk has of e now in its place, whose copy couldn't be read: the list then says why. It gives
// what can be uploaded all the same: e, when that is on its way already, or what could be read this time.
func (t *Tabs) unreadable(e *edit, why error) *edit {
	e.disk.Lock()
	defer e.disk.Unlock()
	_ = e.note(func(r *record) { r.Edited = max(r.Edited, e.page.Edited) }) // or a missing copy counts as one that never was
	next := readEdit(e.dir)
	if next.missing() && next.bad == nil {
		next.bad, next.page.Unreadable = why, reason(why)
	}
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	i := slices.Index(t.edits.all, e)
	switch {
	case e.busy, e.page.Question != nil:
		return e
	case i < 0, e.page.Tab != "":
		return nil
	}
	next.page.Gone = e.page.Gone
	t.edits.all[i], e.over = next, true
	t.tell()
	if next.bad != nil {
		return nil
	}
	return next
}

// setAside takes e out of the edits, and puts its copy among the old ones. t.edits.mu is held.
func (t *Tabs) setAside(e *edit) {
	t.edits.all = slices.DeleteFunc(t.edits.all, func(other *edit) bool { return other == e })
	e.tab, e.wanted, e.into, e.page.Tab = nil, false, "", ""
	e.content, e.saved = nil, nil // its hash is enough, and there can be many
	if e.turn(EditKept, ""); e.copy != "" && !slices.Contains(t.edits.old, e) {
		t.edits.old = append(t.edits.old, e)
	}
}

// missing reports whether readEdit found no copy for a Mac app: there is none yet, somebody took it away, or the app is
// saving it right now.
func (e *edit) missing() bool { return e.known == (stamp{}) && (e.bad == nil || gone(e.bad)) }

// lookAtOld reads those old copies again that is picks and that have changed since they were read. No lock is held.
func (t *Tabs) lookAtOld(is func(record) bool) {
	t.edits.mu.Lock()
	old := slices.Clone(t.edits.old)
	t.edits.mu.Unlock()
	for _, e := range old {
		e.disk.Lock()
		changed := is(e.rec)
		if changed {
			now, err := e.stamp()
			changed = err == nil && now != e.known || err != nil && !gone(err)
		}
		e.disk.Unlock()
		if changed {
			t.again(e)
		}
	}
}

// again reads an old copy anew, and gives what is in its place among the old ones then. nil: it isn't there any more, or
// it has another content now, or can't be read, and is an edit from now on.
func (t *Tabs) again(e *edit) *edit {
	next := readEdit(e.dir)
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	i := slices.Index(t.edits.old, e)
	switch {
	case i < 0, next.missing():
		return nil
	case next.onServer():
		next.content, next.saved = nil, nil
		t.edits.old[i] = next
		return next
	}
	t.edits.old = slices.Delete(t.edits.old, i, i+1)
	t.edits.all = append(t.edits.all, next)
	t.tell()
	return nil
}

// alone reports whether the folder of the copy has nothing else in it, and nothing lies beside that. Save As offers
// that folder, so another file there can be the user's own.
func (e *edit) alone() bool {
	in, err := os.ReadDir(e.file(copyFolder))
	in = slices.DeleteFunc(in, func(i os.DirEntry) bool { return i.Name() == ".DS_Store" }) // Finder's
	return err == nil && len(in) == 1 && len(e.others(".")) == 0
}

// OldCopies counts the copies for Mac apps that nobody watches and that were as on their servers when they were read
// last. One that has changed since isn't counted, nor one with another file beside it; nothing is read for this.
func (t *Tabs) OldCopies() (n int, bytes int64) {
	t.load()
	t.edits.mu.Lock()
	old := slices.Clone(t.edits.old)
	t.edits.mu.Unlock()
	for _, e := range old {
		e.disk.Lock()
		is, err := e.stamp()
		is.changed = e.known.changed // marks of macOS and of backups are no change
		if err == nil && is == e.known && e.alone() {
			n++
			bytes += is.size
		}
		e.disk.Unlock()
	}
	return n, bytes
}

// RemoveCopies removes the copies that OldCopies counts, each read and compared once more right before. The others stay,
// and those that changed are edits from now on. The error is the first copy's that couldn't be removed.
func (t *Tabs) RemoveCopies() (first error) {
	t.load()
	t.edits.mu.Lock()
	old := slices.Clone(t.edits.old)
	t.edits.mu.Unlock()
	for _, e := range old {
		if e = t.again(e); e == nil || !e.alone() {
			continue
		}
		err := t.settle(e, true)
		if errors.Is(err, errSavedAgain) { // in between
			t.again(e)
		} else if first == nil {
			first = err
		}
	}
	return first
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
// that is gone already is fine. Other files beside its copy go to Downloads first.
func (t *Tabs) DiscardEdit(id string) Discarded {
	d := Discarded{Moved: []string{}}
	e := t.edit(id)
	if e == nil {
		return d
	}
	err := t.settle(e, true)
	if errors.Is(err, errBeside) {
		if err = t.moveOthers(e, &d.Moved); err == nil {
			err = t.settle(e, true)
		}
	}
	if err != nil {
		d.Problem = failed(err, "")
		d.Problem.Reason = reason(err) // macOS's own no has none
	}
	return d
}

// Discarded is what became of an edit that was to go.
type Discarded struct {
	Moved   []string `json:"moved"`   // what lay beside its copy, as it is called in Downloads now
	Problem Problem  `json:"problem"` // why the edit is still there
}

// others are the names in the folder of the copy of e, or beside that (in "."), that can be the user's own. Next to the
// copy, what begins with a dot or ends in "~" is an editor's; without it that can be the copy itself, under another
// name. A link holds nothing. A folder that can't be read can't be emptied either.
func (e *edit) others(in string) (names []string) {
	if at, err := os.Lstat(e.file(in)); err != nil || !at.IsDir() {
		return nil
	}
	all, _ := os.ReadDir(e.file(in))
	is := func(name string) bool {
		return slices.ContainsFunc(all, func(i os.DirEntry) bool { return i.Name() == name })
	}
	copied := in == copyFolder && is(e.copy)
	for _, i := range all {
		n := i.Name()
		switch own, _, _ := strings.Cut(n, ".tmp-"); { // of sshconn.ReplaceFile
		case n == ".DS_Store", kind(i.Type()) == "link", copied && (n == e.copy || strings.HasPrefix(n, ".") || strings.HasSuffix(n, "~")):
		case in == "." && (n == copyFolder || slices.Contains([]string{"edit.json", "text", "sent", "mine"}, own)):
		default:
			names = append(names, n)
		}
	}
	return names
}

// moveOthers moves the others of e into Downloads, beside what has their names there, and tells moved. An app that has
// one open goes on with it there. macOS can ask the user about that folder first, so no lock is held.
func (t *Tabs) moveOthers(e *edit, moved *[]string) error {
	to, err := t.downloads()
	if err != nil {
		return err
	}
	defer to.close()
	for _, in := range []string{copyFolder, "."} {
		if err := e.moveFrom(in, to, moved); err != nil {
			return err
		}
	}
	return nil
}

func (e *edit) moveFrom(folder string, to *macPlace, moved *[]string) error {
	names := e.others(folder)
	if len(names) == 0 {
		return nil
	}
	in, err := openMacPlace(e.file(folder))
	if err != nil {
		return err
	}
	defer in.close()
	for _, item := range names {
		name := item
		for err = moveNew(in, item, to, name); errors.Is(err, errExists); {
			if name, err = keepBoth(context.Background(), to, item); err == nil {
				err = moveNew(in, item, to, name)
			}
		}
		if errors.Is(err, syscall.EXDEV) {
			err = errOtherDisk
		}
		if err != nil {
			return err
		}
		name, _ = shown(name)
		*moved = append(*moved, name)
	}
	return nil
}

// asksFor answers with the edits of the file key that have no editor, if there are any: opening it anew beside
// them would make a second version. forApp: those of a Mac app, else those of Portty's editor. t.edits.mu is held.
func (t *Tabs) asksFor(key, name string, forApp bool) (Opened, bool) {
	var kept []Edit
	for _, e := range t.edits.all {
		if e.page.Tab == "" && e.page.Key == key && (e.page.App != "") == forApp {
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
	if e.page.App != "" {
		return t.openKeptInApp(e)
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
	kept, _ := t.tabs.asksFor(e.page.Key, "", false)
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
	case q != nil && q.ID == e.getting, e.busy && e.tab != t: // the upload would end with the other tab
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
	InApps  int      `json:"inApps"`  // files that are open in Mac apps, also those of Unsent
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
	files, inApps, unkept := map[string]bool{}, map[string]bool{}, maps.Clone(unkept)
	for _, e := range t.edits.all {
		why, lost := unkept[e.page.ID]
		delete(unkept, e.page.ID)
		if of != nil && e.tab != of || conn != "" && e.page.Conn != conn {
			continue
		}
		file := cmp.Or(e.page.Key, e.page.ID)
		if e.page.App != "" && e.page.Tab != "" && e.page.State != EditOpening {
			if len(inApps) == 0 {
				c.App = e.page.App
			} else if c.App != e.page.App {
				c.App = ""
			}
			inApps[file] = true
		}
		switch {
		case lost, e.page.Unsafe != "":
			c.Unsafe++
			c.Reason = cmp.Or(c.Reason, e.page.Unsafe, why)
		case e.page.State == EditOpen && !e.ahead, e.page.State == EditOpening, e.page.Missing:
			continue
		default:
			files[file] = true // one file can have several
		}
		if e.writing {
			c.Writing = append(c.Writing, e.page.Name)
		} else if e.page.Cut {
			c.Cut = append(c.Cut, e.page.Name)
		}
	}
	c.Unsent, c.InApps = len(files), len(inApps)
	for _, why := range unkept { // text of an edit that isn't there any more
		c.Unsafe++
		c.Reason = cmp.Or(c.Reason, why)
	}
	return c
}

// any reports whether there is something to say.
func (c EditCounts) any() bool { return c.Unsent+c.Unsafe+c.InApps > 0 }
