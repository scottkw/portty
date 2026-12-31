package sftptab

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"

	"github.com/scottkw/portty/internal/sshconn"
)

// The states of an edit.
const (
	EditOpening   = "opening" // in a Mac app, which hasn't got it yet
	EditOpen      = "open"    // as on the server
	EditEdited    = "edited"  // on this Mac, and not on the server
	EditUploading = "uploading"
	EditWaiting   = "waiting" // for the answer to its question
	EditFailed    = "failed"
	EditKept      = "kept" // its editor is closed, and the server hasn't got it
)

// Edit is a file of a server that is being edited, for the page.
type Edit struct {
	ID     string `json:"id"`
	Key    string `json:"key"`    // as Opened.Key
	Conn   string `json:"conn"`   // the connection: id:{ID} or alias:{alias}
	Tab    string `json:"tab"`    // the SFTP tab its editor belongs to, or that watches its copy; "" for neither
	Name   string `json:"name"`   // as shown, as Path and Server
	Path   string `json:"path"`   // as it was opened, by a link too
	Server string `json:"server"` // user@host, the host, or the alias
	App    string `json:"app"`    // "" for the built-in editor
	State  string `json:"state"`  // one of the states above
	Reason string `json:"reason"` // failed: why, as the end of a sentence
	Unsafe string `json:"unsafe"` // why the newest text couldn't be kept on this Mac, "" when it was
	// Unreadable: kept, but Portty can't read it, and why, as the end of a sentence. Only its ID is known,
	// or what else its record says.
	Unreadable string `json:"unreadable"`
	Gone       bool   `json:"gone"`     // its connection was deleted
	Missing    bool   `json:"missing"`  // failed: its copy is no longer where it was, and the server has all that Portty knows of
	ReadOnly   bool   `json:"readOnly"` // the server doesn't let the user write to it: it is shown, and is none of Edits
	Cut        bool   `json:"cut"`      // the server's file may be cut short
	Size       int64  `json:"size"`     // in bytes, as for the server
	Got        int64  `json:"got"`      // bytes on their way
	Edited     int64  `json:"edited"`   // Unix milliseconds, 0 for never
	Saved      int64  `json:"saved"`    // when the server got it last, the same
	// Question is what an upload can't decide; nil but while it waits.
	Question *EditQuestion `json:"question"`
}

var (
	errOtherServer = errors.New("this connection leads to another server now")
	errNotAsBefore = errors.New("it changed on the server")
	errNoPlace     = errors.New("this Mac has no place to keep your edit safe")
	errGrown       = errors.New("the file is now larger than 20 MB")
	errNewer       = errors.New("it was made by a newer version of Portty")
	errDamaged     = errors.New("what Portty noted about it is damaged")
	errUpdating    = errors.New("Portty is about to restart for an update")
)

// What this Mac's disk can refuse, for tests.
var (
	replaceFile = sshconn.ReplaceFile
	syncCopy    = (*os.File).Sync
)

const recordVersion = 1

// record is edit.json: all that an upload needs to know after a crash. Paths are bytes: a name
// on a server needn't be text.
type record struct {
	Version    int      `json:"version"`
	Conn       string   `json:"conn"`
	Server     string   `json:"server"` // remote.identity: no other server gets a request for this edit
	ServerName string   `json:"serverName"`
	Path       []byte   `json:"path"` // as it was opened
	Real       []byte   `json:"real"` // the file that led to
	App        string   `json:"app"`
	Copy       []byte   `json:"copy,omitempty"` // in a Mac app: the name of its working copy
	Opened     int64    `json:"opened"`         // Unix milliseconds
	Edited     int64    `json:"edited"`
	Mode       int      `json:"mode"` // when it was opened
	CRLF       bool     `json:"crlf"`
	BOM        bool     `json:"bom"`
	Baseline   string   `json:"baseline"`        // the hash of what the server had last, as far as this app knows
	Quiet      string   `json:"quiet"`           // the hash of a content that nobody would miss
	Sending    *sending `json:"sending"`         // from before an upload until the server confirmed it
	Parts      [][]byte `json:"parts,omitempty"` // unfinished copies that may be on the server: their full paths, each noted before it is made
}

type sending struct {
	Hash string `json:"hash"`
	Into bool   `json:"into"` // it, or an earlier one since the last that arrived, goes into the file itself
}

// cut reports whether the server's file may be cut short: until an upload is confirmed, nobody can say.
func (r record) cut() bool { return r.Sending != nil && r.Sending.Into }

// edits are the files that are being edited, and those that were and aren't on their server.
type edits struct {
	mu    sync.Mutex // the last lock of all, and never held while a server or the disk is asked
	all   []*edit
	old   []*edit // copies that a Mac app can still have and nobody watches: as on their servers, when they were read last
	asked int     // the last question's ID: of two questions the one with the lower ID came first

	watched bool // lookOn runs

	reading sync.Mutex // the first lock of all, for load
	read    bool       // what earlier runs left is in all
}

