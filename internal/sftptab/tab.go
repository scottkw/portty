// Package sftptab holds the SFTP tabs of the Mac app: which folder each pane
// shows and what is in it. The page gets IDs and shown names; the real names
// stay here, as the bytes they are. Only the app's own package may import this:
// no file is reachable through the background service, a share link or another Mac.
package sftptab

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
)

// The two sides of a tab.
const (
	Mac    = "mac"
	Server = "server"
)

// maxItems is how many items of a folder are shown.
const maxItems = 10_000

// Item is one row.
type Item struct {
	ID    int    `json:"id"`    // stays the same while the pane stays in this folder, also after a re-read
	Name  string `json:"name"`  // as shown
	Exact bool   `json:"exact"` // false: Name is an escaped form of the real name
	Kind  string `json:"kind"`  // file, folder, link, other
	Size  int64  `json:"size"`
	Time  int64  `json:"time"` // Unix seconds; 0 when it isn't known
	Mode  int    `json:"mode"` // the permission bits, special ones included
}

// Folder is what a pane shows.
type Folder struct {
	ID       int    `json:"id"`
	Path     string `json:"path"` // as shown; home is ~ on the Mac
	Name     string `json:"name"` // its own name, for messages
	Up       string `json:"up"`   // the enclosing folder's; "" when there is none
	Items    []Item `json:"items"`
	More     bool   `json:"more"`     // it has more than 10,000 items
	Unusable int    `json:"unusable"` // items left out for their names
	Select   int    `json:"select"`   // item to select: the folder one came from, or the file whose path was typed
	Missing  string `json:"missing"`  // the folder that is gone, when home was opened instead
}

// Where is where a pane goes; the first field that is set counts. All zero: the
// folder last used for this server, else home.
type Where struct {
	Typed  string `json:"typed"`
	Up     bool   `json:"up"`
	Item   int    `json:"item"`   // a folder, or a link to one, of Folder
	Folder int    `json:"folder"` // the folder Up, Item and a relative Typed start from; alone: read it again
}

// Problem says why a pane stays where it is.
type Problem struct {
	// "", failed, no_folder, private (macOS refuses), broken_link, cancelled, installing;
	// for a change also those in manage.go, for a file those of Opened.
	Code   string `json:"code"`
	Reason string `json:"reason"` // why, as the end of a sentence
	Name   string `json:"name"`   // the folder or path the message names
}

// side is what both panes need of a file system. Paths use "/" on both.
type side interface {
	home() (string, error)
	join(dir, name string) string // cleaned, so name can be a relative path
	parent(dir string) string     // dir itself at the top
	stat(path string) (fs.FileInfo, error)
	lstat(path string) (fs.FileInfo, error)
	readlink(path string) (string, error)
	// list reads at most maxItems items, links as links; more says there are others.
	list(dir string) (items []fs.FileInfo, more bool, err error)
	place(dir string) (place, error)       // for changes; the caller closes it
	inside(dir, item string) (bool, error) // whether dir is the folder item or lies in it, links followed
}

// Tabs are the open SFTP tabs. The zero value works, and remembers no folder.
type Tabs struct {
	File string // where the last folders are kept; set before the first use
	// Connections is the folder of the saved connections, read at every attempt.
	Connections string
	Emit        func(State) // told every change of a tab; set before the first use, must not call back
	// Service is who a tab asks whether to save a sign-in; nil for nobody.
	Service func(tab string) sshconn.Service
	// EditsDir is where the edited files are kept; without it no text opens. EmitEdits is told every
	// change of one, with all of them; it must not call back.
	EditsDir  string
	EmitEdits func([]Edit)
	// Notice is told once of each failure and each question of a file in a Mac app, right after EmitEdits: the user may
	// be looking at that app. It must not call back, and must not take long.
	Notice    func(Edit)
	Downloads func() (string, error) // the user's Downloads folder; nil for none
	// App is the Mac app for texts of servers, or why there is none: no_app or app_gone. OpenIn opens one file in it,
	// and returns once macOS said how that went, which can take long.
	App    func() (MacApp, Problem)
	OpenIn func(app MacApp, file string) error

	ticks <-chan time.Time // instead of a clock for progress, in tests
	pause func()           // instead of the second between two looks at the copies in Mac apps, in tests

	// mu comes before a Tab's.
	mu     sync.Mutex
	next   int
	open   map[string]*Tab
	ending []*Tab          // closed ones that still clear up
	forgot map[string]bool // deleted connections, whose open tabs must not bring them back

	taken taken
	edits edits

	installing bool // an update has begun: no transfer and no upload of an edit starts any more
}

