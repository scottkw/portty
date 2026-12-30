package sftptab

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
)

// The states of an edit.
const (
	EditOpen      = "open"   // as on the server
	EditEdited    = "edited" // on this Mac, and not on the server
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
	Tab    string `json:"tab"`    // the SFTP tab it was opened in; "" once it is closed
	Name   string `json:"name"`   // as shown, as Path and Server
	Path   string `json:"path"`   // as it was opened, by a link too
	Server string `json:"server"` // user@host, the host, or the alias
	App    string `json:"app"`    // "" for the built-in editor
	State  string `json:"state"`  // one of the states above, or opening
	Reason string `json:"reason"` // failed: why, as the end of a sentence
	Unsafe string `json:"unsafe"` // why the newest text couldn't be kept on this Mac, "" when it was
	// Unreadable: kept, but Portty can't read it, and why, as the end of a sentence. Only its ID is known,
	// or what else its record says.
	Unreadable string `json:"unreadable"`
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
)

// What this Mac's disk can refuse, for tests.
var replaceFile = sshconn.ReplaceFile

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
	Opened     int64    `json:"opened"` // Unix milliseconds
	Edited     int64    `json:"edited"`
	Mode       int      `json:"mode"` // when it was opened
	CRLF       bool     `json:"crlf"`
	BOM        bool     `json:"bom"`
	Baseline   string   `json:"baseline"` // the hash of what the server had last, as far as this app knows
	Quiet      string   `json:"quiet"`    // the hash of a content that nobody would miss
	Sending    *sending `json:"sending"`  // from before an upload until the server confirmed it
}

type sending struct {
	Hash string `json:"hash"`
	Into bool   `json:"into"` // it is written into the file itself
}

// edits are the files that are being edited, and those that were and aren't on their server.
type edits struct {
	mu  sync.Mutex // the last lock of all, and never held while a server or the disk is asked
	all []*edit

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
	tab     *Tab   // nil once its editor is closed
	content []byte // the newest, as the file text
	hash    string // of content
	saved   []byte // what goes up: content as it was at the last Save, or when e was made
	busy    bool   // an upload runs
	again   bool   // Save was asked for since it began
	keep    bool   // what CloseEdit said, for the end of the upload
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
		t.settle(e)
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
		e.content, err = readRegular(dir, "text")
		if e.hash = hashOf(e.content); errors.Is(err, fs.ErrNotExist) && e.rec.Edited == 0 {
			e.hash, err = e.rec.Quiet, nil // the app ended while it was opened
		}
		return err
	}()
	e.saved = e.content
	r := e.rec
	e.page = Edit{ID: filepath.Base(dir), Conn: r.Conn, App: r.App, State: EditKept, Size: int64(len(e.content)), Edited: r.Edited}
	if len(r.Path) > 0 {
		e.page.Name, _ = shown(path.Base(string(r.Path)))
	}
	e.page.Path, _ = shown(string(r.Path))
	e.page.Server, _ = shown(r.ServerName)
	e.page.Key = fileKey(r.Server, string(r.Real))
	if e.bad != nil {
		e.page.Unreadable = reason(e.bad)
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
		!isHash(r.Baseline), !isHash(r.Quiet), r.Sending != nil && !isHash(r.Sending.Hash):
		return errDamaged
	}
	return nil
}

// onServer reports whether the server has the newest text for certain. Whoever asks holds e.disk and
// edits.mu, or is the only one that has e.
func (e *edit) onServer() bool {
	return e.bad == nil && e.hash == e.rec.Quiet && e.rec.Sending == nil // else the server may have what was sent
}

