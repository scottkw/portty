package sftptab

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// A text of the server in an app of this Mac: the app gets a working copy, alone in its folder, and every save there
// goes the way of every other edit. The user picks the app and the file, never the server: the copy has no execute
// permission, and is only ever opened by naming the app. It has no mark of a download, because with one macOS
// refuses some files in every app (31-RESULTS.md, fact quarantine-open). An app can hold a copy open for as long as
// it likes, so Portty never writes to one again, and only DiscardEdit removes one.

// MacApp is an app of this Mac that texts of servers are opened in. It never comes from the page.
type MacApp struct {
	Path   string // of its bundle
	Bundle string // its bundle ID
	Name   string // as Finder shows it
}

const (
	textEdit    = "com.apple.TextEdit"
	maxAppName  = 30 // characters, or a menu item gets too wide
	noAppName   = "Mac Editor"
	lookEvery   = time.Second
	copyFolder  = "copy"
	copyAllowed = 0o600
)

var errInApp = errors.New("it was opened in an app of this Mac")

// textApp is the app for texts, with a name for the page.
func (t *Tabs) textApp() (MacApp, Problem) {
	if t.App == nil || t.OpenIn == nil {
		return MacApp{}, Problem{Code: "no_app"}
	}
	app, p := t.App()
	name := []rune(strings.TrimSpace(plain(app.Name)))
	app.Name = string(name[:min(len(name), maxAppName)])
	if app.Name == "" && p.Code == "" {
		app.Name = noAppName
	}
	return app, p
}

// TextApp is what the app for texts is called, "" when there is none.
func (t *Tabs) TextApp() string {
	app, p := t.textApp()
	if p.Code != "" {
		return ""
	}
	return app.Name
}

// openInApp is Open for an app of this Mac. The row of the file is there from the start; its X, which is StopEdit,
// ends every step of this. Another opening ends only the reading.
func (t *Tab) openInApp(folder, item int) (o Opened) {
	tabs := t.tabs
	app, no := tabs.textApp()
	defer func() { o.App = app.Name }()
	in, it, err := t.itemOf(folder, item)
	if err != nil {
		return Opened{Problem: failed(err, "")}
	}
	if no.Code != "" {
		return Opened{Problem: named(no.Code, it.name)}
	}
	if tabs.EditsDir == "" {
		return Opened{Problem: failed(errNoPlace, it.name)}
	}
	tabs.load()

	cancelled := Opened{Problem: named("cancelled", it.name)}
	e := t.blank(in.at(it.name), "")
	e.page.App, e.page.State, e.keep = app.Name, EditOpening, true
	ctx, stop := context.WithCancel(t.ctx)
	defer stop()
	e.stop = stop
	if !t.row(e) {
		return cancelled
	}
	shows := false
	defer func() {
		if !shows {
			tabs.unlist(e)
		}
	}()

	op := t.beginOpening(ctx)
	op.app, op.row = app, e
	if it.kind != "file" {
		it.size = 0 // a link's own
	}
	t.showOpening(op, it.name, it.size)
	read, text := t.readFor(op, in, it.name, true)
	given := op.ctx.Err() != nil
	t.endOpening(op) // the wait for the app is none of the pane's
	if given {
		return cancelled
	}
	if text == nil {
		return read
	}

	other, err := t.copyOut(e, *text, read.Key)
	switch {
	case other.Other != nil:
		return other
	case errors.Is(err, errName), errors.Is(err, syscall.EILSEQ), errors.Is(err, syscall.ENAMETOOLONG):
		return Opened{Problem: named("bad_name", it.name)}
	case err != nil:
		return Opened{Problem: failed(err, it.name)}
	case ctx.Err() != nil: // no app knows of the copy yet
		e.disk.Lock()
		defer e.disk.Unlock()
		_ = os.RemoveAll(e.dir)
		return cancelled
	}

	asked := make(chan error, 1) // macOS can wait for the user, for as long as that takes
	go func() { asked <- tabs.OpenIn(app, e.copyFile()) }()
	select {
	case <-ctx.Done(): // the app may still get the copy, so that stays
		return cancelled
	case err = <-asked:
	}
	if err != nil {
		no := named("app_failed", it.name)
		no.Reason = strings.TrimRight(plain(reason(err)), ". ")
		return Opened{Problem: no}
	}
	page, shows := tabs.watchCopy(e) // shows is the one above
	if !shows {
		return cancelled
	}
	return Opened{Kind: "text", Name: page.Name, Key: page.Key, Size: page.Size, Edit: &page}
}