// Tab is one SFTP tab.
type Tab struct {
	ID     string
	Target sshconn.Target
	tabs   *Tabs
	key    string // the connection: id:{ID} or alias:{alias}
	ctx    context.Context
	close  context.CancelFunc
	mac    *pane

	saving     context.Context // for the uploads of edits; it ends a little before ctx
	stopSaving context.CancelFunc

	link   sync.WaitGroup // the running attempt or connection
	notNow atomic.Bool    // Not Now was answered to the question to save

	mu      sync.Mutex
	state   State
	server  *pane              // nil until the server's files could be read; it outlives the link
	giveUp  context.CancelFunc // ends the attempt
	asked   int                // the last question's ID
	answer  chan<- reply       // for the open question
	queue   queue
	opening *opening // nil while no file is being opened
}

// Open makes a tab for target. key names the connection, home is this Mac's
// home folder.
func (t *Tabs) Open(target sshconn.Target, key string, home string) *Tab {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.next++
	tab := &Tab{ID: "sftp-" + strconv.Itoa(t.next), Target: target, tabs: t, key: key, mac: &pane{side: local{home}, tilde: home}}
	tab.state = State{Tab: tab.ID, Server: target.Server(), Port: target.Port}
	tab.ctx, tab.close = context.WithCancel(context.Background())
	tab.saving, tab.stopSaving = context.WithCancel(tab.ctx)
	if t.open == nil {
		t.open = map[string]*Tab{}
	}
	t.open[tab.ID] = tab
	return tab
}

// Get is the open tab id, nil when there is none.
func (t *Tabs) Get(id string) *Tab {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.open[id]
}

// EndWithin is the longest that Close and CloseAll take. Who tells the app to quit can be
// an installer that kills it after 5 seconds (updater.StopWait), and the rest of the quit
// has to fit in, too.
const EndWithin = 4 * time.Second

// Close ends a tab, its transfers and its connection; one that isn't open is fine.
func (t *Tabs) Close(id string) {
	t.mu.Lock()
	tab := t.open[id]
	delete(t.open, id)
	if tab != nil {
		t.ending = append(t.ending, tab)
	}
	t.mu.Unlock()
	if tab != nil {
		t.end(tab)
	}
}

// CloseAll ends every tab, and waits for those that are being closed already.
func (t *Tabs) CloseAll() {
	t.mu.Lock()
	t.ending = slices.AppendSeq(t.ending, maps.Values(t.open))
	t.open = nil
	all := slices.Clone(t.ending)
	t.mu.Unlock()
	t.end(all...)
}

