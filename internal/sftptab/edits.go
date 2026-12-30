package sftptab

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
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
	EditFailed    = "failed"
	EditKept      = "kept" // its editor is closed, and the server hasn't got it
)

// Edit is a file of a server that is being edited, for the page.
type Edit struct {
	ID       string `json:"id"`
	Key      string `json:"key"`    // as Opened.Key
	Conn     string `json:"conn"`   // the connection: id:{ID} or alias:{alias}
	Tab      string `json:"tab"`    // the SFTP tab it was opened in; "" once it is closed
	Name     string `json:"name"`   // as shown, as Path and Server
	Path     string `json:"path"`   // as it was opened, by a link too
	Server   string `json:"server"` // user@host, the host, or the alias
	App      string `json:"app"`    // "" for the built-in editor
	State    string `json:"state"`  // one of the states above, waiting or opening
	Reason   string `json:"reason"` // failed: why, as the end of a sentence
	Unsafe   string `json:"unsafe"` // why the newest text couldn't be kept on this Mac, "" when it was
	ReadOnly bool   `json:"readOnly"`
	Cut      bool   `json:"cut"`    // the server's file may be cut short
	Size     int64  `json:"size"`   // in bytes, as for the server
	Got      int64  `json:"got"`    // bytes on their way
	Edited   int64  `json:"edited"` // Unix milliseconds, 0 for never
	Saved    int64  `json:"saved"`  // when the server got it last, the same
}

var (
	errOtherServer = errors.New("this connection leads to another server now")
	errNotAsBefore = errors.New("it changed on the server")
	errNoPlace     = errors.New("this Mac has no place to keep your edit safe")
	errGrown       = errors.New("the file is now larger than 20 MB")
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
}

type edit struct {
	dir  string
	form textForm

	disk sync.Mutex // whoever writes to dir holds it; it comes before edits.mu
	rec  record     // as edit.json
	over bool       // dir is removed

	// Guarded by edits.mu.
	page    Edit
	tab     *Tab   // nil once its editor is closed
	content []byte // the newest, as the file text
	hash    string // of content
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

// Edits are all edits, in the order they were opened.
func (t *Tabs) Edits() []Edit {
	t.edits.mu.Lock()
	defer t.edits.mu.Unlock()
	return t.list()
}

func (t *Tabs) edit(id string) *edit {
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
}

// opened answers with the edit of the file key that is open in an editor, if there is one: with the
// text as this Mac has it, so the server isn't asked for it. t.edits.mu is held.
func (t *Tabs) opened(key string) (Opened, bool) {
	for _, e := range t.edits.all {
		if e.tab != nil && e.page.Key == key {
			page := e.page
			return Opened{Kind: "text", Name: page.Name, MIME: "text/plain", Key: key, Size: page.Size, Edit: &page, Text: e.form.text(e.content)}, true
		}
	}
	return Opened{}, false
}

// begin makes an edit of f in this tab: on the disk first.
func (t *Tab) begin(f textFile, key string) (Opened, error) {
	tabs := t.tabs
	if tabs.EditsDir == "" {
		return Opened{}, errNoPlace
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id) // it can't fail
	now := time.Now().UnixMilli()
	e := &edit{dir: filepath.Join(tabs.EditsDir, hex.EncodeToString(id)), form: f.form, tab: t, content: f.data, hash: hashOf(f.data)}
	e.page = Edit{ID: hex.EncodeToString(id), Key: key, Conn: t.key, Tab: t.ID, Server: t.State().Server, State: EditOpen, Size: int64(len(f.data))}
	e.page.Name, _ = shown(path.Base(f.full))
	e.page.Path, _ = shown(f.full)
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
		err = sshconn.ReplaceFile(e.file("text"), f.data)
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

// note changes the record, on the disk first. e.disk is held.
func (e *edit) note(change func(*record)) error {
	next := e.rec
	change(&next)
	b, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = sshconn.ReplaceFile(e.file("edit.json"), b)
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
	content := e.form.bytes(text)
	hash := hashOf(content)
	var err error
	t.edits.mu.Lock()
	same := hash == e.hash
	t.edits.mu.Unlock()
	if !same {
		if err = e.note(func(r *record) { r.Edited = time.Now().UnixMilli() }); err == nil {
			err = sshconn.ReplaceFile(e.file("text"), content)
		}
	}
	quiet := e.rec.Quiet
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
		e.page.State = stateOf(e.hash == quiet)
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
	settled := e.rec.Sending == nil // no try before left it open what the server has
	t.edits.mu.Lock()
	tab, done := e.tab, settled && !e.busy && e.hash == e.rec.Quiet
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

// upload starts to put e's newest content on the server, or lets the upload that runs do it next.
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
		content, hash := e.content, e.hash
		tabs.edits.mu.Unlock()

		err := t.send(e, content, hash)

		tabs.edits.mu.Lock()
		if err == nil {
			e.page.Saved = time.Now().UnixMilli()
		}
		if more = e.again && (err != nil || e.hash != hash); !more {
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
	was, err = dst.lstat(name) // before the content, so that writeFile sees what changes from here on
	if err == nil && was.kind != "file" {
		err = errNotAsBefore
	}
	if err != nil {
		return err
	}
	now, err := t.hashAt(server, real, was.size)
	if err != nil {
		return err
	}
	switch {
	case now == hash: // an earlier try got through after all
		return t.confirm(e, hash)
	case now == rec.Baseline, rec.Sending != nil && now == rec.Sending.Hash:
	default:
		return errNotAsBefore
	}

	e.disk.Lock()
	if err = sshconn.ReplaceFile(e.file("sent"), content); err == nil {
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
	switch err = writeFile(t.ctx, src, dst, name, &was, "", nil); {
	case errors.Is(err, errChanged):
		return errNotAsBefore
	case errors.Is(err, context.Canceled):
		return errLost
	case err != nil:
		return err
	}
	return t.confirm(e, hash)
}

// confirm notes that the server has the content of this hash.
func (t *Tab) confirm(e *edit, hash string) error {
	e.disk.Lock()
	defer e.disk.Unlock()
	err := e.note(func(r *record) { r.Baseline, r.Quiet, r.Sending = hash, hash, nil })
	if err == nil {
		err = os.Remove(e.file("sent"))
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return err
}

// hashAt is the hash of a whole file of the server that had this size just now.
func (t *Tab) hashAt(server remote, full string, size int64) (string, error) {
	if size > maxOpen { // nothing that large was opened here, or sent
		return "", errNotAsBefore
	}
	file, err := server.open(full)
	if err != nil {
		return "", err
	}
	defer file.Close()
	var all bytes.Buffer
	c := &counted{ctx: t.ctx, w: &all, size: size}
	if _, err = file.WriteTo(c); errors.Is(c.err, errMoved) { // it is longer by now
		return "", errNotAsBefore
	}
	if err != nil && err != io.EOF {
		return "", said(err)
	}
	return hashOf(all.Bytes()), nil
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
// only one that removes an edit.
func (t *Tabs) settle(e *edit) {
	e.disk.Lock()
	defer e.disk.Unlock()
	t.edits.mu.Lock()
	kept := e.keep && e.hash != e.rec.Quiet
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