type edit struct {
	dir  string
	form textForm
	bad  error // it was read from the disk and can't be understood: it is never changed, uploaded or removed

	disk sync.Mutex // whoever writes to dir holds it; it comes before edits.mu
	rec  record     // as edit.json
	over bool       // dir is removed

	// Guarded by edits.mu.
	page    Edit
	tab     *Tab   // whose link its uploads take; the editor's, and without one that of the upload, nil for none
	content []byte // the newest, as the file text
	hash    string // of content
	saved   []byte // what goes up: content as it was at the last Save, or when e was made
	busy    bool   // an upload runs
	again   bool   // Save was asked for since it began, or there is a new link
	wanted  bool   // a Save, an answer or an Upload that wasn't carried out, for no other reason than that there was no link, or an update
	keep    bool   // what CloseEdit said, for the end of the upload
	about   about  // what the open question is about
	agreed  about  // what the next upload may replace, although the edit didn't begin with it
	getting int    // the question to which the server's version is on its way
	into    string // the file that the user agreed to write into; another one needs its own answer
	writing bool   // and that is being written into: whatever ends the link now leaves it cut short

	got atomic.Int64 // bytes of it on their way, from or to the server; tick puts them into page

	// In a Mac app:
	app   MacApp // that has it; empty for an edit of an earlier run
	copy  string // the name of its working copy; it never changes once there is one
	stop  func() // ends its opening
	news  bool   // it failed or has a question, and Notice hasn't heard of that
	ahead bool   // the copy has something that isn't in content yet, as an end or a question found
	odd   bool   // it failed because of the copy, which is no file now, or none that can be read

	// Guarded by disk:
	known, seen stamp // the copy as it was read last, and as it was at the last look
	same        int   // how many looks before the last one saw the same
}