// end ends tabs; doing it twice, or twice at once, does no harm. The transfers get 2
// seconds to remove their unfinished copies, or to finish a replacement that is in its last
// step. An upload of an edit goes on for the first of them, and has the second for that. Then
// ssh is told to end, which takes at most 2, and with it goes whatever still waits for an
// answer of the server and holds a copy on the Mac.
func (t *Tabs) end(tabs ...*Tab) {
	last := time.Now().Add(EndWithin)
	for _, tab := range tabs {
		tab.stopTransfers()
	}
	waitUntil(time.Now().Add(closeWait), func() { // a disk that hangs may not hold up the end: what is on it stays
		for _, tab := range tabs {
			t.closeEdits(tab)
		}
	})
	first := time.Now().Add(closeWait)
	for _, tab := range tabs {
		time.AfterFunc(closeWait/2, tab.stopSaving)
	}
	for _, tab := range tabs {
		waitUntil(first, tab.queue.working.Wait)
	}
	for _, tab := range tabs {
		tab.end()
	}
	for _, tab := range tabs {
		waitUntil(last, tab.link.Wait)
		waitUntil(last, tab.queue.working.Wait)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ending = slices.DeleteFunc(t.ending, func(tab *Tab) bool { return slices.Contains(tabs, tab) })
}

// The states of a tab's connection; "" before the first attempt.
const (
	LinkConnecting   = "connecting"
	LinkUp           = "up"
	LinkCancelled    = "cancelled"
	LinkFailed       = "failed"
	LinkLost         = "lost" // it was up; only Reconnect goes on from here
	LinkReconnecting = "reconnecting"
	LinkGone         = "gone" // lost, and the connection isn't saved or configured any more
)

// State is everything of a tab but its lists.
type State struct {
	Tab      string    `json:"tab"`
	Link     string    `json:"link"`
	Error    string    `json:"error"`  // failed: an sshconn.SFTP* kind
	Said     string    `json:"said"`   // failed: ssh's own text
	Reason   string    `json:"reason"` // lost: why a reconnect failed, as the end of a sentence; ssh's own last line
	Server   string    `json:"server"` // user@host, the host, or the alias, as of the newest attempt
	Port     int       `json:"port"`   // 0 when the connection sets none
	Notice   string    `json:"notice"` // connecting: which saved sign-in is used, or a notice of ssh
	Question *Question `json:"question"`

	Transfers Totals    `json:"transfers"`
	Conflict  *Conflict `json:"conflict"` // the open question of a transfer
	Count     *Count    `json:"count"`    // the open question of a delete
	Opening   *Opening  `json:"opening"`  // the file that is being opened
	// These go up when a transfer put a file into the folder on show, at most once a
	// second: the page reads it again.
	MacGot    int `json:"macGot"`
	ServerGot int `json:"serverGot"`
}

// Question is the open question of a sign-in, an sshconn.Question with an ID.
type Question struct {
	ID    int    `json:"id"`
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Line  string `json:"line"`
	Key   string `json:"key"`
	Other bool   `json:"other"`
}

type reply struct {
	ok   bool
	text []byte
}

// State is the tab as it is now.
func (t *Tab) State() State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

// set changes the state and tells the page. t.mu is held, so that the page gets
// the changes in their order.
func (t *Tab) set(change func(*State)) {
	change(&t.state)
	if t.tabs.Emit != nil && t.ctx.Err() == nil && !t.queue.closing {
		t.tabs.Emit(t.state)
	}
}

// to is the same tab with another state of its link, and nothing left of the one before.
func (s State) to(link string) State {
	return State{Tab: s.Tab, Server: s.Server, Port: s.Port, Link: link, Transfers: s.Transfers, MacGot: s.MacGot, ServerGot: s.ServerGot}
}

// Connect starts ssh for the server's side, unless it runs already or was lost.
func (t *Tab) Connect() { t.attempt(LinkConnecting, "", LinkCancelled, LinkFailed) }

// Reconnect brings the server's side back after a lost link. The folders keep
// their IDs; reading the one on show again is up to the page.
func (t *Tab) Reconnect() { t.attempt(LinkReconnecting, LinkLost) }

// attempt starts ssh when the link is in one of the states from.
func (t *Tab) attempt(link string, from ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ctx.Err() != nil || !slices.Contains(from, t.state.Link) {
		return
	}
	ctx, cancel := context.WithCancel(t.ctx)
	t.giveUp = cancel
	t.set(func(s *State) { *s = s.to(link) })
	t.link.Go(func() {
		defer cancel()
		t.over(link == LinkReconnecting, t.run(ctx))
	})
}

// over is the end of the connection, or of the attempt at it, as for State.ended.
func (t *Tab) over(again bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state.Link == LinkUp {
		t.server.letGo()
		t.queue.drop()
		t.queue.stopCount()
		t.tabs.dropQuestions(t)
	} else if why := (sshconn.SFTPError{}); errors.As(err, &why) && why.Kind == sshconn.SFTPCancelled {
		t.tabs.GiveUp(t.key)
	}
	t.set(func(s *State) {
		*s = s.ended(again, err)
		t.tell(s)
	})
}

// ended is the state after the connection, or the attempt at it, ended with err.
// again: the attempt was a reconnect.
func (s State) ended(again bool, err error) State {
	why := sshconn.SFTPError{Kind: sshconn.SFTPFailed, Said: err.Error()}
	errors.As(err, &why)
	switch {
	case s.Link == LinkUp, again && why.Kind == sshconn.SFTPCancelled:
		return s.to(LinkLost)
	case why.Kind == sshconn.SFTPCancelled:
		return s.to(LinkCancelled)
	case again && errors.Is(err, sshconn.ErrNotFound):
		return s.to(LinkGone)
	case again && why.Kind != sshconn.SFTPHostKey:
		s = s.to(LinkLost)
		if s.Reason = lastLine(why.Said); s.Reason == "" {
			s.Reason = "ssh didn't say why"
		}
		return s
	}
	s = s.to(LinkFailed)
	s.Error, s.Said = why.Kind, why.Said
	return s
}

// run connects to what is saved or configured now, stays for as long as the
// connection does, and says why it ended.
func (t *Tab) run(ctx context.Context) error {
	target, err := sshconn.Again(t.Target, t.tabs.Connections, t.mac.tilde)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.set(func(s *State) { s.Server, s.Port = target.Server(), target.Port })
	t.mu.Unlock()
	conn, err := sshconn.StartSFTP(ctx, target, t)
	if err != nil {
		return err
	}
	server, err := newRemote(conn)
	if err == nil {
		server.user, server.identity = conn.User(), conn.Identity()
		t.up(server, func() {
			if t.tabs.Service != nil {
				conn.SignedIn(t.tabs.Service(t.ID), &t.notNow)
			}
		})
		_ = server.client.Wait()
	}
	_ = conn.Close()
	return conn.Err()
}

// up makes server the server's side, with the folders of the one before if it is the same
// server; opened is called once it has shown a folder.
func (t *Tab) up(server remote, opened func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	next := &pane{side: server, opened: opened}
	if t.server != nil {
		t.server.mu.Lock()
		next.lastID = t.server.lastID // an ID never stands for something else
		if t.server.side.(remote).identity == server.identity {
			next.kept = t.server.kept
		}
		t.server.mu.Unlock()
	}
	t.server = next
	t.set(func(s *State) { *s = s.to(LinkUp) })
	t.sweep()
	t.uploadWanted()
	if !t.queue.closing {
		t.queue.working.Go(func() { t.tabs.lookAtOld(func(r record) bool { return r.Server == server.identity }) })
	}
}

// CancelConnect gives a running attempt up.
func (t *Tab) CancelConnect() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state.Link == LinkConnecting || t.state.Link == LinkReconnecting {
		t.giveUp()
	}
}

