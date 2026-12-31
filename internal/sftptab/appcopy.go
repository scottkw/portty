package sftptab

import (
	"cmp"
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
// it likes, so Portty never writes to one again, and only DiscardEdit and RemoveCopies remove one.

// MacApp is an app of this Mac that texts of servers are opened in. It never comes from the page.
type MacApp struct {
	Path   string // of its bundle
	Bundle string // its bundle ID
	Name   string // as Finder shows it
}

const (
	textEdit     = "com.apple.TextEdit"
	maxAppName   = 30 // characters, or a menu item gets too wide
	noAppName    = "Mac Editor"
	lookEvery    = time.Second
	emptyLooks   = 5
	missingLooks = 10 // seconds; the longest save measured has no file for 0.2 (31-RESULTS.md, fact app-saves)
	copyFolder   = "copy"
	copyAllowed  = 0o600
)

var errInApp = errors.New("it was opened in an app of this Mac")

// ErrAppGone is OpenIn's answer when the app isn't there any more, or is none for texts: then no other one is used.
var ErrAppGone = errors.New("the app isn't on this Mac any more")

// AppName is what an app is called for the page: without control characters, and short.
func AppName(name string) string {
	short := []rune(strings.TrimSpace(plain(name)))
	return cmp.Or(string(short[:min(len(short), maxAppName)]), noAppName)
}

// textApp is the app for texts, with a name for the page.
func (t *Tabs) textApp() (MacApp, Problem) {
	if t.App == nil || t.OpenIn == nil {
		return MacApp{}, Problem{Code: "no_app"}
	}
	app, p := t.App()
	if p.Code != "no_app" {
		app.Name = AppName(app.Name)
	}
	return app, p
}

// TextApp is what the app for texts is called, "" when there is none.
func (t *Tabs) TextApp() string {
	app, p := t.textApp()
	if p.Code == "no_app" { // one that is gone is still the user's choice
		return ""
	}
	return app.Name
}

// openInApp is Open for an app of this Mac. The row of the file is there from the start; its X, which is StopEdit,
// ends every step of this. Another opening ends only the reading.
func (t *Tab) openInApp(folder, item int) (o Opened) {
	tabs := t.tabs
	app, no := tabs.textApp()
	closed := ""
	defer func() {
		if o.Closed = closed; o.App == "" {
			o.App = app.Name
		}
	}()
	in, it, err := t.itemOf(folder, item)
	if err != nil {
		return Opened{Problem: failed(err, "")}
	}
	if e := tabs.openThere(in.identity, in.at(it.name)); e != nil {
		return t.openAgain(e)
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
	e.app, e.page.App, e.page.State, e.keep = app, app.Name, EditOpening, true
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
	used := func(o Opened) Opened { // by another path than now, or in another tab
		tabs.unlist(e)
		if other := o.Other; other != nil && other.App != "" && other.Tab != "" && other.State != EditOpening {
			if e := tabs.edit(other.ID); e != nil {
				return t.openAgain(e)
			}
		}
		return o
	}
	if text == nil {
		return used(read)
	}

	other, err := t.copyOut(e, *text, read.Key)
	if closed = other.Closed; closed != "" {
		if e := tabs.edit(closed); e != nil {
			_ = tabs.settle(e, false) // it is kept when a text came right now
		}
	}
	switch {
	case other.Other != nil, other.Kept != nil:
		return used(other)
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

	if no := tabs.launch(ctx, app, e); no.Code != "" { // the app may still get the copy, so that stays
		return Opened{Problem: no}
	}
	page, shows := tabs.watchCopy(e) // shows is the one above
	if !shows {
		return cancelled
	}
	return page.inApp()
}

// inApp answers an opening with e, which an app has.
func (e Edit) inApp() Opened {
	return Opened{Kind: "text", Name: e.Name, Key: e.Key, Size: e.Size, Edit: &e, App: e.App}
}

// launch opens the copy of e in app, and waits for what macOS says of that, but not beyond ctx: it can ask the user,
// for as long as that takes. Then the problem is cancelled, and the app may still get the copy.
func (t *Tabs) launch(ctx context.Context, app MacApp, e *edit) Problem {
	asked := make(chan error, 1)
	go func() { asked <- t.OpenIn(app, e.copyFile()) }()
	select {
	case <-ctx.Done():
		return Problem{Code: "cancelled", Name: e.page.Name}
	case err := <-asked:
		if errors.Is(err, ErrAppGone) {
			return Problem{Code: "app_gone", Name: e.page.Name}
		}
		if err != nil {
			return Problem{Code: "app_failed", Reason: strings.TrimRight(plain(reason(err)), ". "), Name: e.page.Name}
		}
	}
	return Problem{}
}

// openThere is the edit whose copy an app has and that was opened by this path of this server, nil for none; one whose
// copy is missing can't be opened again. The server isn't asked: by another path the same file is found once it was.
func (t *Tabs) openThere(identity, full string) *edit {
	t.edits.mu.Lock()
	all := slices.DeleteFunc(t.inApps(), func(e *edit) bool { return e.page.Missing })
	t.edits.mu.Unlock()
	for _, e := range all {
		e.disk.Lock()
		same := e.rec.Server == identity && string(e.rec.Path) == full
		e.disk.Unlock()
		if same {
			return e
		}
	}
	return nil
}

// openAgain opens the copy of e, which an app has, once more in that app.
func (t *Tab) openAgain(e *edit) Opened {
	no := t.tabs.launch(t.ctx, e.app, e)
	if no.Code != "" {
		return Opened{Problem: no, App: e.app.Name}
	}
	t.tabs.edits.mu.Lock()
	defer t.tabs.edits.mu.Unlock()
	return e.page.inApp()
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
	if slices.Contains(t.edits.all, e) {
		t.setAside(e)
		t.tell()
	}
}

// StopEdit ends the opening of an edit in its app, or the watching of its copy: what is saved there later stays on
// this Mac. An upload that runs goes on to its end.
func (t *Tabs) StopEdit(id string) {
	e := t.edit(id)
	if e == nil || e.page.App == "" {
		return
	}
	t.edits.mu.Lock()
	opening, stop := e.page.State == EditOpening, e.stop
	t.edits.mu.Unlock()
	if opening {
		stop()
	} else {
		t.letGo(e, true)
	}
}

// SaveEditAgain uploads what a Mac app saved once more, after a failure.
func (t *Tabs) SaveEditAgain(id string) {
	e := t.edit(id)
	if e == nil {
		return
	}
	t.edits.mu.Lock()
	tab, ok := e.tab, e.page.App != "" && e.page.Tab != "" && e.page.State == EditFailed
	t.edits.mu.Unlock()
	if ok {
		tab.upload(e)
	}
}

// closable reports whether e is open in Portty's editor and as on its server, so that it can be closed without a
// word. edits.mu is held.
func (e *edit) closable() bool {
	return e.page.App == "" && e.page.Tab != "" && e.page.State == EditOpen && !e.busy && e.page.Unsafe == ""
}

// inUse answers with the edit that has the file key already, and rather with one that is open than with one that is
// only kept, and of those rather with one of Portty's editor. forApp: one whose copy is missing doesn't count, since
// closeClean ends it. t.edits.mu is held.
func (t *Tabs) inUse(key string, forApp bool) (Opened, bool) {
	var found *edit
	for _, e := range t.edits.all {
		if e.page.Key == key && !e.closable() && !(forApp && e.page.Missing) && (found == nil || e.page.Tab != "" || found.page.Tab == "" && e.page.App == "") {
			found = e
		}
	}
	if found == nil {
		return Opened{}, false
	}
	code := "open_there"
	if found.page.App == "" {
		if code = "open_here"; found.page.Tab == "" {
			code = "edit_here"
		}
	}
	page := found.page
	return Opened{Key: key, Other: &page, Problem: Problem{Code: code, Name: page.Name}}, true
}

// usedForApp is inUse for an app: what one has left of the file, and nothing is doing anything with, is asked about.
// t.edits.mu is held.
func (t *Tabs) usedForApp(key, name string) (Opened, bool) {
	o, used := t.inUse(key, true)
	if e := o.Other; used && e.App != "" && (e.State == EditKept || e.State == EditFailed && e.Tab == "") {
		return t.asksFor(key, name, true)
	}
	return o, used
}

// openKeptInApp is OpenKept for an edit of a Mac app: its own copy opens again, in the app of today, and is watched from
// then on. It is read anew for that, since the app can have saved since. Until the app has it e stays as it was.
func (t *Tab) openKeptInApp(e *edit) (o Opened) {
	tabs := t.tabs
	app, no := tabs.textApp()
	name := e.page.Name
	defer func() { o.App = cmp.Or(o.App, app.Name) }()
	if no.Code != "" {
		return Opened{Problem: Problem{Code: no.Code, Name: name}}
	}
	next, o := func() (*edit, Opened) {
		e.disk.Lock()
		defer e.disk.Unlock()
		if o, ok := t.mayWatch(e, nil); !ok {
			return nil, o
		}
		next := readEdit(e.dir)
		err := next.bad
		if err == nil && next.missing() {
			err = errGone
		}
		if err == nil && app.rewrites(string(next.rec.Real)) {
			return nil, Opened{Problem: Problem{Code: "would_rewrite", Name: name}}
		}
		next.app, next.page.App = app, app.Name
		if err == nil {
			err = next.note(func(r *record) { r.App, r.Conn = app.Name, t.key })
		}
		if err != nil {
			return nil, Opened{Problem: failed(err, name)}
		}
		return next, Opened{}
	}()
	if next == nil {
		return o
	}
	if no := tabs.launch(t.ctx, app, next); no.Code != "" {
		return Opened{Problem: no}
	}
	e.disk.Lock()
	o, _ = t.mayWatch(e, next)
	e.disk.Unlock()
	if closed := tabs.edit(o.Closed); closed != nil {
		_ = tabs.settle(closed, false) // it is kept when a text came right now
	}
	return o
}

// mayWatch says whether this tab can watch the copy of e, which nobody watches; ok is false when it can't, and then o
// says why, or that it is watched already. With next, which is e as it was read just now, that takes the place of e and
// is watched. e.disk is held.
func (t *Tab) mayWatch(e, next *edit) (o Opened, ok bool) {
	p, tabs := t.pane(Server), t.tabs
	t.mu.Lock()
	defer t.mu.Unlock()
	tabs.edits.mu.Lock()
	defer tabs.edits.mu.Unlock()
	kept, _ := tabs.asksFor(e.page.Key, "", true)
	used, _ := tabs.inUse(e.page.Key, true)
	var err error
	switch {
	case !slices.Contains(tabs.edits.all, e):
		err = errEditGone
	case len(kept.Kept) > 1: // the next one says which of them it found first
		err = errSeveral
	case used.Other != nil && used.Other.ID != e.page.ID, e.busy, e.page.Question != nil:
		return used, false
	case e.page.Tab != "":
		return e.page.inApp(), false
	case p == nil || t.queue.closing:
		err = errLost
	case p.side.(remote).identity != e.rec.Server:
		err = errOtherServer
	}
	if err != nil {
		return Opened{Problem: failed(err, e.page.Name)}, false
	}
	if next == nil {
		return Opened{}, true
	}
	closed := tabs.closeClean(e.page.Key)
	e.over, tabs.edits.all[slices.Index(tabs.edits.all, e)] = true, next
	next.tab, next.seen = t, next.known
	next.page.Tab, next.page.Conn, next.page.Saved = t.ID, t.key, e.page.Saved
	if next.turn(EditOpen, ""); !next.onServer() {
		next.turn(EditFailed, cmp.Or(e.page.Reason, "you haven't uploaded it yet"))
		next.news = false
	}
	tabs.tell()
	tabs.watchCopies()
	o = next.page.inApp()
	o.Closed = closed
	return o, true
}

// closeClean closes the editor of Portty that has the file key without changes, and says which edit that was, "" for
// none. The caller settles it. An edit of it whose copy is missing goes among the old ones. edits.mu is held.
func (t *Tabs) closeClean(key string) (closed string) {
	for _, e := range slices.Clone(t.edits.all) {
		switch {
		case e.page.Key != key:
		case e.closable():
			e.keep, e.page.Tab, e.wanted, closed = true, "", false, e.page.ID
		case e.page.Missing:
			t.setAside(e)
		}
	}
	return closed
}

// rewrites reports whether app would save something else than its user wrote, or couldn't save it: TextEdit shows a web
// page instead of its text (31-RESULTS.md, facts app-saves and textedit-kinds). These are macOS's endings for web pages.
// shortcut: .rtf isn't here, because that is TextEdit's own format; an ending macOS learns later has to be added.
func (app MacApp) rewrites(file string) bool {
	if app.Bundle != textEdit {
		return false
	}
	switch strings.ToLower(path.Ext(file)) {
	case ".html", ".htm", ".shtml", ".shtm", ".xhtml", ".xhtm", ".xht", ".webarchive":
		return true
	}
	return false
}

// copyOut gives e its file and a working copy of it, on the disk and with its record first; after an error nothing of
// it is there. Without an error o.Other, or o.Kept, is what has the file already. o.Closed is the edit that was open in Portty's
// editor without changes: that is closed, and the caller settles it.
func (t *Tab) copyOut(e *edit, f textFile, key string) (o Opened, err error) {
	edits := &t.tabs.edits
	e.disk.Lock()
	defer e.disk.Unlock()
	edits.mu.Lock()
	o, used := t.tabs.usedForApp(key, e.page.Name)
	if !used {
		o.Closed = t.tabs.closeClean(key)
		e.hold(f, key) // from here on nobody else can open it
		t.tabs.tell()
	}
	edits.mu.Unlock()
	if used {
		return o, nil
	}
	return o, e.layCopy(f)
}

// hold gives e the content of f, and its copy a name. edits.mu is held when others know e.
func (e *edit) hold(f textFile, key string) {
	e.copy, e.page.Key = path.Base(f.real), key
	e.content, e.saved, e.hash = f.data, f.data, hashOf(f.data)
	e.got.Store(int64(len(f.data))) // all of it is here, and the app still has to start
	e.page.Size, e.page.Got = int64(len(f.data)), int64(len(f.data))
}

// layCopy puts e, which holds f, and its working copy on the disk. e.disk is held when others know e.
func (e *edit) layCopy(f textFile) error {
	return e.lay(f, func() error {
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
		if _, err = file.Write(f.data); err == nil {
			err = syncCopy(file) // or a power cut can leave it empty, which would count as the user's edit
		}
		if err = errors.Join(err, file.Close()); err == nil {
			e.known, err = e.stamp()
			e.seen = e.known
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
	t.watchCopies()
	return e.page, true
}

// watchCopies sees to it that the copies in apps are looked at. t.edits.mu is held.
func (t *Tabs) watchCopies() {
	if !t.edits.watched {
		t.edits.watched = true
		go t.lookOn()
	}
}

// lookOn looks at every copy that an app has, once a second, as long as there are any. It asks the disk rather than
// macOS for news: that also tells of an app that swaps the file or its folder, and forgets nothing.
func (t *Tabs) lookOn() {
	for {
		if t.pause != nil {
			t.pause()
		} else {
			time.Sleep(lookEvery) // no ticker: after a slow round two looks could be at one time
		}
		t.edits.mu.Lock()
		all := t.inApps()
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

// inApps are the edits whose copies are watched. t.edits.mu is held.
func (t *Tabs) inApps() (all []*edit) {
	for _, e := range t.edits.all {
		if e.page.App != "" && e.page.Tab != "" && e.page.State != EditOpening {
			all = append(all, e)
		}
	}
	return all
}

// look uploads what an app saved, by these rules (31-RESULTS.md, fact app-saves). A save can take several steps, so
// it counts once two looks saw the same. A copy that is missing, or empty and wasn't, is most often one that is being
// saved: a missing one is said in the row after missingLooks, an empty one counts after emptyLooks. What is no file, or
// can't be read, is said there too. All of them are looked at again.
func (t *Tabs) look(e *edit) {
	e.disk.Lock()
	defer e.disk.Unlock()
	is, err := e.stamp()
	if is != e.seen {
		e.seen, e.same = is, 0
		return
	}
	e.same++
	t.edits.mu.Lock()
	odd, had := e.odd, len(e.content) > 0
	t.edits.mu.Unlock()
	var content []byte
	switch {
	case gone(err):
		if e.same < missingLooks {
			return
		}
		err = errMissing
	case err != nil:
	case is == e.known && !odd, is.size == 0 && had && e.same < emptyLooks:
		return
	default:
		var now stamp
		if content, now, err = e.readCopy(); now != is || errors.Is(err, errMoved) { // it is being written
			return
		}
	}
	if err != nil {
		t.strange(e, err)
		return
	}
	save := is // macOS and backups set marks, which is no save
	save.changed = e.known.changed
	saved := odd || save != e.known
	e.known = is
	if tab := t.take(e, content, saved); tab != nil {
		tab.upload(e)
	}
}

var errMissing = errors.New("its copy was renamed, moved or deleted, so later saves stay on this Mac")

// strange says in the row of e why its copy can't be uploaded, unless that says more by now. That a copy is missing
// waits until the server has what was saved before. e.disk is held.
func (t *Tabs) strange(e *edit, why error) {
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	if e.page.Tab == "" || e.busy || e.page.Question != nil {
		return
	}
	missing := errors.Is(why, errMissing)
	if missing {
		if e.ahead = false; !e.onServer() {
			return
		}
	}
	e.odd = true
	if text := reason(why); e.page.State != EditFailed || e.page.Reason != text {
		e.turn(EditFailed, text)
		e.page.Missing = missing
		t.tell()
	}
}

// take makes what was read of its copy the newest content of e. tab is the one to upload it with, nil for nobody: when
// no tab watches the copy any more, or that is no news. saved: the app saved it, so what the server didn't take is
// tried again although it is the same. e.disk is held, so a tab that closes meanwhile finds e before or after this.
func (t *Tabs) take(e *edit, content []byte, saved bool) (tab *Tab) {
	hash := hashOf(content)
	t.edits.mu.Lock()
	news := hash != e.hash
	if e.ahead = false; e.odd && !news && e.page.State == EditFailed && e.onServer() {
		e.turn(EditOpen, "")
		t.tell()
	}
	e.odd = false
	again := saved && !e.onServer() && !e.busy && e.page.Question == nil
	listed := slices.Contains(t.edits.all, e)
	t.edits.mu.Unlock()
	if !listed { // it is an old copy by now, and is read again when those are looked at
		e.known = stamp{}
	}
	if !listed || !news && !again {
		return nil
	}
	now := time.Now().UnixMilli()
	if news {
		_ = e.note(func(r *record) { r.Edited = now }) // it says when, and no more: the copy itself is safe
	}
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	if news {
		e.content, e.saved, e.hash = content, content, hash
		e.page.Size, e.page.Edited = int64(len(content)), now
	}
	if q := e.page.Question; e.page.Tab == "" || q != nil && q.ID == e.getting { // the server's version is about to take its place
		return nil
	}
	return e.tab
}

// lookWait is how long a question waits for the last look at the copies in Mac apps. A test sets it.
var lookWait = 400 * time.Millisecond

// lastLooks notices what apps saved since the last look, before a question counts edits: a disk that hangs doesn't
// hold that up for long. No lock is held.
func (t *Tabs) lastLooks() {
	t.edits.mu.Lock()
	all := t.inApps()
	t.edits.mu.Unlock()
	waitUntil(time.Now().Add(lookWait), func() {
		for _, e := range all {
			e.disk.Lock()
			t.notice(e)
			e.disk.Unlock()
		}
	})
}

// notice marks e when its copy has something that wasn't taken yet, or may get it right now. It waits for nothing and
// uploads nothing: as long as the copy is watched the next looks do. e.disk is held.
func (t *Tabs) notice(e *edit) {
	is, err := e.stamp()
	if err == nil && is == e.known || gone(err) && e.seen == is && e.same > 0 { // missing for longer: it was moved away
		return
	}
	at, hash := time.Now().UnixMilli(), ""
	if err == nil {
		at = is.saved()
		if content, _, err := e.readCopy(); err == nil {
			hash = hashOf(content)
		}
	}
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	if e.ahead = hash != e.hash; e.ahead {
		e.page.Edited = at
	}
}

// stamp changes with every change of a file.
type stamp struct {
	file, size  int64
	at, changed syscall.Timespec
}

// saved is when its content changed last, in Unix milliseconds.
func (s stamp) saved() int64 { return time.Unix(s.at.Unix()).UnixMilli() }

var errNoFile = errors.New("the copy on this Mac isn't a file any more")

// stamp is that of the working copy, which is no file when the error is errNoFile. No link is followed.
func (e *edit) stamp() (stamp, error) {
	in, err := os.Lstat(e.file(copyFolder))
	if err != nil {
		return stamp{}, err
	}
	info := in
	if in.IsDir() {
		if info, err = os.Lstat(e.copyFile()); err != nil {
			return stamp{}, err
		}
	}
	is := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !in.IsDir() {
		err = errNoFile
	}
	return stamp{int64(is.Ino), is.Size, is.Mtimespec, is.Ctimespec}, err
}

// readCopy reads the working copy, never through a link, and whole or not at all.
func (e *edit) readCopy() ([]byte, stamp, error) {
	before, err := e.stamp()
	if err == nil && before.size > maxOpen {
		err = errGrown
	}
	if err != nil {
		return nil, before, err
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
	if after, no := e.stamp(); err == nil && (no != nil || after != before || int64(len(content)) != after.size) {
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
			if e.page.Got, news = got, true; e.page.State == EditOpening { // a server's file can be larger than it said
				e.page.Size = max(e.page.Size, got)
			}
		}
	}
	if news {
		t.tell()
	}
	return more
}
