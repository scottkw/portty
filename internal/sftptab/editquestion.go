package sftptab

import (
	"errors"
	"io"
	"os"
	"slices"
	"time"
)

// EditQuestion is what an upload can't decide by itself. It never changes: another problem or other
// facts make a new one.
type EditQuestion struct {
	ID int `json:"id"` // an answer to another one does nothing
	// Kind is changed: the server has something else than the edit began with; gone: it has no such file any
	// more; into: the file can't be swapped for a new one, only written into, which a cut leaves short.
	Kind   string `json:"kind"`
	Cause  string `json:"cause"`  // into: why, owner (or group), folder or no_swap
	Folder string `json:"folder"` // into: the file's folder, as shown
	Why    string `json:"why"`    // the code, as of Opened, that keeps the server's version from opening here; "" when it can
	Server Stamp  `json:"server"` // what is there
	Mine   Stamp  `json:"mine"`
	// Problem is why the last try to get the server's version changed nothing. Its code is server, or
	// downloads when it was the user's own version that couldn't be put there.
	Problem Problem `json:"problem"`
}

// EditAnswer is what the page has to show after an answer: the edit that took the place of the
// asked one, with its text, and what the user's version is called in Downloads. Edit is nil when
// there is nothing.
type EditAnswer struct {
	Edit *Edit  `json:"edit"`
	Text string `json:"text"`
	Copy string `json:"copy"`
	// App is the Mac app that has Edit, "" for the editor. Problem is why it hasn't, as of Opened: then the asked
	// edit is as it was, but Copy is there all the same.
	App     string  `json:"app"`
	Problem Problem `json:"problem"`
}

// about is one content of one file of the server.
type about struct{ real, hash string }

// asks is the error of an upload that the user has to decide about.
type asks struct {
	EditQuestion
	about
}

func (asks) Error() string { return errNotAsBefore.Error() }

// asks is the question about f, whose content was read. A Mac app opens every text.
func (f there) asks(forApp bool) asks {
	why := "too_large"
	switch {
	case f.now.size > maxOpen:
	case !forApp:
		_, _, why = readText(f.data)
	case notText(f.name, f.data):
		why = "not_viewable"
	default:
		why = ""
	}
	return asks{EditQuestion{Kind: "changed", Why: why, Server: Stamp{f.now.size, time.Unix(0, f.now.time).Unix()}}, about{f.real, f.hash}}
}

// ask puts a new question. edits.mu is held.
func (t *Tabs) ask(e *edit, a asks) {
	t.edits.asked++
	a.ID, a.Mine = t.edits.asked, Stamp{e.page.Size, e.page.Edited / 1000}
	e.about = a.about
	e.turn(EditWaiting, "")
	e.page.Question = &a.EditQuestion
}

// dropQuestions ends the questions of a tab whose link is gone: the next one may lead elsewhere. The one
// to which the server's version is on its way ends with that. tab.mu is held.
func (t *Tabs) dropQuestions(tab *Tab) {
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	for _, e := range t.edits.all {
		if q := e.page.Question; e.tab == tab && q != nil && q.ID != e.getting {
			e.turn(EditFailed, reason(errLost))
			t.tell()
		}
	}
}