// end ends the connection for good; t.link has it.
func (t *Tab) end() {
	t.mu.Lock() // no Connect after this
	defer t.mu.Unlock()
	t.close()
}

// Ask puts a question of the sign-in to the page and waits for its answer.
func (t *Tab) Ask(ctx context.Context, q sshconn.Question) ([]byte, bool) {
	answer := make(chan reply, 1)
	t.mu.Lock()
	t.asked++
	id := t.asked
	t.answer = answer
	t.set(func(s *State) {
		s.Question = &Question{ID: id, Kind: q.Kind, Text: q.Text, Line: q.Line, Key: q.Key, Other: q.Other}
	})
	t.mu.Unlock()
	select {
	case r := <-answer:
		return r.text, r.ok
	case <-ctx.Done():
		t.Answer(id, false, "") // closes the dialog
		return nil, false
	}
}

// Answer answers the question id, once; ok false gives the attempt up. A late
// answer does nothing.
func (t *Tab) Answer(id int, ok bool, text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state.Question == nil || t.state.Question.ID != id {
		return
	}
	t.answer <- reply{ok, []byte(text)}
	t.set(func(s *State) { s.Question = nil })
}

// Say shows a line while the tab connects.
func (t *Tab) Say(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.set(func(s *State) { s.Notice = line })
}

// pane is one side of a tab.
type pane struct {
	side  side
	tilde string // the folder shown as ~; "" for none

	mu     sync.Mutex
	opened func()             // called after the first folder; nil once it was
	stop   context.CancelFunc // ends the wait for the read before
	lastID int
	kept   []*folder // the folder on show, and the one it was opened from
}

