package sftptab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif" // for its size alone, as image/png
	_ "image/png"
	"io"
	"path"
	"strings"
	"sync/atomic"

	"github.com/scottkw/portty/internal/previewfile"
)

const (
	maxOpen   = 20_000_000  // the largest file that is opened, in bytes
	firstPart = 64 << 10    // what a file is looked at before the rest is asked for
	maxPixels = 100_000_000 // more of them can take the window's memory (31-RESULTS.md, fact image-bomb)
)

// Opened is a file of the server for the page, or the problem with it.
type Opened struct {
	Kind string `json:"kind"` // image, pdf, markdown or text
	Name string `json:"name"` // as shown; a link's own
	MIME string `json:"mime"`
	// Key is the same for the same file of the same server, by whatever link or tab it is opened.
	Key  string `json:"key"`
	Size int64  `json:"size"` // also of a file that is too large
	Data []byte `json:"data"` // nil for text
	Edit *Edit  `json:"edit"` // for text; the one that is open already, if there is one
	Text string `json:"text"` // for the editor: with LF alone, and no mark
	// Kept are the edits of this text that aren't on the server and have no editor, how app: that a Mac app left. Then
	// nothing was opened.
	Kept []Edit `json:"kept"`
	App  string `json:"app"` // how app: what the app is called
	// Other is what has the file already, with open_here (Portty's editor), edit_here (an edit of that one, which
	// has no editor any more) and open_there (a Mac app, or an edit from one).
	Other *Edit `json:"other"`
	// Closed is the edit whose editor was closed for this, "" for none: it had no changes.
	Closed string `json:"closed"`
	// Problem is one of failed, too_large, text_too_large, not_utf8, mixed_lines, long_line,
	// not_viewable, too_many_pixels, not_a_file, open_there and cancelled; how app: failed, too_large, not_a_file,
	// not_text, read_only, bad_name, would_rewrite, no_app, app_gone, app_failed, cancelled and Other's.
	Problem Problem `json:"problem"`
}

// Opening is a file on its way.
type Opening struct {
	Name string `json:"name"` // as shown
	Got  int64  `json:"got"`
	Size int64  `json:"size"` // as the server says, but never less than Got; 0 when it isn't known
}

type opening struct {
	ctx  context.Context
	stop context.CancelFunc
	got  atomic.Int64
	app  MacApp // and the row that shows it, when it is for one
	row  *edit
}

// Open reads a file of the server's pane into memory; it is never on this Mac's disk. A link
// gives the file it leads to. Another Open, StopOpening and closing the tab end it with "cancelled".
// how is open, or edit for the text of a file that open shows as something else. Text becomes an
// edit, and that is on this Mac's disk, unless the server doesn't let the user write to the file.
// app opens a text in the Mac's app for that: see openInApp.
func (t *Tab) Open(folder, item int, how string) Opened {
	if how == "app" {
		return t.openInApp(folder, item)
	}
	o := t.beginOpening(t.ctx)
	defer t.endOpening(o)
	in, it, err := t.itemOf(folder, item)
	if err != nil {
		return Opened{Problem: failed(err, "")}
	}
	if it.kind != "file" {
		it.size = 0 // a link's own
	}
	t.showOpening(o, it.name, it.size)
	opened, text := t.readFor(o, in, it.name, how == "edit")
	if o.ctx.Err() != nil {
		return Opened{Problem: named("cancelled", it.name)}
	}
	if text != nil { // only now: an opening that was given up leaves no edit
		if opened, err = t.begin(*text, opened.Key); err != nil {
			return Opened{Problem: failed(err, it.name)}
		}
	}
	return opened
}

// itemOf is an item of a folder of the server's pane, and that folder.
func (t *Tab) itemOf(folder, item int) (in serverPlace, it entry, err error) {
	p, f := t.kept(Server, folder)
	if p == nil {
		return in, it, errLost
	}
	if f == nil {
		return in, it, errGone
	}
	it, ok := f.items[item]
	if !ok {
		return in, it, errGone
	}
	return serverPlace{remote: p.side.(remote), dir: f.path}, it, nil
}