// Edits are all edits, in the order they were opened.
func (t *Tabs) Edits() []Edit {
	t.load()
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
// text as this Mac has it, so the server isn't asked for it. t.edits.mu is held.
func (t *Tabs) opened(key string) (Opened, bool) {
	for _, e := range t.edits.all {
		if e.tab != nil && e.page.Key == key {
			return e.opened(), true
		}
	}
	return Opened{}, false
}

func (e *edit) opened() Opened {
	page := e.page
	return Opened{Kind: "text", Name: page.Name, MIME: "text/plain", Key: page.Key, Size: page.Size, Edit: &page, Text: e.form.text(e.content)}
}

// begin makes an edit of f in this tab: on the disk first. One that is only read is made nowhere but
// in the answer.
func (t *Tab) begin(f textFile, key string) (Opened, error) {
	tabs := t.tabs
	id := make([]byte, 16)
	_, _ = rand.Read(id) // it can't fail
	now := time.Now().UnixMilli()
	e := &edit{form: f.form, tab: t, content: f.data, saved: f.data, hash: hashOf(f.data)}
	e.page = Edit{ID: hex.EncodeToString(id), Key: key, Conn: t.key, Tab: t.ID, Server: t.State().Server, State: EditOpen, ReadOnly: f.readOnly, Size: int64(len(f.data))}
	e.page.Name, _ = shown(path.Base(f.full))
	e.page.Path, _ = shown(f.full)
	if f.readOnly { // nothing will change, so nothing is kept
		return e.opened(), nil
	}
	if tabs.EditsDir == "" {
		return Opened{}, errNoPlace
	}
	tabs.load() // or it would take this one for one of an earlier run
	e.dir = filepath.Join(tabs.EditsDir, e.page.ID)
	if err := os.MkdirAll(tabs.EditsDir, 0o700); err != nil {
		return Opened{}, err
	}
	if err := os.Mkdir(e.dir, 0o700); err != nil {
		return Opened{}, err
	}
	err := e.note(func(r *record) {
		*r = record{
			Version: recordVersion, Conn: t.key, Server: f.server.identity, ServerName: e.page.Server, Path: []byte(f.full), Real: []byte(f.real),
			Opened: now, Mode: f.mode, CRLF: f.form.crlf, BOM: f.form.bom, Baseline: e.hash, Quiet: e.hash,
		}
	})
	if err == nil {
		err = e.write("text", f.data)
	}
	if err != nil {
		_ = os.RemoveAll(e.dir) // nothing was typed yet
		return Opened{}, err
	}

	o, mine := t.register(e)
	if !mine {
		_ = os.RemoveAll(e.dir)
	}
	return o, nil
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
	tab, done := e.tab, !e.busy && e.onServer()
	if done && e.page.State != EditOpen {
		e.page.State, e.page.Reason = EditOpen, ""
		t.tell()
	}
	t.edits.mu.Unlock()
	switch {
	case done:
	case tab == nil: // closed just now: the text is kept, but nothing will send it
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
	switch {
	case e.busy:
		e.again = true
	case !t.queue.closing && e.tab == t: // else it was closed just now
		e.busy = true
		e.page.State, e.page.Reason = EditUploading, ""
		tabs.tell()
		t.queue.working.Go(func() { t.uploads(e) })
	}
}

// uploads uploads e until nothing newer was saved.
func (t *Tab) uploads(e *edit) {
	tabs := t.tabs
	for more := true; more; {
		tabs.edits.mu.Lock()
		e.again = false
		content := e.saved
		tabs.edits.mu.Unlock()

		hash := hashOf(content)
		err := t.send(e, content, hash)
		if errors.Is(err, context.Canceled) { // the tab closes
			err = errLost
		}

		tabs.edits.mu.Lock()
		if err == nil {
			e.page.Saved = time.Now().UnixMilli()
		}
		if more = e.again && (err != nil || hashOf(e.saved) != hash); !more {
			e.busy = false
			e.page.State = stateOf(e.hash == hash)
			if err != nil {
				e.page.State, e.page.Reason = EditFailed, reason(err)
			}
		}
		tabs.tell()
		closed := !more && e.tab == nil
		tabs.edits.mu.Unlock()
		if closed {
			tabs.settle(e)
		}
	}
}

// send puts content on the server, in place of what the edit began with and nothing else. An error
// means that Portty can't say the server has it; e.rec.Sending then tells the next try what may be there.
func (t *Tab) send(e *edit, content []byte, hash string) error {
	if e.bad != nil {
		return e.bad
	}
	if len(content) > maxOpen {
		return errGrown
	}
	p := t.pane(Server)
	if p == nil {
		return errLost
	}
	server := p.side.(remote)
	e.disk.Lock()
	rec := e.rec
	e.disk.Unlock()
	if server.identity != rec.Server {
		return errOtherServer
	}
	at, as := serverPlace{remote: server, dir: path.Dir(string(rec.Path))}, path.Base(string(rec.Path))
	was, err := at.lstat(as)
	if err != nil {
		return err
	}
	if !was.replaceable() {
		return errNotAsBefore
	}
	real, err := at.realOf(as, was)
	if err != nil {
		return err
	}
	if real != string(rec.Real) { // whatever is in it: it isn't the file that was opened
		return errNotAsBefore
	}
	dst, name := serverPlace{remote: server, dir: path.Dir(real)}, path.Base(real)
	was, err = dst.lstat(name) // before the content, so that writeEdit sees what changes from here on
	if err == nil && was.kind != "file" {
		err = errNotAsBefore
	}
	if err != nil {
		return err
	}
	if err = dst.mayWrite(name); err != nil {
		return err
	}
	data, _, err := readAll(t.saving, dst, name, maxOpen)
	if errors.Is(err, errMoved) { // nothing that large was opened here, or sent
		return errNotAsBefore
	}
	if err != nil {
		return err
	}
	now := hashOf(data)
	switch {
	case now == hash: // an earlier try got through after all
		e.confirm(hash)
		return nil
	case now == rec.Baseline, rec.Sending != nil && now == rec.Sending.Hash:
	default:
		return errNotAsBefore
	}

	e.disk.Lock()
	if err = e.write("sent", content); err == nil {
		err = e.note(func(r *record) { r.Baseline, r.Sending = now, &sending{Hash: hash} })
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
	defer t.give(dst.dir, name)() // no answer or question from before the save covers it
	err = writeEdit(t.saving, src, dst, name, &was, edited{known: now}, nil)
	var left leftError
	if errors.As(err, &left) {
		t.mu.Lock()
		t.leave(server, leftover{server: server.identity, dir: dst.dir, part: left.part})
		t.mu.Unlock()
	}
	if errors.Is(err, errChanged) {
		return errNotAsBefore
	}
	if err == nil {
		e.confirm(hash)
	}
	return err
}

// confirm notes that the server has the content of this hash. That is so whatever this Mac's disk
// says to the note: the record on it still has sending then, by which a later run finds it out.
func (e *edit) confirm(hash string) {
	e.disk.Lock()
	defer e.disk.Unlock()
	confirmed := func(r *record) { r.Baseline, r.Quiet, r.Sending = hash, hash, nil }
	if e.note(confirmed) != nil {
		confirmed(&e.rec)
		return
	}
	_ = os.Remove(e.file("sent")) // nobody reads it any more
}

// CloseEdit closes the editor of an edit. With keep, what the server hasn't got stays on this
// Mac; without, it is gone. An upload that runs goes on to its end first.
func (t *Tabs) CloseEdit(id string, keep bool) {
	if e := t.edit(id); e != nil {
		t.closeEdit(e, keep)
	}
}

func (t *Tabs) closeEdit(e *edit, keep bool) {
	t.edits.mu.Lock()
	if e.tab == nil {
		t.edits.mu.Unlock()
		return
	}
	e.tab, e.keep, e.page.Tab = nil, keep, ""
	busy := e.busy
	t.edits.mu.Unlock()
	if !busy {
		t.settle(e)
	}
}

// closeEdits closes the editors of a tab, and keeps what its server hasn't got. The tab is closing,
// so there will be no new one.
func (t *Tabs) closeEdits(tab *Tab) {
	t.edits.mu.Lock()
	mine := slices.DeleteFunc(slices.Clone(t.edits.all), func(e *edit) bool { return e.tab != tab })
	t.edits.mu.Unlock()
	for _, e := range mine {
		t.closeEdit(e, true)
	}
}

// settle is what becomes of an edit whose editor is closed and that isn't being uploaded. It is the
// only one that removes an edit, and never one that couldn't be read.
func (t *Tabs) settle(e *edit) {
	e.disk.Lock()
	defer e.disk.Unlock()
	t.edits.mu.Lock()
	kept := e.bad != nil || e.keep && !e.onServer()
	if kept {
		e.page.State = EditKept
	} else {
		t.edits.all = slices.DeleteFunc(t.edits.all, func(other *edit) bool { return other == e })
		e.over = true
	}
	t.tell()
	t.edits.mu.Unlock()
	if !kept {
		_ = os.RemoveAll(e.dir) // what can't be removed holds nothing that the server hasn't got
	}
}