// row puts e among the edits, unless the tab is closing.
func (t *Tab) row(e *edit) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tabs.edits.mu.Lock()
	defer t.tabs.edits.mu.Unlock()
	if t.queue.closing {
		return false
	}
	t.tabs.edits.all = append(t.tabs.edits.all, e)
	t.tabs.tell()
	t.watch()
	return true
}

// unlist takes e out of the edits. What it has on this Mac's disk stays.
func (t *Tabs) unlist(e *edit) {
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	if i := slices.Index(t.edits.all, e); i >= 0 {
		t.edits.all = slices.Delete(t.edits.all, i, i+1)
		t.tell()
	}
}

// StopEdit ends the opening of an edit in its app.
func (t *Tabs) StopEdit(id string) {
	if e := t.edit(id); e != nil && e.stop != nil {
		e.stop()
	}
}

// inUse answers with the edit that has the file key already. t.edits.mu is held.
func (t *Tabs) inUse(key string) (Opened, bool) {
	for _, e := range t.edits.all {
		if e.page.Key != key {
			continue
		}
		code := "open_there"
		if e.page.App == "" {
			if code = "open_here"; e.page.Tab == "" {
				code = "edit_here"
			}
		}
		page := e.page
		return Opened{Key: key, Other: &page, Problem: Problem{Code: code, Name: page.Name}}, true
	}
	return Opened{}, false
}

// rewrites reports whether app would save something else than its user wrote: TextEdit shows a web page instead of
// its text (31-RESULTS.md, fact app-saves). shortcut: by the two endings that were measured, more once others are.
func (app MacApp) rewrites(file string) bool {
	ext := strings.ToLower(path.Ext(file))
	return app.Bundle == textEdit && (ext == ".html" || ext == ".htm")
}