// folder is what the page's IDs stand for. It never changes: a re-read makes a new one.
type folder struct {
	id    int
	path  string
	ids   map[string]int
	items map[int]entry
}

type entry struct {
	name, kind string
	size       int64
}

// reading is what a read found.
type reading struct {
	path    string
	items   []fs.FileInfo
	more    bool
	sel     string // the name of the item to select
	missing string // the path that is gone, when this is home instead
}

var errGone = errors.New("it's no longer there")

// letGo ends the wait for the running read.
func (p *pane) letGo() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stop != nil {
		p.stop()
	}
}

// pane is the side, nil for a server without a link.
func (t *Tab) pane(side string) *pane {
	switch side {
	case Mac:
		return t.mac
	case Server:
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.state.Link == LinkUp {
			return t.server
		}
	}
	return nil
}

// Go opens a folder in a pane, or reads the one on show again. A newer call for
// the same pane, or closing the tab, answers an older one with "cancelled":
// macOS can hold a read back for as long as its own question stays open.
func (t *Tab) Go(side string, w Where) (Folder, Problem) {
	p := t.pane(side)
	if p == nil {
		return Folder{}, failed(errLost, "")
	}
	ctx, cancel := context.WithCancel(t.ctx)
	defer cancel()
	p.mu.Lock()
	if p.stop != nil {
		p.stop()
	}
	p.stop = cancel
	base := p.folder(w.Folder)
	p.mu.Unlock()
	if base == nil && w == (Where{Folder: w.Folder}) {
		w = Where{} // the folder on show is another server's: start as a new tab does
	}

	type answer struct {
		found   reading
		problem Problem
	}
	done := make(chan answer, 1) // an abandoned read must be able to end
	last := ""
	if w == (Where{}) {
		last = t.tabs.last(t.key, side)
	}
	go func() {
		found, problem := p.read(w, base, last)
		done <- answer{found, problem}
	}()
	var a answer
	select {
	case a = <-done:
	case <-ctx.Done():
	}
	p.mu.Lock()
	if ctx.Err() != nil {
		p.mu.Unlock()
		return Folder{}, Problem{Code: "cancelled"}
	}
	if a.problem.Code != "" {
		p.mu.Unlock()
		return Folder{}, a.problem
	}
	shown := p.show(a.found, base)
	opened := p.opened
	p.opened = nil
	p.mu.Unlock()
	if opened != nil {
		opened()
	}
	t.remember(side, a.found.path)
	return shown, Problem{}
}

// read finds the folder w means; last is the one to start in, "" for home. It
// runs without the pane's lock and changes nothing.
func (p *pane) read(w Where, base *folder, last string) (reading, Problem) {
	if base == nil && (w.Folder != 0 || w.Up || w.Item != 0) {
		return reading{}, failed(errGone, "")
	}
	switch {
	case w.Typed != "":
		return p.typed(w.Typed, base)
	case w.Up:
		up := p.side.parent(base.path)
		if up == base.path {
			return p.list(up)
		}
		return p.listWith(up, base.path)
	case w.Item != 0:
		return p.item(base, w.Item)
	case w.Folder != 0:
		items, more, err := p.side.list(base.path)
		if gone(err) {
			found, problem := p.home()
			found.missing = base.path
			return found, problem
		}
		return found(base.path, items, more, err)
	}
	if last != "" {
		if found, problem := p.list(last); problem.Code == "" {
			return found, problem
		}
	}
	return p.home()
}

// typed opens a path the user wrote. The path of a file is its folder, with the file selected.
func (p *pane) typed(text string, base *folder) (reading, Problem) {
	full, err := p.full(text, base)
	if err != nil {
		return reading{}, failed(err, "")
	}
	info, err := p.side.stat(full)
	switch {
	case gone(err):
		if at, err := p.side.lstat(full); err == nil && at.Mode()&fs.ModeSymlink != 0 {
			return reading{}, named("broken_link", path.Base(full))
		}
		return reading{}, named("no_folder", text)
	case err != nil:
		return reading{}, failed(err, path.Base(full))
	case info.IsDir():
		return p.list(full)
	}
	return p.listWith(p.side.parent(full), full)
}