// readFor is read, until o ends: a call can hang as long as the link does. Then both are empty.
func (t *Tab) readFor(o *opening, in serverPlace, name string, asText bool) (Opened, *textFile) {
	type answer struct {
		opened Opened
		text   *textFile
	}
	done := make(chan answer, 1)
	go func() {
		opened, text := t.read(o, in, name, asText)
		done <- answer{opened, text}
	}()
	select {
	case <-o.ctx.Done():
		return Opened{}, nil
	case a := <-done:
		return a.opened, a.text
	}
}

// StopOpening ends the opening that is under way, if there is one.
func (t *Tab) StopOpening() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stopOpening()
}

// stopOpening is StopOpening with t.mu held.
func (t *Tab) stopOpening() {
	if t.opening == nil {
		return
	}
	t.opening.stop()
	t.opening = nil
	t.set(func(s *State) { s.Opening = nil })
}

func (t *Tab) beginOpening(ctx context.Context) *opening {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stopOpening()
	o := &opening{}
	o.ctx, o.stop = context.WithCancel(ctx)
	t.opening = o
	return o
}

func (t *Tab) endOpening(o *opening) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.opening == o {
		t.stopOpening()
	}
}

// showOpening puts o into the state, where tick goes on with it.
func (t *Tab) showOpening(o *opening, name string, size int64) {
	name, _ = shown(name)
	next := Opening{Name: name, Size: max(0, size)}
	t.mu.Lock()
	defer t.mu.Unlock()
	if o.row != nil {
		t.tabs.edits.mu.Lock()
		defer t.tabs.edits.mu.Unlock()
		if o.row.page.Size != next.Size {
			o.row.page.Size = next.Size
			t.tabs.tell()
		}
		return
	}
	if t.opening != o || t.state.Opening != nil && *t.state.Opening == next {
		return
	}
	t.set(func(s *State) { s.Opening = &next })
	t.watch()
}