// copyOut gives e its file and a working copy of it, on the disk and with its record first; after an error nothing of
// it is there. Without an error o.Other is what has the file already.
func (t *Tab) copyOut(e *edit, f textFile, key string) (o Opened, err error) {
	edits := &t.tabs.edits
	e.disk.Lock()
	defer e.disk.Unlock()
	edits.mu.Lock()
	o, used := t.tabs.inUse(key)
	if !used {
		e.copy, e.page.Key = path.Base(f.real), key // from here on nobody else can open it
		e.content, e.saved, e.hash = f.data, f.data, hashOf(f.data)
		e.got.Store(int64(len(f.data))) // all of it is here, and the app still has to start
		e.page.Size, e.page.Got = int64(len(f.data)), int64(len(f.data))
		t.tabs.tell()
	}
	edits.mu.Unlock()
	if used {
		return o, nil
	}
	return o, e.lay(f, func() error {
		if err := check(e.copy); err != nil {
			return err
		}
		if err := os.Mkdir(e.file(copyFolder), 0o700); err != nil {
			return err
		}
		file, err := os.OpenFile(e.copyFile(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, copyAllowed)
		if err != nil {
			return err
		}
		_, err = file.Write(f.data)
		if err = errors.Join(err, file.Close()); err == nil {
			e.known, _ = e.stamp()
		}
		return err
	})
}

func (e *edit) copyFile() string { return filepath.Join(e.dir, copyFolder, e.copy) }

// watchCopy says that the app has e, and looks after its copy from now on. No: the tab is closed.
func (t *Tabs) watchCopy(e *edit) (Edit, bool) {
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	if !slices.Contains(t.edits.all, e) || e.page.Tab == "" {
		return Edit{}, false
	}
	e.turn(EditOpen, "")
	t.tell()
	if !t.edits.watched {
		t.edits.watched = true
		go t.watchCopies()
	}
	return e.page, true
}

// watchCopies looks at every copy that an app has, once a second, as long as there are any. It asks the disk rather
// than macOS for news: that also tells of an app that swaps the file or its folder, and forgets nothing.
func (t *Tabs) watchCopies() {
	looks := t.looks
	if looks == nil {
		ticker := time.NewTicker(lookEvery)
		defer ticker.Stop()
		looks = ticker.C
	}
	for range looks {
		var all []*edit
		t.edits.mu.Lock()
		for _, e := range t.edits.all {
			if e.page.App != "" && e.page.Tab != "" && e.page.State != EditOpening {
				all = append(all, e)
			}
		}
		t.edits.watched = len(all) > 0
		t.edits.mu.Unlock()
		if len(all) == 0 {
			return
		}
		for _, e := range all {
			t.look(e)
		}
	}
}

// look uploads what an app saved. A save can take several steps, so it counts once the copy is the same for a second
// time; what can't be read now is tried again. shortcut: that also takes a file that an app has emptied and fills
// later for a save, until 31-07 task 2.
func (t *Tabs) look(e *edit) {
	now, ok := e.stamp()
	steady := ok && now == e.seen
	if e.seen = now; !steady || now == e.known {
		return
	}
	content, now, err := e.readCopy()
	if err != nil {
		return
	}
	e.known = now
	e.disk.Lock()
	defer e.disk.Unlock()
	if tab := t.take(e, content); tab != nil {
		tab.upload(e)
	}
}

// take makes what was read of its copy the newest content of e. tab is the one that watches the copy, nil when there
// is none any more or that is no news. e.disk is held, so a tab that closes meanwhile finds e before or after this.
func (t *Tabs) take(e *edit, content []byte) (tab *Tab) {
	hash := hashOf(content)
	t.edits.mu.Lock()
	news := slices.Contains(t.edits.all, e) && hash != e.hash
	t.edits.mu.Unlock()
	if !news {
		return nil
	}
	now := time.Now().UnixMilli()
	_ = e.note(func(r *record) { r.Edited = now }) // it says when, and no more: the copy itself is safe
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	e.content, e.saved, e.hash = content, content, hash
	e.page.Size, e.page.Edited = int64(len(content)), now
	if e.page.Tab == "" {
		return nil
	}
	return e.tab
}

// stamp changes with every change of a file.
type stamp struct {
	file, size  int64
	at, changed syscall.Timespec
}

// stamp is that of the working copy; no when there is no file.
func (e *edit) stamp() (stamp, bool) {
	info, err := os.Lstat(e.copyFile())
	if err != nil || !info.Mode().IsRegular() {
		return stamp{}, false
	}
	is := info.Sys().(*syscall.Stat_t)
	return stamp{int64(is.Ino), is.Size, is.Mtimespec, is.Ctimespec}, true
}

// readCopy reads the working copy, never through a link, and whole or not at all.
func (e *edit) readCopy() ([]byte, stamp, error) {
	before, _ := e.stamp()
	if before.size > maxOpen {
		return nil, before, errGrown
	}
	at, err := openMacPlace(e.dir)
	if err != nil {
		return nil, before, err
	}
	defer at.close()
	in, err := at.sub(copyFolder)
	if err != nil {
		return nil, before, err
	}
	defer in.close()
	content, _, err := readAll(context.Background(), in, e.copy, maxOpen)
	if after, ok := e.stamp(); err == nil && (!ok || after != before || int64(len(content)) != after.size) {
		err = errMoved
	}
	return content, before, err
}

// inApp reports whether a Mac app has the file key, or left an edit of it. t.edits.mu is held.
func (t *Tabs) inApp(key string) bool {
	return slices.ContainsFunc(t.edits.all, func(e *edit) bool { return e.page.App != "" && e.page.Key == key })
}

// tick tells the page how far the copies of tab are on their way, and whether any is. tab.mu is held.
func (t *Tabs) tick(tab *Tab) (more bool) {
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	news := false
	for _, e := range t.edits.all {
		if e.page.App == "" || e.tab != tab || !e.busy && e.page.State != EditOpening {
			continue
		}
		more = true
		if got := e.got.Load(); got != e.page.Got {
			e.page.Got, e.page.Size, news = got, max(e.page.Size, got), true
		}
	}
	if news {
		t.tell()
	}
	return more
}

// lookWait is how long a question waits for the last look at the copies in Mac apps. A test sets it.
var lookWait = 400 * time.Millisecond