// AnswerEdit answers the question of an edit, once: cancel to all of them, overwrite or server, for the
// server's version, to changed, create to gone, into to into. Only server takes its time, and cancel ends it:
// then nothing changes, whatever was fetched.
func (t *Tabs) AnswerEdit(id string, question int, action string) EditAnswer {
	e := t.edit(id)
	if e == nil {
		return EditAnswer{}
	}
	t.edits.mu.Lock()
	q, tab := e.page.Question, e.tab
	if q == nil || q.ID != question || tab == nil || e.getting == question && action != "cancel" {
		action = ""
	}
	switch {
	case action == "cancel":
		e.wanted = false
		e.turn(EditFailed, "you chose Cancel")
		e.news = false
		t.tell()
	case action == "overwrite" && q.Kind == "changed", action == "create" && q.Kind == "gone":
		e.agreed, e.page.Question = e.about, nil
	case action == "into" && q.Kind == "into":
		e.into, e.page.Question = e.about.real, nil
	case action == "server" && q.Kind == "changed" && q.Why == "":
		e.getting = question
		if q.Problem != (Problem{}) {
			next := *q
			next.Problem = Problem{}
			e.page.Question = &next
			t.tell()
		}
	default:
		action = ""
	}
	t.edits.mu.Unlock()
	switch action {
	case "overwrite", "create", "into":
		tab.upload(e)
	case "server":
		done := make(chan EditAnswer, 1)
		tab.mu.Lock()
		if tab.queue.closing {
			done <- EditAnswer{}
		} else {
			tab.queue.working.Go(func() { done <- tab.takeServers(e, question) }) // so a closing tab waits a little for its end
		}
		tab.mu.Unlock()
		return <-done
	}
	return EditAnswer{}
}

// takeServers puts the server's version in the place of e. It is a new edit, whole on this Mac's disk before
// the user's version goes to Downloads, and that is there before e goes: at every instant both versions are
// somewhere, and an error changes nothing. A Mac app gets it as a new copy. What it has of the old one stays, and
// is an edit when the user goes on there.
func (t *Tab) takeServers(e *edit, question int) EditAnswer {
	tabs, forApp := t.tabs, e.page.App != ""
	app, refused, asked, replaced := e.app, Problem{}, false, false
	if forApp && app.Path == "" {
		app, refused = tabs.textApp()
	}
	var next *edit
	var err error
	if refused.Code == "" {
		next, err = t.serversVersion(e, app)
	}
	code, name := "server", ""
	tabs.edits.mu.Lock()
	content, hash := e.content, e.hash
	tabs.edits.mu.Unlock()
	if err == nil && refused.Code == "" {
		code = "downloads"
		name, err = t.toDownloads(e, content)
	}
	waits := func() bool { // else nobody waits for it any more; both locks are held
		q := e.page.Question
		return e.tab == t && !t.queue.closing && q != nil && q.ID == question
	}
	if err == nil && refused.Code == "" && forApp {
		t.mu.Lock()
		tabs.edits.mu.Lock()
		asked = waits() && e.hash == hash
		tabs.edits.mu.Unlock()
		t.mu.Unlock()
		if asked {
			refused = tabs.launch(t.saving, app, next)
		}
	}

	defer func() { // when no lock is held any more
		if replaced && forApp {
			e.disk.Lock()
			_ = e.note(func(r *record) { r.Quiet, r.Sending = hash, nil }) // it is in Downloads; without the note it is kept
			e.disk.Unlock()
			_ = tabs.settle(e, false)
		}
	}()
	e.disk.Lock()
	defer e.disk.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	tabs.edits.mu.Lock()
	defer tabs.edits.mu.Unlock()
	if err == nil && e.hash != hash && !asked { // an app that has the new one already keeps it
		err = errTyped
	}
	q, open := e.page.Question, waits()
	if err == nil && open && refused.Code == "" {
		replaced = true
		i := slices.Index(tabs.edits.all, e)
		if forApp {
			tabs.edits.all = slices.Insert(tabs.edits.all, i, next)
			e.tab, e.keep, e.wanted, e.page.Tab = nil, true, false, ""
			e.turn(EditKept, "")
			tabs.watchCopies()
			page := next.page
			return EditAnswer{Edit: &page, Copy: name, App: app.Name}
		}
		if tabs.edits.all[i] = next; next.page.ReadOnly {
			tabs.edits.all = slices.Delete(tabs.edits.all, i, i+1)
		}
		e.over, e.tab = true, nil
		tabs.tell()
		_ = os.RemoveAll(e.dir) // what stays of it has nothing that isn't in Downloads
		o := next.opened()
		return EditAnswer{Edit: o.Edit, Text: o.Text, Copy: name}
	}
	if asked { // the app may have it
		tabs.setAside(next)
	} else if next != nil {
		_ = os.RemoveAll(next.dir)
	}
	if !open {
		return EditAnswer{}
	}
	e.getting = 0
	var ask asks
	switch {
	case refused.Code != "":
		e.wanted = false
		e.turn(EditFailed, errNotAsBefore.Error())
		tabs.tell()
		refused.Name = e.page.Name
		return EditAnswer{Copy: name, App: app.Name, Problem: refused}
	case errors.As(err, &ask):
		tabs.ask(e, ask)
	case errors.Is(err, errLost) || t.state.Link != LinkUp:
		e.turn(EditFailed, reason(errLost))
	default:
		same := *q
		same.Problem, same.Mine = Problem{Code: code, Reason: reason(err)}, Stamp{e.page.Size, e.page.Edited / 1000}
		e.page.Question = &same
	}
	tabs.tell()
	return EditAnswer{}
}