// full is the path that a path the user wrote means; a relative one starts at base.
func (p *pane) full(text string, base *folder) (string, error) {
	full, err := p.written(text, base)
	if server, ok := p.side.(remote); ok && err == nil { // the Mac tells by itself, see macPlace.real
		full = server.spelled(full)
	}
	return full, err
}

func (p *pane) written(text string, base *folder) (string, error) {
	switch {
	case text == "~" || strings.HasPrefix(text, "~/"):
		home, err := p.side.home()
		return p.side.join(home, text[1:]), err
	case strings.HasPrefix(text, "/"):
		return p.side.join("/", text), nil
	case base == nil:
		return "", errGone
	}
	return p.side.join(base.path, text), nil
}

// item opens a folder, or follows a link. A link to a folder opens under its own
// path, so Up goes back to it; one to a file is only selected.
func (p *pane) item(base *folder, id int) (reading, Problem) {
	item, ok := base.items[id]
	if !ok {
		return reading{}, failed(errGone, "")
	}
	full := p.side.join(base.path, item.name)
	if item.kind == "link" {
		info, err := p.side.stat(full)
		switch {
		case gone(err), errors.Is(err, syscall.ELOOP):
			return reading{}, named("broken_link", item.name)
		case err != nil:
			return reading{}, failed(err, item.name)
		case !info.IsDir():
			return p.listWith(base.path, full)
		}
	}
	return p.list(full)
}

func (p *pane) home() (reading, Problem) {
	home, err := p.side.home()
	if err != nil {
		return reading{}, failed(err, "")
	}
	return p.list(home)
}

func (p *pane) list(dir string) (reading, Problem) {
	items, more, err := p.side.list(dir)
	return found(dir, items, more, err)
}

// listWith lists dir with the item at full selected.
func (p *pane) listWith(dir, full string) (reading, Problem) {
	r, problem := p.list(dir)
	if problem.Code != "" {
		return r, problem
	}
	name := path.Base(full)
	for _, i := range r.items {
		if i.Name() == name {
			r.sel = name
			return r, problem
		}
	}
	// macOS opens a name in other capitals or another form of an accent too.
	if at, err := p.side.lstat(full); err == nil {
		for _, i := range r.items {
			if os.SameFile(at, i) {
				r.sel = i.Name()
				break
			}
		}
	}
	return r, problem
}

func found(dir string, items []fs.FileInfo, more bool, err error) (reading, Problem) {
	if err != nil {
		return reading{}, failed(err, path.Base(dir))
	}
	return reading{path: dir, items: items, more: more}, Problem{}
}

// LinkTargets reads where links of a folder point to, as shown: for the rows that
// are drawn, since each one is a question to the server.
func (t *Tab) LinkTargets(side string, folder int, items []int) map[int]string {
	targets := map[int]string{}
	p, f := t.kept(side, folder)
	if f == nil {
		return targets
	}
	for _, id := range items {
		if item, ok := f.items[id]; ok && item.kind == "link" {
			if target, err := p.side.readlink(p.side.join(f.path, item.name)); err == nil {
				targets[id], _ = shown(target)
			}
		}
	}
	return targets
}

// Paths are the full paths of items, one per line. A path that isn't what it
// looks like is refused: pasted into a terminal, a line break runs a command.
func (t *Tab) Paths(side string, folder int, items []int) (string, error) {
	p, f := t.kept(side, folder)
	if f == nil {
		return "", errGone
	}
	paths := make([]string, len(items))
	for i, id := range items {
		item, ok := f.items[id]
		if !ok {
			return "", errGone
		}
		full := p.side.join(f.path, item.name)
		if _, exact := shown(full); !exact {
			return "", errors.New("a name in it has characters that can't be shown")
		}
		paths[i] = full
	}
	return strings.Join(paths, "\n"), nil
}

// identity is the server's while there is a link, else "".
func (t *Tab) identity() string {
	if p := t.pane(Server); p != nil {
		return p.side.(remote).identity
	}
	return ""
}