// read is a file for the page, or what of it begin and copyOut need. asText: whatever else it could be. An app gets
// any text there is, so for one it is refused only as a file that is none.
func (t *Tab) read(o *opening, in serverPlace, name string, asText bool) (Opened, *textFile) {
	no := func(p Problem) (Opened, *textFile) { return Opened{Problem: p}, nil }
	server, forApp, got := in.remote, o.row != nil, &o.got
	if forApp {
		got = &o.row.got
	}
	was, err := in.lstat(name)
	if err != nil {
		return no(failed(err, name))
	}
	if !was.replaceable() { // no file, and no link to one: a pipe isn't even opened
		return no(named("not_a_file", name))
	}
	tooLarge := func(code string, size int64) (Opened, *textFile) {
		return Opened{Size: size, Problem: named(code, name)}, nil
	}
	if was.size > maxOpen {
		return tooLarge("too_large", was.size)
	}
	t.showOpening(o, name, was.size)
	real, err := in.realOf(name, was)
	if err != nil {
		return no(failed(err, name))
	}
	key := fileKey(server.identity, real)
	if forApp || asText || !markdownName(real) {
		t.tabs.lookAtOld(func(r record) bool { return fileKey(r.Server, string(r.Real)) == key })
	}
	if forApp {
		t.tabs.edits.mu.Lock()
		used, ok := t.tabs.usedForApp(key, o.row.page.Name)
		t.tabs.edits.mu.Unlock()
		if ok {
			return used, nil
		}
		if o.app.rewrites(real) {
			return no(named("would_rewrite", name))
		}
	} else if asText || !markdownName(real) { // Markdown has a preview too
		t.tabs.edits.mu.Lock()
		opened, ok := t.tabs.opened(key)
		t.tabs.edits.mu.Unlock()
		if ok {
			return opened, nil
		}
	}
	file, err := server.open(real)
	if err != nil {
		return no(failed(err, name))
	}
	defer file.Close()
	info, err := file.Stat()
	if err == nil {
		err = isFile(info.Mode())
	}
	if err != nil {
		return no(failed(err, name))
	}

	data := make([]byte, firstPart)
	n, err := file.ReadAt(data, 0) // asks again until it is full
	data = data[:n]
	noText := func() bool { return forApp && notText(path.Base(real), data) }
	if err == nil && noText() {
		return no(named("not_text", name))
	}
	if err == nil { // there can be more
		if kind, _ := kindOf(path.Base(real), data); (asText || kind == "text") && bytes.IndexByte(data, 0) >= 0 {
			return no(named("not_viewable", name))
		}
		// What arrives counts, not the size it says: a file of /proc says 0, a liar anything.
		var all bytes.Buffer
		c := &counted{ctx: o.ctx, w: &all, size: maxOpen, progress: got.Store}
		if _, err = file.WriteTo(c); errors.Is(c.err, errMoved) {
			return tooLarge("too_large", max(was.size, maxOpen+1))
		}
		data = all.Bytes()
	}
	if err != nil && err != io.EOF {
		return no(failed(said(err), name))
	}

	if noText() {
		return no(named("not_text", name))
	}
	kind, mime := kindOf(path.Base(real), data)
	if asText {
		kind = "text"
	}
	switch kind {
	case "image":
		n, ok := pixels(mime, data)
		if !ok { // WebKit might still draw it
			return no(failed(errors.New("its size in pixels can't be read"), name))
		}
		if n > maxPixels {
			return no(named("too_many_pixels", name))
		}
	case "text":
		_, form, code := readText(data)
		if code != "" && !forApp {
			return tooLarge(code, int64(len(data)))
		}
		text := &textFile{server: server, full: in.at(name), real: real, mode: bits(info.Mode()), data: data, form: form}
		if text.readOnly, err = (serverPlace{remote: server, dir: path.Dir(real)}).readOnly(path.Base(real)); err != nil {
			return no(failed(err, name))
		}
		// A file of /proc says 0 bytes, one of /sys too many. No save could ever compare it, so it is only shown.
		text.readOnly = text.readOnly || info.Size() != int64(len(data))
		if text.readOnly && forApp {
			return no(named("read_only", name))
		}
		return Opened{Key: key}, text
	}
	opened := Opened{Kind: kind, MIME: mime, Key: key, Size: int64(len(data)), Data: data}
	opened.Name, _ = shown(name)
	return opened, nil
}

// fileKey is Opened.Key for the file with this real path on the server with this identity.
func fileKey(identity, real string) string {
	sum := sha256.Sum256([]byte(identity + "\x00" + real))
	return hex.EncodeToString(sum[:16])
}

// realOf is the full path of the file that name is or leads to, without links: a folder above it can
// be one too. was is what lstat said of name.
func (p serverPlace) realOf(name string, was seen) (string, error) {
	at, as := p.follow(name, was)
	real, err := p.client.RealPath(at.(serverPlace).at(as))
	if err == nil && !path.IsAbs(real) {
		err = errAnswer
	}
	return real, said(err)
}

// markdownName reports whether a file can be Markdown, as previewfile.MIME tells by its name.
func markdownName(full string) bool {
	ext := strings.ToLower(path.Ext(full))
	return ext == ".md" || ext == ".markdown"
}

// kindOf is how a file is opened; name is its own, not a link's. Text is whatever is nothing else,
// and may still be no text. An SVG is text too: a small one can stop the whole window (fact image-bomb).
func kindOf(name string, data []byte) (kind, mime string) {
	switch mime = previewfile.MIME(name, data); mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return "image", mime
	case "application/pdf":
		return "pdf", mime
	case "text/markdown":
		return "markdown", mime
	}
	return "text", "text/plain"
}