// turn puts e into a state, which ends its question. edits.mu is held.
func (e *edit) turn(state, reason string) {
	e.page.State, e.page.Reason, e.page.Question, e.page.Missing = state, reason, nil, false
	e.news = state == EditFailed || state == EditWaiting
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// tell tells the page. t.edits.mu is held, so that it gets the changes in their order.
func (t *Tabs) tell() {
	if t.EmitEdits != nil {
		t.EmitEdits(t.list())
	}
	for _, e := range t.edits.all {
		if e.news && e.page.App != "" && e.tab != nil && t.Notice != nil { // without a tab the user has just closed it
			t.Notice(e.page)
		}
		e.news = false
	}
}

func (t *Tabs) list() []Edit {
	all := make([]Edit, len(t.edits.all))
	for i, e := range t.edits.all {
		all[i] = e.page
	}
	return all
}

// load takes over the edits that an earlier run left on this Mac, at the first use of any and not
// before. They belong to no tab, so nothing uploads them by itself. No lock is held.
func (t *Tabs) load() {
	t.edits.reading.Lock()
	defer t.edits.reading.Unlock()
	if t.edits.read || t.EditsDir == "" {
		return
	}
	items, err := os.ReadDir(t.EditsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("sftp: the edits kept on this Mac can't be read: %s", reason(err))
		return // the next use tries again
	}
	var found []*edit
	for _, item := range items {
		if id, err := hex.DecodeString(item.Name()); err == nil && len(id) == 16 {
			found = append(found, readEdit(filepath.Join(t.EditsDir, item.Name())))
		}
	}
	slices.SortStableFunc(found, func(a, b *edit) int { return cmp.Compare(a.rec.Opened, b.rec.Opened) })
	t.edits.mu.Lock()
	found = slices.DeleteFunc(found, func(e *edit) bool { // opened since, after a try that failed
		return slices.ContainsFunc(t.edits.all, func(other *edit) bool { return other.dir == e.dir })
	})
	var clean []*edit // nothing was typed, or all of it was uploaded
	for _, e := range found {
		if e.onServer() {
			clean = append(clean, e)
		}
	}
	t.edits.all = slices.Concat(found, t.edits.all)
	t.edits.mu.Unlock()
	t.edits.read = true
	for _, e := range clean {
		if e.page.App != "" && e.missing() { // settle would take that for a save that is under way
			t.unlist(e)
			continue
		}
		_ = t.settle(e, false)
	}
}

// readEdit is what dir has of an edit. What an interrupted write left beside its files is no part of
// it: the last whole text counts. It goes with the folder.
func readEdit(dir string) *edit {
	e := &edit{dir: dir, keep: true}
	e.bad = func() error {
		b, err := readRegular(dir, "edit.json")
		if err != nil {
			return err
		}
		if json.Unmarshal(b, &e.rec) != nil {
			e.rec = record{}
			return errDamaged
		}
		if err := e.rec.usable(); err != nil {
			return err
		}
		e.form = textForm{crlf: e.rec.CRLF, bom: e.rec.BOM}
		if e.copy = string(e.rec.Copy); e.rec.App != "" {
			e.content, e.known, err = e.readCopy()
		} else {
			e.content, err = readRegular(dir, "text")
		}
		// Without a copy the app ended while it was opened. But another file there can be the copy, under a new name.
		if e.hash = hashOf(e.content); errors.Is(err, fs.ErrNotExist) && e.rec.Edited == 0 && len(e.others(copyFolder))+len(e.others(".")) == 0 {
			e.hash, err = e.rec.Quiet, nil
		}
		return err
	}()
	e.saved = e.content
	r := e.rec
	e.page = Edit{ID: filepath.Base(dir), Conn: r.Conn, App: r.App, State: EditKept, Cut: r.cut(), Size: int64(len(e.content)), Edited: r.Edited}
	if len(r.Path) > 0 {
		e.page.Name, _ = shown(path.Base(string(r.Path)))
	}
	e.page.Path, _ = shown(string(r.Path))
	e.page.Server, _ = shown(r.ServerName)
	e.page.Key = fileKey(r.Server, string(r.Real))
	if e.bad != nil {
		e.page.Unreadable = reason(e.bad)
	} else if r.App != "" && !e.onServer() { // the app can have saved it when no Portty looked
		e.page.Edited = max(r.Edited, e.known.saved())
	}
	return e
}

// readRegular reads a file of an edit's folder, and nothing else that has its name.
func readRegular(dir, name string) ([]byte, error) {
	for _, full := range []string{dir, filepath.Join(dir, name)} {
		info, err := os.Lstat(full)
		if err != nil {
			return nil, err
		}
		if full == dir && !info.IsDir() || full != dir && !info.Mode().IsRegular() {
			return nil, errDamaged
		}
	}
	return os.ReadFile(filepath.Join(dir, name))
}

// usable says why an upload can't go by r.
func (r record) usable() error {
	isHash := func(s string) bool {
		b, err := hex.DecodeString(s)
		return err == nil && len(b) == sha256.Size
	}
	switch {
	case r.Version > recordVersion:
		return errNewer
	case r.Version != recordVersion, r.Conn == "", r.Server == "", !path.IsAbs(string(r.Path)), !path.IsAbs(string(r.Real)),
		!isHash(r.Baseline), !isHash(r.Quiet), r.Sending != nil && !isHash(r.Sending.Hash), r.App != "" && check(string(r.Copy)) != nil:
		return errDamaged
	}
	return nil
}

// onServer reports whether the server has the newest text for certain. Whoever asks holds e.disk and
// edits.mu, or is the only one that has e.
func (e *edit) onServer() bool {
	return e.bad == nil && !e.ahead && e.hash == e.rec.Quiet && e.rec.Sending == nil // else the server may have what was sent
}

// Edits are all edits, in the order they were opened. What couldn't be read is tried again.
func (t *Tabs) Edits() []Edit {
	t.load()
	t.readAgain()
	t.markGone()
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	return t.list()
}

func (t *Tabs) edit(id string) *edit {
	t.load()
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	if i := slices.IndexFunc(t.edits.all, func(e *edit) bool { return e.page.ID == id }); i >= 0 {
		return t.edits.all[i]
	}
	return nil
}

// text is the reverse of bytes.
func (f textForm) text(data []byte) string {
	text := strings.TrimPrefix(string(data), map[bool]string{true: bom}[f.bom])
	if f.crlf {
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	return text
}

// textFile is a text of the server that was read for the editor.
type textFile struct {
	server     remote
	full, real string // as it was opened, and the file that led to
	mode       int
	data       []byte
	form       textForm
	readOnly   bool
}

// opened answers with the edit of the file key that is open in an editor, if there is one: with the
// text as this Mac has it, so the server isn't asked for it. What a Mac app has isn't opened here. t.edits.mu is
// held.
func (t *Tabs) opened(key string) (Opened, bool) {
	for _, e := range t.edits.all {
		if e.page.Key == key && e.page.App != "" {
			return t.inUse(key, false)
		}
		if e.page.Tab != "" && e.page.Key == key {
			return e.opened(), true
		}
	}
	return Opened{}, false
}

func (e *edit) opened() Opened {
	page := e.page
	return Opened{Kind: "text", Name: page.Name, MIME: "text/plain", Key: page.Key, Size: page.Size, Edit: &page, Text: e.form.text(e.content)}
}

// begin opens an editor for f in this tab, unless an edit of f waits for the user.
func (t *Tab) begin(f textFile, key string) (Opened, error) {
	t.tabs.load()
	name, _ := shown(path.Base(f.full))
	t.tabs.edits.mu.Lock()
	asks, kept := t.tabs.asksFor(key, name, false)
	t.tabs.edits.mu.Unlock()
	if kept {
		return asks, nil
	}
	e, err := t.make(f, key)
	if err != nil {
		return Opened{}, err
	}
	if f.readOnly {
		return e.opened(), nil
	}
	o, mine := t.register(e)
	if !mine {
		_ = os.RemoveAll(e.dir)
	}
	return o, nil
}

// blank is a new edit of the server's file full, on no disk and in no list yet.
func (t *Tab) blank(full, key string) *edit {
	id := make([]byte, 16)
	_, _ = rand.Read(id) // it can't fail
	e := &edit{tab: t}
	e.page = Edit{ID: hex.EncodeToString(id), Key: key, Conn: t.key, Tab: t.ID, Server: t.State().Server, State: EditOpen}
	e.page.Name, _ = shown(path.Base(full))
	e.page.Path, _ = shown(full)
	e.dir = filepath.Join(t.tabs.EditsDir, e.page.ID)
	return e
}

// make is a new edit of f, on the disk and in no list yet. One that is only read is on no disk.
func (t *Tab) make(f textFile, key string) (*edit, error) {
	tabs := t.tabs
	e := t.blank(f.full, key)
	e.form, e.content, e.saved, e.hash = f.form, f.data, f.data, hashOf(f.data)
	e.page.ReadOnly, e.page.Size = f.readOnly, int64(len(f.data))
	if f.readOnly { // nothing will change, so nothing is kept
		return e, nil
	}
	if tabs.EditsDir == "" {
		return nil, errNoPlace
	}
	tabs.load() // or it would take this one for one of an earlier run
	if err := e.lay(f, func() error { return e.write("text", f.data) }); err != nil {
		return nil, err
	}
	return e, nil
}

// lay puts e, a new edit of f, on the disk: its record, and then its content. After an error nothing of it is there.
func (e *edit) lay(f textFile, content func() error) error {
	if err := os.MkdirAll(filepath.Dir(e.dir), 0o700); err != nil {
		return err
	}
	if err := os.Mkdir(e.dir, 0o700); err != nil {
		return err
	}
	err := e.note(func(r *record) {
		*r = record{
			Version: recordVersion, Conn: e.page.Conn, Server: f.server.identity, ServerName: e.page.Server, Path: []byte(f.full), Real: []byte(f.real),
			App: e.page.App, Copy: []byte(e.copy), Opened: time.Now().UnixMilli(),
			Mode: f.mode, CRLF: f.form.crlf, BOM: f.form.bom, Baseline: hashOf(f.data), Quiet: hashOf(f.data),
		}
	})
	if err == nil {
		err = content()
	}
	if err != nil {
		_ = os.RemoveAll(e.dir) // nobody has changed anything yet
	}
	return err
}

// register makes e one of the open edits, unless its file was opened from another tab meanwhile, or
// this tab is on its way out.
func (t *Tab) register(e *edit) (o Opened, mine bool) {
	tabs := t.tabs
	t.mu.Lock()
	defer t.mu.Unlock()
	tabs.edits.mu.Lock()
	defer tabs.edits.mu.Unlock()
	if t.queue.closing {
		return Opened{Problem: Problem{Code: "cancelled"}}, false
	}
	if o, ok := tabs.opened(e.page.Key); ok {
		return o, false
	}
	if o, ok := tabs.asksFor(e.page.Key, e.page.Name, false); ok { // closed just now
		return o, false
	}
	tabs.edits.all = append(tabs.edits.all, e)
	tabs.tell()
	o, _ = tabs.opened(e.page.Key)
	return o, true
}

func (e *edit) file(name string) string { return filepath.Join(e.dir, name) }

// write replaces one of e's files. e.disk is held.
func (e *edit) write(name string, b []byte) error {
	if err := os.MkdirAll(e.dir, 0o700); err != nil { // somebody can have removed it under an open editor
		return err
	}
	return replaceFile(e.file(name), b)
}

// note changes the record, on the disk first. e.disk is held.
func (e *edit) note(change func(*record)) error {
	next := e.rec
	change(&next)
	b, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = e.write("edit.json", b)
	}
	if err == nil {
		e.rec = next
	}
	return err
}

// put keeps text, the newest of e, on this Mac. An error leaves the last good copy, and the page
// is told. e.disk is held.
func (t *Tabs) put(e *edit, text string) error {
	if e.over {
		return errGone
	}
	if e.bad != nil {
		return e.bad
	}
	if e.page.App != "" { // only its app writes to it
		return errInApp
	}
	content := e.form.bytes(text)
	hash := hashOf(content)
	var err error
	t.edits.mu.Lock()
	same := hash == e.hash
	t.edits.mu.Unlock()
	if !same {
		if err = e.note(func(r *record) { r.Edited = time.Now().UnixMilli() }); err == nil {
			err = e.write("text", content)
		}
	}
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	was := e.page
	if e.page.Unsafe = ""; err != nil {
		e.page.Unsafe = reason(err)
	} else if !same {
		e.content, e.hash = content, hash
		e.page.Size, e.page.Edited = int64(len(content)), e.rec.Edited
	}
	if e.page.State == EditOpen || e.page.State == EditEdited {
		e.page.State = stateOf(e.onServer())
	}
	if e.page != was {
		t.tell()
	}
	return err
}

func stateOf(onServer bool) string {
	if onServer {
		return EditOpen
	}
	return EditEdited
}

// DraftEdit keeps the newest text on this Mac. The server isn't asked.
func (t *Tabs) DraftEdit(id, text string) Problem {
	e := t.edit(id)
	if e == nil {
		return failed(errGone, "")
	}
	e.disk.Lock()
	defer e.disk.Unlock()
	if err := t.put(e, text); err != nil {
		return failed(err, "")
	}
	return Problem{}
}

// SaveEdit keeps text on this Mac and then puts it on the server; what becomes of that is in the
// edit's state. During an upload it is the next one's. A problem means that nothing is sent, and
// most often that the text wasn't kept either.
func (t *Tabs) SaveEdit(id, text string) Problem {
	e := t.edit(id)
	if e == nil {
		return failed(errGone, "")
	}
	e.disk.Lock()
	defer e.disk.Unlock()
	if err := t.put(e, text); err != nil {
		return failed(err, "")
	}
	t.edits.mu.Lock()
	e.saved = e.content
	tab, closed, done := e.tab, e.page.Tab == "", !e.busy && e.onServer()
	if done {
		if e.wanted = false; e.page.State != EditOpen {
			e.turn(EditOpen, "")
			t.tell()
		}
	}
	t.edits.mu.Unlock()
	switch {
	case done:
	case closed: // just now: the text is kept, but nothing will send it
		return failed(errGone, "")
	default:
		tab.upload(e)
	}
	return Problem{}
}

// upload starts to put what was saved of e on the server, or lets the upload that runs do it next.
func (t *Tab) upload(e *edit) {
	tabs := t.tabs
	t.mu.Lock()
	defer t.mu.Unlock()
	tabs.edits.mu.Lock()
	defer tabs.edits.mu.Unlock()
	e.wanted = true
	switch {
	case e.busy:
		e.again = true
	case !t.queue.closing && e.tab == t: // else it was closed just now
		e.busy = true
		e.turn(EditUploading, "")
		t.watchUpload(e)
		tabs.tell()
		t.queue.working.Go(func() { t.uploads(e) })
	}
}

// watchUpload lets tick follow the upload of a working copy; its row has a bar. Both locks are held.
func (t *Tab) watchUpload(e *edit) {
	if e.page.App != "" {
		e.got.Store(0)
		e.page.Got = 0
		t.watch()
	}
}

// uploadWanted uploads what was saved while there was no link, one after the other, now that there is one; and
// what Upload was pressed for, of this tab's connection. Every other failure waits for the user. t.mu is held.
func (t *Tab) uploadWanted() {
	edits := &t.tabs.edits
	edits.mu.Lock()
	defer edits.mu.Unlock()
	if t.queue.closing {
		return
	}
	var next []*edit
	for _, e := range edits.all {
		switch {
		case !e.wanted || e.page.Question != nil || e.tab != t && (e.page.Tab != "" || e.page.Conn != t.key):
		case e.busy: // it may only now find out that the old link is gone
			e.again = e.again || e.tab == t
		default:
			e.tab, e.busy = t, true
			e.turn(EditUploading, "")
			t.watchUpload(e)
			next = append(next, e)
		}
	}
	if len(next) == 0 {
		return
	}
	t.tabs.tell()
	t.queue.working.Go(func() {
		for _, e := range next {
			t.uploads(e)
		}
	})
}

// uploads uploads e until nothing newer was saved, or an update has begun: then EndInstall goes on with it.
func (t *Tab) uploads(e *edit) {
	tabs := t.tabs
	for more := true; more; {
		tabs.mu.Lock()
		installing := tabs.installing
		tabs.mu.Unlock()
		tabs.edits.mu.Lock()
		e.again = false
		e.got.Store(0)
		content, agreed := e.saved, e.agreed
		e.agreed = about{}
		tabs.edits.mu.Unlock()

		hash, err := hashOf(content), errUpdating
		if !installing {
			err = t.send(e, content, hash, agreed)
		}
		if errors.Is(err, errChanged) { // between its two looks; a third one tells what is there now
			err = t.send(e, content, hash, agreed)
		}
		switch {
		case errors.Is(err, errChanged):
			err = errNotAsBefore
		case errors.Is(err, context.Canceled): // the tab closes
			err = errLost
		}
		e.disk.Lock()
		cut := e.rec.cut()
		e.disk.Unlock()

		t.mu.Lock()
		tabs.edits.mu.Lock()
		if e.page.Cut = cut; err == nil {
			e.page.Saved = time.Now().UnixMilli()
		}
		if more = e.again && (err != nil || hashOf(e.saved) != hash); !more {
			e.busy = false
			var ask asks
			asked := errors.As(err, &ask)
			e.wanted = asked || errors.Is(err, errLost) || errors.Is(err, errUpdating)
			switch {
			case asked && t.state.Link == LinkUp:
				tabs.ask(e, ask)
			case asked:
				e.turn(EditFailed, reason(errLost))
			case err != nil:
				e.turn(EditFailed, reason(err))
			default:
				e.turn(stateOf(e.hash == hash), "")
			}
		}
		tabs.tell()
		// Without an editor a failure or a question stays as it is, for the row in the SFTP tab, as long as there is one.
		over := !more && e.page.Tab == "" && (err == nil || e.tab == nil)
		tabs.edits.mu.Unlock()
		t.mu.Unlock()
		if over {
			_ = tabs.settle(e, false)
		}
	}
}

// there is the file on the server that an edit belongs to, as it is now.
type there struct {
	at   serverPlace // the folder and the name of the file itself, without links
	name string
	real string // the two together
	was  seen   // from before its content was read
	// From read:
	now  seen
	hash string
	data []byte // not of one that is too large to be opened here
}

// find is the file that the path of an edit leads to on this tab's server, if that is the edit's. With
// errGone and a real there is no such file any more, and f is where it can be made again.
func (t *Tab) find(rec record) (f there, err error) {
	p := t.pane(Server)
	if p == nil {
		return f, errLost
	}
	server := p.side.(remote)
	if server.identity != rec.Server {
		return f, errOtherServer
	}
	at, as := serverPlace{remote: server, dir: path.Dir(string(rec.Path))}, path.Base(string(rec.Path))
	was, err := at.lstat(as)
	switch {
	case gone(err) || err == nil && was.kind == "link" && !was.leads:
		if f.real, err = at.nowhere(as, was); err != nil {
			return there{}, err
		}
	case err != nil:
		return f, err
	case !was.replaceable():
		return f, errNotAsBefore
	default:
		if f.real, err = at.realOf(as, was); err != nil {
			return there{}, err
		}
	}
	f.at, f.name = serverPlace{remote: server, dir: path.Dir(f.real)}, path.Base(f.real)
	f.was, err = f.at.lstat(f.name)
	if err == nil && f.was.kind != "file" {
		err = errNotAsBefore
	}
	return f, err
}

// nowhere is the full path of the file that name was or led to, although it isn't there: its folder is.
// was is the zero value when nothing has the name, else a link.
func (p serverPlace) nowhere(name string, was seen) (string, error) {
	dir, real := p.dir, ""
	var err error
	if was.kind == "link" {
		if real, err = p.client.RealPath(p.at(name)); err == nil {
			dir = path.Dir(real)
		} else if err = said(err); gone(err) { // most servers then miss a folder on the way
			if dir = path.Dir(was.link); !path.IsAbs(dir) {
				dir = path.Join(p.dir, dir)
			}
		} else {
			return "", err
		}
	}
	info, ferr := p.stat(dir)
	switch {
	case gone(ferr) || ferr == nil && !info.IsDir():
		folder, _ := shown(path.Base(dir))
		return "", fmt.Errorf("the folder “%s” is no longer there", folder)
	case ferr != nil:
		return "", ferr
	case err != nil: // a link that leads to itself, for one
		return "", err
	case was.kind == "link":
		return real, nil
	}
	real, err = p.client.RealPath(dir)
	return path.Join(real, name), said(err)
}

// read reads the content, of a file of any size: an answer to overwrite it has to be about that one content.
func (f *there) read(ctx context.Context) (err error) {
	f.data, f.now, err = readAll(ctx, f.at, f.name, maxOpen)
	if f.hash = hashOf(f.data); f.now.size > maxOpen && errors.Is(err, errMoved) {
		f.hash, f.now, err = hashIn(ctx, f.at, f.name, math.MaxInt64)
	}
	if errors.Is(err, errMoved) { // something is writing to it
		return errNotAsBefore
	}
	return err
}

// leftSo reports whether f is as Portty's own write into it left it when it broke off: the beginning of what
// was sent, or nothing yet. rec.cut() is true, and e.sent as rec.Sending says.
func (e *edit) leftSo(f there, rec record) bool {
	sent, err := os.ReadFile(e.file("sent"))
	return f.now.size == 0 || err == nil && hashOf(sent) == rec.Sending.Hash &&
		int64(len(f.data)) == f.now.size && bytes.HasPrefix(sent, f.data)
}

// clearParts removes the unfinished copies that a save of e left on this server, which nobody could remove since: those
// in its record and no others. What can't be removed stays there for the next time, and holds nothing up.
func (t *Tab) clearParts(e *edit) {
	e.disk.Lock()
	rec := e.rec
	e.disk.Unlock()
	p := t.pane(Server)
	if len(rec.Parts) == 0 || p == nil {
		return
	}
	server := p.side.(remote)
	if server.identity != rec.Server {
		return
	}
	var left [][]byte
	for _, part := range rec.Parts {
		if dir, name, ok := partAt(part); ok {
			if err := (serverPlace{remote: server, dir: dir}).remove(name); err != nil && !gone(err) {
				left = append(left, part)
			}
		}
	}
	if len(left) < len(rec.Parts) {
		e.disk.Lock()
		defer e.disk.Unlock()
		_ = e.note(func(r *record) { r.Parts = left }) // else they are looked for once more
	}
}

// leaveParts lets a tab with a link to its server remove what clearParts would have, of an edit that is gone from this
// Mac. e.disk is held.
func (t *Tabs) leaveParts(rec record) {
	var left []leftover
	for _, part := range rec.Parts {
		if dir, name, ok := partAt(part); ok {
			left = append(left, leftover{server: rec.Server, dir: dir, part: name})
		}
	}
	if left == nil {
		return
	}
	t.mu.Lock()
	open := slices.Collect(maps.Values(t.open))
	t.mu.Unlock()
	for _, tab := range open {
		tab.mu.Lock()
		has := tab.state.Link == LinkUp && !tab.queue.closing && tab.server.side.(remote).identity == rec.Server
		if has {
			tab.queue.left = append(tab.queue.left, left...)
			tab.sweep()
		}
		tab.mu.Unlock()
		if has {
			return
		}
	}
}

// without is parts less the one with this path.
func (r record) without(part string) [][]byte {
	return slices.DeleteFunc(slices.Clone(r.Parts), func(p []byte) bool { return string(p) == part })
}

// send puts content on the server, in place of what the edit began with or what the user agreed to, and
// nothing else: for anything else the error is asks. Any other error means that Portty can't say the server
// has it; e.rec.Sending then tells the next try what may be there. errChanged: the file changed since the look.
func (t *Tab) send(e *edit, content []byte, hash string, agreed about) error {
	if e.bad != nil {
		return e.bad
	}
	if len(content) > maxOpen {
		return errGrown
	}
	t.clearParts(e)
	e.disk.Lock()
	rec := e.rec
	e.disk.Unlock()
	f, err := t.find(rec)
	missing := gone(err) && f.real != ""
	switch {
	case missing && agreed != about{real: f.real}:
		return asks{EditQuestion{Kind: "gone"}, about{real: f.real}}
	case missing:
		err = nil
	case err == nil:
		if err = f.at.mayWrite(f.name); err == nil {
			err = f.read(t.saving)
		}
		if gone(err) { // just now
			err = errChanged
		}
	}
	if err != nil {
		return err
	}
	moved := f.real != string(rec.Real) // whatever is in it: it isn't the file that was opened
	cut := !moved && rec.cut()
	switch {
	case agreed == about{f.real, f.hash}: // an empty hash for a file that is gone
	case !moved && (f.hash == hash || f.hash == rec.Baseline || rec.Sending != nil && f.hash == rec.Sending.Hash):
	case cut && e.leftSo(f, rec):
	default:
		return f.asks(e.page.App != "")
	}
	found := func(r *record) {
		if r.Baseline = f.hash; missing {
			r.Baseline = hashOf(nil)
		} else {
			r.Mode = bits(f.was.mode)
		}
		if r.Real = []byte(f.real); moved && r.Sending != nil { // that was about the other file
			r.Sending = &sending{Hash: r.Sending.Hash}
		}
	}
	if moved || cut { // before sent is another text: the next look goes by one of the two
		e.disk.Lock()
		err = e.note(found)
		e.disk.Unlock()
		if err != nil {
			return err
		}
	}
	if moved {
		t.tabs.edits.mu.Lock()
		e.page.Key, e.into = fileKey(rec.Server, f.real), ""
		t.tabs.edits.mu.Unlock()
	}
	if f.hash == hash { // an earlier try got through after all
		e.confirm(hash, "")
		return nil
	}

	part := partName(f.name)
	partFull := f.at.at(part)
	e.disk.Lock()
	if err = e.write("sent", content); err == nil {
		err = e.note(func(r *record) {
			found(r)
			r.Sending = &sending{hash, cut}
			r.Parts = append(slices.Clone(r.Parts), []byte(partFull)) // after a crash nothing else knows it
		})
	}
	e.disk.Unlock()
	if err != nil {
		return err
	}
	src, err := os.Open(e.file("sent"))
	if err != nil {
		return err
	}
	defer src.Close()
	defer t.tabs.give(f.at.dir, f.name)() // no answer or question from before the save covers it
	was := &f.was
	if missing {
		was = nil
	}
	err = writeEdit(t.saving, src, f.at, f.name, was, edited{known: f.hash, part: part, mode: (&sftp.FileStat{Mode: uint32(rec.Mode)}).FileMode()}, e.got.Store)
	var left leftError
	if errors.As(err, &left) {
		partFull = "" // so it stays in the record
		t.mu.Lock()
		t.leave(f.at.remote, leftover{server: rec.Server, dir: f.at.dir, part: left.part})
		t.mu.Unlock()
	}
	switch {
	case errors.Is(err, errNoName): // it is somebody's
		e.disk.Lock()
		_ = e.note(func(r *record) { r.Parts = r.without(partFull) })
		e.disk.Unlock()
	case missing && errors.Is(err, errExists):
		err = errChanged
	case missing:
	case errors.Is(err, errOwner):
		err = t.writeInto(e, f, src, "owner")
	case errors.Is(err, errFolder):
		err = t.writeInto(e, f, src, "folder")
	case errors.Is(err, errNoSwap):
		err = t.writeInto(e, f, src, "no_swap")
	}
	if err == nil {
		e.confirm(hash, partFull)
	}
	return err
}

// writeInto writes src, what is being sent of e, into f itself, which for this cause can't be swapped for a new
// file: only when the user agreed to that for this file, else the error is asks. What Portty found in f is
// compared once more right before it is emptied.
func (t *Tab) writeInto(e *edit, f there, src *os.File, cause string) error {
	switch {
	case f.was.bare:
		return errNoMode
	case f.was.mode&(fs.ModeSetuid|fs.ModeSetgid) != 0: // no answer could save them
		return errBits
	}
	edits := &t.tabs.edits
	edits.mu.Lock()
	agreed := e.into == f.real
	edits.mu.Unlock()
	if !agreed {
		folder, _ := shown(path.Base(f.at.dir))
		return asks{EditQuestion{Kind: "into", Cause: cause, Folder: folder}, about{f.real, f.hash}}
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	note := func(into bool) error {
		e.disk.Lock()
		defer e.disk.Unlock()
		return e.note(func(r *record) { r.Sending = &sending{r.Sending.Hash, into} })
	}
	e.disk.Lock()
	was := e.rec.cut()
	e.disk.Unlock()
	if err := note(true); err != nil { // on the disk first: from here on the file may be short
		return err
	}
	edits.mu.Lock()
	e.page.Cut, e.writing = true, true
	t.tabs.tell()
	edits.mu.Unlock()
	defer func() {
		edits.mu.Lock()
		defer edits.mu.Unlock()
		e.writing = false
	}()
	err := writeEdit(t.saving, src, f.at, f.name, &f.was, edited{known: f.hash, into: true}, e.got.Store)
	var cut cutError
	if err != nil && !was && !errors.As(err, &cut) { // it wasn't touched
		_ = note(false) // else it is said without need
	}
	return err
}

// confirm notes that the server has the content of this hash, and no unfinished copy at part any more. That is so
// whatever this Mac's disk says to the note: the record on it still has sending then, by which a later run finds it out.
func (e *edit) confirm(hash, part string) {
	e.disk.Lock()
	defer e.disk.Unlock()
	confirmed := func(r *record) { r.Baseline, r.Quiet, r.Sending, r.Parts = hash, hash, nil, r.without(part) }
	if e.note(confirmed) != nil {
		confirmed(&e.rec)
		return
	}
	_ = os.Remove(e.file("sent")) // nobody reads it any more
}

// CloseEdit closes the editor of an edit. With keep, what the server hasn't got stays on this
// Mac; without, it is gone. An upload that runs goes on to its end first, and then it counts as keep: it can
// leave the server's file cut short, which nobody knew who threw the edit away. A Mac app isn't closed by this.
func (t *Tabs) CloseEdit(id string, keep bool) {
	if e := t.edit(id); e != nil && e.page.App == "" {
		t.letGo(e, keep)
	}
}

// letGo is CloseEdit for the editor of e, or for the watching of its copy.
func (t *Tabs) letGo(e *edit, keep bool) {
	t.edits.mu.Lock()
	if e.page.Tab == "" {
		t.edits.mu.Unlock()
		return
	}
	e.keep, e.page.Tab, e.page.Unsafe = keep || e.busy, "", "" // a newer text goes with its editor
	busy := e.busy
	if busy {
		t.tell()
	} else {
		e.wanted = false // else a link that comes up right now would still send it
	}
	t.edits.mu.Unlock()
	if !busy {
		_ = t.settle(e, false)
	}
}

// closeEdits closes the editors of a tab, and watches its Mac apps' copies no longer, and keeps what its server
// hasn't got. The tab is closing, so there will
// be no new one, and no upload and no question goes on without it.
func (t *Tabs) closeEdits(tab *Tab) {
	var idle []*edit
	t.edits.mu.Lock()
	for _, e := range t.edits.all {
		if e.tab != tab {
			continue
		}
		if e.stop != nil {
			e.stop()
		}
		if e.page.Tab != "" {
			e.keep, e.page.Tab, e.page.Unsafe = true, "", ""
		}
		if e.tab = nil; !e.busy {
			e.wanted = false
			idle = append(idle, e)
		}
	}
	t.edits.mu.Unlock()
	for _, e := range idle {
		_ = t.settle(e, false)
	}
	t.GiveUp(tab.key)
}

var (
	errInUse      = errors.New("it's open in an editor, or on its way to the server")
	errSavedAgain = errors.New("the app has saved it again")
	errBeside     = errors.New("another file is beside its copy")
)

// settle is what becomes of an edit that has no editor and isn't being uploaded: it is kept when the server hasn't
// got it. discard: it goes all the same, also one that couldn't be read, and a failed one of a Mac app while that is
// watched. It is the only one that removes an edit, and never one with another file of the user beside its copy
// (errBeside). The copy of a Mac app stays without discard, among the old ones: the app can still have it open. Of
// those only RemoveCopies discards any.
func (t *Tabs) settle(e *edit, discard bool) error {
	e.disk.Lock()
	defer e.disk.Unlock()
	if e.page.App != "" {
		t.notice(e) // what was saved just now stays an edit
	}
	beside := discard && len(e.others(copyFolder))+len(e.others(".")) > 0
	t.edits.mu.Lock()
	q, watched := e.page.Question, e.page.App != "" && e.page.Tab != ""
	listed, old := slices.Contains(t.edits.all, e), slices.Contains(t.edits.old, e)
	switch {
	case !listed && !(old && discard):
		t.edits.mu.Unlock()
		return nil
	case e.page.Tab != "" && !(watched && discard && e.page.State == EditFailed), e.busy, discard && q != nil && q.ID == e.getting: // since it was decided
		t.edits.mu.Unlock()
		return errInUse
	case (watched || old) && e.ahead && !e.odd: // the user didn't know of that
		t.edits.mu.Unlock()
		return errSavedAgain
	case beside:
		t.edits.mu.Unlock()
		return errBeside
	}
	kept := !discard && (e.bad != nil || e.keep && !e.onServer())
	aside := !kept && !discard && e.page.App != ""
	switch {
	case kept:
		e.tab, e.wanted, e.into = nil, false, "" // the file is closed, so the next upload asks anew
		e.turn(EditKept, e.page.Reason)
	case aside:
		t.setAside(e)
	default:
		without := func(all []*edit) []*edit {
			return slices.DeleteFunc(all, func(other *edit) bool { return other == e })
		}
		t.edits.all, t.edits.old = without(t.edits.all), without(t.edits.old)
		e.over, e.tab, e.page.Tab = true, nil, "" // without a tab takeServers finds that nobody waits any more
	}
	if listed {
		t.tell()
	}
	t.edits.mu.Unlock()
	if kept || aside {
		return nil
	}
	err := removeFolder(e.dir) // without discard what stays holds nothing that the server hasn't got
	if err == nil {
		t.leaveParts(e.rec)
	}
	if err != nil && discard {
		left := readEdit(e.dir)
		t.edits.mu.Lock()
		if old && (left.missing() || left.onServer()) {
			t.edits.old = append(t.edits.old, left)
		} else {
			t.edits.all = append(t.edits.all, left)
			t.tell()
		}
		t.edits.mu.Unlock()
	}
	return err
}

// removeFolder removes an edit's folder by a handle of the one it is in: a link in its place, or in it, goes alone.
func removeFolder(dir string) error {
	in, err := openMacPlace(filepath.Dir(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer in.close()
	if e, err := in.into(filepath.Base(dir)); err == nil { // the record goes last: without it nobody knows whose copy this was
		err = e.root.RemoveAll(copyFolder)
		e.close()
		if err != nil {
			return err
		}
	}
	return in.root.RemoveAll(filepath.Base(dir))
}