// kept is a folder the page still has the ID of; nil when it is gone.
func (t *Tab) kept(side string, id int) (*pane, *folder) {
	p := t.pane(side)
	if p == nil {
		return nil, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p, p.folder(id)
}

// folder is the kept folder id, nil when there is none. p.mu is held.
func (p *pane) folder(id int) *folder {
	for _, f := range p.kept {
		if f.id == id {
			return f
		}
	}
	return nil
}

// show makes found the folder on show. The same path keeps its ID, and in it the
// same names keep theirs. p.mu is held.
func (p *pane) show(found reading, base *folder) Folder {
	var before *folder
	for _, f := range p.kept {
		if f.path == found.path {
			before = f
		}
	}
	f := &folder{path: found.path, ids: make(map[string]int, len(found.items)), items: make(map[int]entry, len(found.items))}
	if before != nil {
		f.id = before.id
	} else {
		f.id = p.newID()
	}
	out := Folder{ID: f.id, More: found.more, Items: make([]Item, 0, len(found.items))}
	out.Path = p.short(f.path)
	out.Name, _ = shown(path.Base(f.path))
	if up := p.side.parent(f.path); up != f.path {
		out.Up, _ = shown(path.Base(up))
	}
	for _, info := range found.items {
		name := info.Name()
		if _, twice := f.ids[name]; twice || !usable(name) {
			out.Unusable++
			continue
		}
		id := 0
		if before != nil {
			id = before.ids[name]
		}
		if id == 0 {
			id = p.newID()
		}
		item := Item{ID: id, Kind: kind(info.Mode()), Size: max(0, info.Size()), Mode: bits(info.Mode())}
		item.Name, item.Exact = shown(name)
		if at := info.ModTime(); !at.IsZero() {
			item.Time = at.Unix()
		}
		f.ids[name], f.items[id] = id, entry{name, item.Kind, item.Size}
		out.Items = append(out.Items, item)
	}
	out.Select = f.ids[found.sel]
	if found.missing != "" {
		out.Missing = p.short(found.missing)
	}
	p.kept = []*folder{f}
	if base != nil && base.id != f.id {
		p.kept = append(p.kept, base)
	}
	return out
}

func (p *pane) newID() int {
	p.lastID++
	return p.lastID
}

// short is a path as shown, with ~ for the home folder of the Mac.
func (p *pane) short(full string) string {
	s, _ := shown(full)
	if p.tilde == "" {
		return s
	}
	if full == p.tilde {
		return "~"
	}
	if rest, ok := strings.CutPrefix(full, p.tilde+"/"); ok {
		s, _ = shown("~/" + rest)
	}
	return s
}

func kind(m fs.FileMode) string {
	switch {
	case m.IsRegular():
		return "file"
	case m.IsDir():
		return "folder"
	case m&fs.ModeSymlink != 0:
		return "link"
	}
	return "other"
}

// bits are the permission bits as chmod counts them.
func bits(m fs.FileMode) int {
	b := int(m.Perm())
	if m&fs.ModeSetuid != 0 {
		b |= 0o4000
	}
	if m&fs.ModeSetgid != 0 {
		b |= 0o2000
	}
	if m&fs.ModeSticky != 0 {
		b |= 0o1000
	}
	return b
}

func named(code, name string) Problem {
	name, _ = shown(name)
	return Problem{Code: code, Name: name}
}

func failed(err error, name string) Problem {
	if errors.Is(err, syscall.EPERM) { // no permission bits do this: it is macOS's privacy setting
		return named("private", name)
	}
	p := named("failed", name)
	p.Reason = reason(err)
	return p
}

func gone(err error) bool {
	return errors.Is(err, errGone) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// Reason is err as the end of a sentence, without a path.
func Reason(err error) string { return reason(err) }

// reason is err as the end of a sentence, in the words of UI-SPEC section 11 and
// without a path.
func reason(err error) string {
	var no syscall.Errno
	switch {
	case gone(err):
		return errGone.Error()
	case errors.Is(err, fs.ErrPermission):
		return "you don't have permission"
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return errFull.Error()
	case errors.Is(err, syscall.EILSEQ):
		return "this Mac can't use the name. Rename it on the server first"
	case errors.As(err, &no):
		return no.Error()
	}
	return err.Error()
}
