// Package sftptab holds the SFTP tabs of the Mac app: which folder each pane
// shows and what is in it. The page gets IDs and shown names; the real names
// stay here, as the bytes they are. Only the app's own package may import this:
// no file is reachable through the background service, a share link or another Mac.
package sftptab

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"sync"
	"syscall"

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
	Code   string `json:"code"`   // "", failed, no_folder, private (macOS refuses), broken_link, cancelled
	Reason string `json:"reason"` // why, as the end of a sentence
	Name   string `json:"name"`   // the folder or path the message names
}

// side is what both panes need of a file system. Paths use "/" on both.
type side interface {
	home() (string, error)
	join(dir, name string) string
	// list reads at most maxItems items, links as links; more says there are others.
	list(dir string) (items []fs.FileInfo, more bool, err error)
}

// Tabs are the open SFTP tabs. The zero value works.
type Tabs struct {
	mu   sync.Mutex
	next int
	open map[string]*Tab
}

// Tab is one SFTP tab.
type Tab struct {
	ID     string
	Target sshconn.Target
	ctx    context.Context
	close  context.CancelFunc
	mac    *pane
}

// Open makes a tab for target. key names the connection, home is this Mac's
// home folder.
func (t *Tabs) Open(target sshconn.Target, key string, home string) *Tab {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.next++
	tab := &Tab{ID: "sftp-" + strconv.Itoa(t.next), Target: target, mac: &pane{side: local{home}, tilde: home}}
	tab.ctx, tab.close = context.WithCancel(context.Background())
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

// Close ends a tab; one that isn't open is fine.
func (t *Tabs) Close(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tab := t.open[id]; tab != nil {
		tab.close()
		delete(t.open, id)
	}
}

// CloseAll ends every tab.
func (t *Tabs) CloseAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, tab := range t.open {
		tab.close()
		delete(t.open, id)
	}
}

// pane is one side of a tab.
type pane struct {
	side  side
	tilde string // the folder shown as ~; "" for none

	mu     sync.Mutex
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

type entry struct{ name, kind string }

// reading is what a read found.
type reading struct {
	path  string
	items []fs.FileInfo
	more  bool
}

var errGone = errors.New("it's no longer there")

func (t *Tab) pane(side string) *pane {
	if side == Mac {
		return t.mac
	}
	return nil
}

// Go opens a folder in a pane, or reads the one on show again. A newer call for
// the same pane, or closing the tab, answers an older one with "cancelled":
// macOS can hold a read back for as long as its own question stays open.
func (t *Tab) Go(side string, w Where) (Folder, Problem) {
	p := t.pane(side)
	if p == nil {
		return Folder{}, Problem{Code: "failed", Reason: "the connection was lost"}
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

	type answer struct {
		found   reading
		problem Problem
	}
	done := make(chan answer, 1) // an abandoned read must be able to end
	go func() {
		found, problem := p.read(w, base)
		done <- answer{found, problem}
	}()
	var a answer
	select {
	case a = <-done:
	case <-ctx.Done():
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil {
		return Folder{}, Problem{Code: "cancelled"}
	}
	if a.problem.Code != "" {
		return Folder{}, a.problem
	}
	return p.show(a.found, base), Problem{}
}

// read finds the folder w means. It runs without the pane's lock and changes nothing.
func (p *pane) read(w Where, base *folder) (reading, Problem) {
	if base == nil && w.Folder != 0 {
		return reading{}, failed(errGone, "")
	}
	switch {
	case w.Item != 0:
		if base == nil {
			return reading{}, failed(errGone, "")
		}
		item, ok := base.items[w.Item]
		if !ok {
			return reading{}, failed(errGone, "")
		}
		return p.list(p.side.join(base.path, item.name))
	case w.Folder != 0:
		return p.list(base.path)
	}
	home, err := p.side.home()
	if err != nil {
		return reading{}, failed(err, "")
	}
	return p.list(home)
}

func (p *pane) list(dir string) (reading, Problem) {
	items, more, err := p.side.list(dir)
	if err != nil {
		return reading{}, failed(err, path.Base(dir))
	}
	return reading{path: dir, items: items, more: more}, Problem{}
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
	for _, info := range found.items {
		name := info.Name()
		if !usable(name) {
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
		item := Item{ID: id, Kind: kind(info.Mode()), Size: info.Size(), Mode: bits(info.Mode())}
		item.Name, item.Exact = shown(name)
		if at := info.ModTime(); !at.IsZero() {
			item.Time = at.Unix()
		}
		f.ids[name], f.items[id] = id, entry{name, item.Kind}
		out.Items = append(out.Items, item)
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

func failed(err error, name string) Problem {
	name, _ = shown(name)
	return Problem{Code: "failed", Reason: reason(err), Name: name}
}

// reason is err as the end of a sentence, in the words of UI-SPEC section 11 and
// without a path.
func reason(err error) string {
	var no syscall.Errno
	switch {
	case errors.Is(err, errGone), errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return errGone.Error()
	case errors.Is(err, fs.ErrPermission):
		return "you don't have permission"
	case errors.As(err, &no):
		return no.Error()
	}
	return err.Error()
}