// notText reports whether no app for texts can do anything with a file.
func notText(name string, data []byte) bool {
	kind, _ := kindOf(name, data)
	return kind == "image" || kind == "pdf" || bytes.IndexByte(data, 0) >= 0
}

// pixels is how many pixels WebKit makes of a picture, from what it says of itself: nothing is
// decoded. ok is false when that can't be told for certain.
func pixels(mime string, data []byte) (n int64, ok bool) {
	switch mime {
	case "image/jpeg":
		return jpegPixels(data)
	case "image/webp":
		return webpPixels(data)
	case "image/png":
		if bytes.Count(data, []byte("\x00\x00\x00\rIHDR")) != 1 { // which one counts wasn't measured
			return 0, false
		}
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(data)) // of a GIF the screen, as WebKit
	n = int64(c.Width) * int64(c.Height)
	return n, err == nil && n > 0
}

// jpegPixels goes through the whole picture and not only to its first frame header: WebKit draws the
// size of the last one. A later one that is larger is refused, and so is a marker that decoders
// don't agree on.
func jpegPixels(b []byte) (n int64, ok bool) {
	scan := false
	for i := 2; i < len(b); {
		at := bytes.IndexByte(b[i:], 0xFF) // over what isn't a marker, such as the scan itself
		if at < 0 {
			break
		}
		for i += at; i < len(b) && b[i] == 0xFF; {
			i++
		}
		if i == len(b) {
			break
		}
		marker := b[i]
		i++
		switch {
		case marker <= 1, marker >= 0xD0 && marker <= 0xD8: // no length: a byte of the scan, a restart, a start
			continue
		case marker == 0xD9: // the end
			return n, scan && n > 0
		case marker < 0xC0, marker == 0xC8, marker == 0xDC, marker == 0xDE, marker == 0xDF, marker >= 0xF0 && marker != 0xFE:
			return 0, false
		}
		if len(b)-i < 2 {
			break
		}
		size := int(binary.BigEndian.Uint16(b[i:]))
		if size < 2 {
			return 0, false
		}
		if marker < 0xD0 && marker != 0xC4 && marker != 0xCC { // a frame header
			if len(b)-i < 7 {
				return 0, false
			}
			next := int64(binary.BigEndian.Uint16(b[i+3:])) * int64(binary.BigEndian.Uint16(b[i+5:]))
			if next == 0 || n > 0 && next > n {
				return 0, false
			}
			n = max(n, next)
		}
		scan = scan || marker == 0xDA
		i += size
	}
	return n, scan && n > 0
}

// webpPixels is the largest size that a WebP's parts give: its frame, or the canvas around it.
func webpPixels(b []byte) (n int64, ok bool) {
	for i := 12; len(b)-i >= 8; {
		size := int(binary.LittleEndian.Uint32(b[i+4:]))
		c := b[i+8:]
		var w, h int64
		switch string(b[i : i+4]) {
		case "VP8 ":
			if len(c) < 10 || string(c[3:6]) != "\x9d\x01\x2a" {
				return 0, false
			}
			w, h = int64(binary.LittleEndian.Uint16(c[6:])&0x3FFF), int64(binary.LittleEndian.Uint16(c[8:])&0x3FFF)
		case "VP8L":
			if len(c) < 5 || c[0] != 0x2F {
				return 0, false
			}
			bits := binary.LittleEndian.Uint32(c[1:])
			w, h = int64(bits&0x3FFF)+1, int64(bits>>14&0x3FFF)+1
		case "VP8X":
			if len(c) < 10 {
				return 0, false
			}
			w, h = int64(binary.LittleEndian.Uint32(c[3:])>>8)+1, int64(binary.LittleEndian.Uint32(c[6:])>>8)+1
		}
		n = max(n, w*h)
		i += 8 + size + size&1
	}
	return n, n > 0
}