var (
	errTyped    = errors.New("your text changed meanwhile")
	errReadOnly = errors.New("the server doesn't let you change it any more")
	errRewrites = errors.New("TextEdit would rewrite it")
)

// serversVersion is a new edit of what is in e's file now, in no list yet. The error is asks when this
// editor can't open that. app is the one that is to have it, if it is for one.
func (t *Tab) serversVersion(e *edit, app MacApp) (*edit, error) {
	forApp := e.page.App != ""
	e.disk.Lock()
	rec := e.rec
	e.disk.Unlock()
	f, err := t.find(rec)
	if err == nil {
		err = f.read(t.saving)
	}
	if err != nil {
		return nil, err
	}
	if ask := f.asks(forApp); ask.Why != "" {
		return nil, ask
	}
	text := textFile{server: f.at.remote, full: string(rec.Path), real: f.real, mode: bits(f.was.mode), data: f.data}
	_, text.form, _ = readText(f.data)
	if text.readOnly, err = f.at.readOnly(f.name); err != nil {
		return nil, err
	}
	key := fileKey(rec.Server, f.real)
	switch {
	case !forApp:
		return t.make(text, key)
	case text.readOnly:
		return nil, errReadOnly
	case app.rewrites(f.real):
		return nil, errRewrites
	}
	next := t.blank(text.full, key)
	next.app, next.page.App, next.keep = app, app.Name, true
	next.hold(text, key)
	return next, next.layCopy(text)
}

// toDownloads puts content, the user's version of e, into the Downloads folder, and says what it is called
// there. macOS can ask the user about that folder first, so no lock is held meanwhile.
func (t *Tab) toDownloads(e *edit, content []byte) (string, error) {
	to, err := t.tabs.downloads()
	if err != nil {
		return "", err
	}
	defer to.close()

	src, err := e.asFile(content)
	if err != nil {
		return "", err
	}
	defer src.Close()
	first := besideName(e.page.Name, " (your version)")
	for name := first; ; {
		over := t.tabs.give(to.real(), name)
		err = writeFile(t.saving, src, to, name, nil, "", nil)
		over()
		if err == nil {
			err = flush(to, name) // the only other copy is about to go
		}
		if !errors.Is(err, errExists) {
			return name, err
		}
		if name, err = keepBoth(t.saving, to, first); err == nil {
			_, err = src.Seek(0, io.SeekStart)
		}
		if err != nil {
			return "", err
		}
	}
}

// downloads is the Downloads folder, for the caller to close.
func (t *Tabs) downloads() (*macPlace, error) {
	if t.Downloads == nil {
		return nil, errNoPlace
	}
	dir, err := t.Downloads()
	if err != nil {
		return nil, err
	}
	return openMacPlace(dir)
}

// asFile is content as an open file, which has no name any more.
func (e *edit) asFile(content []byte) (*os.File, error) {
	e.disk.Lock()
	defer e.disk.Unlock()
	if e.over { // or this would make its folder again
		return nil, errGone
	}
	if err := e.write("mine", content); err != nil {
		return nil, err
	}
	defer os.Remove(e.file("mine"))
	return os.Open(e.file("mine"))
}

// flush waits until a file is on the disk itself.
func flush(p *macPlace, name string) error {
	f, err := p.root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
