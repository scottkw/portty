package sftptab

// Phase 31 (FILE-01, FILE-07): a file of the server, opened in the app. The server is macOS's own
// sftp-server over a pipe, or pkg/sftp's where it has to lie.

import (
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

var picture = pngOf(5, 3)

// Pictures of 5 by 3 pixels, by cwebp and cjpeg.
const (
	webpLossy    = "UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoFAAMAAgA0JaACdLoB+AADsAD+8MQL/yC5YXXI1/8gP+QH/ID/+PIAAAA="
	webpLossless = "UklGRhwAAABXRUJQVlA4TA8AAAAvBIAAAAcQ/Y/+ByKi/wEA"
	webpExtended = "UklGRmAAAABXRUJQVlA4WAoAAAAQAAAABAAAAgAAQUxQSAoAAAABB1DAiAhERP8DVlA4IDAAAADQAQCdASoFAAMAAgA0JaACdLoB+AADsAD+8MQL/yC5YXXI1/8gP+QH/ID/+PIAAAA="
	progressive  = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDABALDA4MChAODQ4SERATGCgaGBYWGDEjJR0oOjM9PDkzODdASFxOQERXRTc4UG1RV19iZ2hnPk1xeXBkeFxlZ2P/2wBDARESEhgVGC8aGi9jQjhCY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2P/wgARCAADAAUDASIAAhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAT/xAAVAQEBAAAAAAAAAAAAAAAAAAAEBf/aAAwDAQACEAMQAAABiBb3/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABBQJ//8QAFBEBAAAAAAAAAAAAAAAAAAAAAP/aAAgBAwEBPwF//8QAFBEBAAAAAAAAAAAAAAAAAAAAAP/aAAgBAgEBPwF//8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQAGPwJ//8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPyF//9oADAMBAAIAAwAAABAD/8QAFBEBAAAAAAAAAAAAAAAAAAAAAP/aAAgBAwEBPxB//8QAFBEBAAAAAAAAAAAAAAAAAAAAAP/aAAgBAgEBPxB//8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxB//9k="
)

func decoded(t *testing.T, text string) string {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(text)
	must(t, err)
	return string(data)
}

// pngOf is the start of a PNG that says it has this size, and nothing of the picture.
func pngOf(w, h uint32) string {
	head := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), w), h)
	head = append(head, 8, 2, 0, 0, 0)
	return "\x89PNG\r\n\x1a\n\x00\x00\x00\r" + string(binary.BigEndian.AppendUint32(head, crc32.ChecksumIEEE(head)))
}

// Parts of a JPEG that nobody could draw.
const (
	jpegStart = "\xff\xd8"
	jpegJFIF  = "\xff\xe0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"
	jpegScan  = "\xff\xda\x00\x08\x01\x01\x00\x00\x3f\x00scan\xff\x00\xff\xd0more"
	jpegEnd   = "\xff\xd9"
)

func jpegFrame(w, h uint16) string {
	b := binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16([]byte("\xff\xc0\x00\x0b\x08"), h), w)
	return string(b) + "\x01\x01\x11\x00"
}

// opener is a tab whose server pane shows dir.
func opener(t *testing.T, dir string) (*Tab, *server, Folder) {
	t.Helper()
	tab, srv := openTab(t, t.TempDir()), startServer(t)
	tab.tabs.EditsDir = filepath.Join(t.TempDir(), "edits")
	srv.remote.identity = "me@one:22"
	tab.up(srv.remote, nil)
	return tab, srv, goServer(t, tab, Where{Typed: dir})
}

func TestOpen_Picture(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const odd = "evil\u202egnp.exe"
	for _, name := range []string{"cat.png", "dog.png", odd} {
		write(t, filepath.Join(dir, name), picture+name)
	}
	must(t, os.Symlink("cat.png", filepath.Join(dir, "link")))
	must(t, os.Symlink(dir, filepath.Join(dir, "self")))

	tab, _, f := opener(t, dir)
	cat := tab.Open(f.ID, find(t, f, "cat.png").ID, "open")
	if cat.Kind != "image" || cat.MIME != "image/png" || cat.Name != "cat.png" || string(cat.Data) != picture+"cat.png" || cat.Size != int64(len(cat.Data)) || cat.Problem.Code != "" {
		t.Fatalf("%+v", cat)
	}
	if len(cat.Key) != 32 || strings.Trim(cat.Key, "0123456789abcdef") != "" {
		t.Errorf("key %q", cat.Key)
	}
	key := func(tab *Tab, f Folder, name, shown string) string {
		t.Helper()
		o := tab.Open(f.ID, find(t, f, shown).ID, "open")
		if o.Kind != "image" || o.Name != shown {
			t.Errorf("%s: %+v", name, o)
		}
		return o.Key
	}
	if key(tab, f, "by a link", "link") != cat.Key {
		t.Error("a link to the file has another key")
	}
	through, p := tab.Go(Server, Where{Item: find(t, f, "self").ID, Folder: f.ID})
	if p.Code != "" || key(tab, through, "by a folder's link", "cat.png") != cat.Key {
		t.Errorf("by a link to its folder it has another key, or %+v", p)
	}
	f = goServer(t, tab, Where{Typed: dir})
	if key(tab, f, "another file", "dog.png") == cat.Key {
		t.Error("another file has the same key")
	}
	key(tab, f, "a name that turns the text around", `evil\u202Egnp.exe`)

	second, _, g := opener(t, dir)
	if key(second, g, "a second tab", "cat.png") != cat.Key {
		t.Error("in a second tab it has another key")
	}
	// The same connection, edited to lead elsewhere.
	other := startServer(t)
	other.remote.identity = "me@two:22"
	second.up(other.remote, nil)
	if o := second.Open(g.ID, find(t, g, "cat.png").ID, "open"); o.Problem.Reason != errGone.Error() || o.Data != nil {
		t.Errorf("a row of the server before: %+v", o)
	}
	if key(second, goServer(t, second, Where{Typed: dir}), "another server", "cat.png") == cat.Key {
		t.Error("on another server it has the same key")
	}
}

func TestOpen_Kinds(t *testing.T) {
	t.Parallel()
	jpg := jpegStart + jpegJFIF + jpegFrame(5, 3) + jpegScan + jpegEnd
	const drawing = `<svg xmlns="http://www.w3.org/2000/svg"></svg>`
	home := t.TempDir()
	write(t, filepath.Join(home, "target.md"), "# Hello")
	must(t, os.Symlink("target.md", filepath.Join(home, "a link.txt")))
	want := map[string]string{"a link.txt": "markdown"}
	for name, c := range map[string]struct{ data, kind string }{
		"a.png":             {picture, "image image/png"},
		"a.jpg":             {jpg, "image image/jpeg"},
		"a.gif":             {"GIF89a\x05\x00\x03\x00\x00\x00\x00;", "image image/gif"},
		"a.webp":            {decoded(t, webpLossy), "image image/webp"},
		"a.pdf":             {"%PDF-1.7\n\x00", "pdf application/pdf"},
		"a.md":              {"# Hello\r\n\n", "markdown text/markdown"}, // also what the editor can't keep
		"a.markdown":        {"# Hello", "markdown text/markdown"},
		"UPPER.MD":          {strings.Repeat("x", maxText+1), "markdown text/markdown"},
		"picture.txt":       {picture, "image image/png"},
		"picture.md":        {picture, "image image/png"},
		"drawing.svg":       {drawing, "text"},
		"entities.svg":      {`<!DOCTYPE svg [<!ENTITY a "&b;">]>` + drawing, "text"},
		"page.pdf":          {"<html><script>alert(1)</script></html>", "text"},
		"page.html":         {"<!DOCTYPE html><p>hi", "text"},
		"page.png":          {"<html></html>", "text"},
		"Markdown, unnamed": {"# Hello", "text"},
		"empty":             {"", "text"},
		"empty.png":         {"", "text"},
		"run.sh":            {"#!/bin/sh\nrm -rf /\n", "text"},
		"run.command":       {"#!/bin/sh\n", "text"},
	} {
		write(t, filepath.Join(home, name), c.data)
		want[name] = c.kind
	}
	tab, _, f := opener(t, home)
	for name, kind := range want {
		o := tab.Open(f.ID, find(t, f, name).ID, "open")
		kind, mime, ok := strings.Cut(kind, " ")
		if o.Problem.Code != "" || o.Kind != kind || ok && o.MIME != mime || o.Name != name || len(o.Key) != 32 {
			t.Errorf("%s: %+v", name, o)
		}
		data, err := os.ReadFile(filepath.Join(home, name))
		must(t, err)
		if o.Size != int64(len(data)) || kind != "text" && string(o.Data) != string(data) || kind == "text" && o.Data != nil {
			t.Errorf("%s: %d bytes of %d, data %v", name, o.Size, len(data), o.Data != nil)
		}
	}
}

func TestOpen_Refusals(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	type want struct {
		code string
		size int64
	}
	wants := map[string]want{"pipe": {"not_a_file", 0}, "link to the pipe": {"not_a_file", 0}, "folder": {"not_a_file", 0}, "closed": {"failed", 0}}
	must(t, syscall.Mkfifo(filepath.Join(home, "pipe"), 0o600))
	must(t, os.Symlink("pipe", filepath.Join(home, "link to the pipe")))
	must(t, os.Mkdir(filepath.Join(home, "folder"), 0o700))
	write(t, filepath.Join(home, "closed"), "x")
	must(t, os.Chmod(filepath.Join(home, "closed"), 0))
	text := strings.Repeat("0123456789abcde\n", maxText/16)
	for name, c := range map[string]struct {
		data string
		want want
	}{
		"text of 500,000 bytes": {text, want{"", maxText}},
		"a byte more":           {text + "x", want{"text_too_large", maxText + 1}},
		"a.svg":                 {"<svg>" + text + "</svg>", want{"text_too_large", maxText + 11}},
		"latin-1":               {"caf\xe9", want{"not_utf8", 4}},
		"broken.md":             {"caf\xe9", want{"not_utf8", 4}},
		"mixed":                 {"a\nb\r\n", want{"mixed_lines", 5}},
		"long":                  {strings.Repeat("x", maxLine+1), want{"long_line", maxLine + 1}},
		"zero.md":               {"plain\x00text", want{"not_viewable", 0}},
		"zero at the end":       {text[:firstPart] + "\x00", want{"not_viewable", firstPart + 1}},
		"huge.png":              {pngOf(20_000, 20_000), want{"too_many_pixels", 0}},
		"huge.txt":              {pngOf(20_000, 20_000), want{"too_many_pixels", 0}},
		"cut.png":               {picture[:20], want{"failed", 0}},
	} {
		write(t, filepath.Join(home, name), c.data)
		wants[name] = c.want
	}
	must(t, os.Truncate(filepath.Join(home, "zero.md"), 10))
	write(t, filepath.Join(home, "big"), "")
	must(t, os.Truncate(filepath.Join(home, "big"), maxOpen+1))
	wants["big"] = want{"too_large", maxOpen + 1}

	tab, srv, f := opener(t, home)
	for name, want := range wants {
		opened := false
		srv.hook(func(kind byte) verdict { opened = opened || kind == reqOpen; return pass })
		o := tab.Open(f.ID, find(t, f, name).ID, "open")
		srv.hook(nil)
		if o.Problem.Code != want.code || want.size != 0 && o.Size != want.size || want.code != "" && (o.Problem.Name != name || o.Data != nil || o.Kind != "") {
			t.Errorf("%s: %+v", name, o)
		}
		if (want.code == "not_a_file" || want.code == "too_large") && opened {
			t.Errorf("%s was opened on the server", name)
		}
		switch name {
		case "cut.png":
			if o.Problem.Reason != "its size in pixels can't be read" {
				t.Errorf("%s: %q", name, o.Problem.Reason)
			}
		case "closed":
			if o.Problem.Reason != "you don't have permission" {
				t.Errorf("%s: %q", name, o.Problem.Reason)
			}
		}
	}
}

func TestOpen_Pixels(t *testing.T) {
	t.Parallel()
	encoded := func(encode func(io.Writer, image.Image) error) string {
		var b strings.Builder
		must(t, encode(&b, image.NewPaletted(image.Rect(0, 0, 5, 3), color.Palette{color.Black, color.White})))
		return b.String()
	}
	baseline := encoded(func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) })
	animated := encoded(func(w io.Writer, m image.Image) error { return gif.Encode(w, m, nil) })
	bigCanvas := []byte(decoded(t, webpExtended))
	copy(bigCanvas[24:], "\xff\xff\xff\xff\xff\xff")
	bigFrame := []byte(decoded(t, webpExtended)) // in a small canvas
	at := strings.Index(string(bigFrame), "\x9d\x01\x2a")
	copy(bigFrame[at+3:], "\xff\x3f\xff\x3f")
	thumbnail := "\xff\xe1\x00\x11" + jpegStart + jpegFrame(9000, 9000)
	for name, c := range map[string]struct {
		mime, data string
		n          int64 // 0: it can't be told
	}{
		"PNG":                              {"png", encoded(png.Encode), 15},
		"PNG that says 20,000 x 20,000":    {"png", pngOf(20_000, 20_000), 400_000_000},
		"PNG with the largest size":        {"png", pngOf(1<<31-1, 1<<31-1), 0},
		"PNG of no size":                   {"png", pngOf(0, 5), 0},
		"PNG with a second header":         {"png", picture + pngOf(20_000, 20_000)[8:], 0},
		"PNG, cut":                         {"png", picture[:28], 0},
		"JPEG":                             {"jpeg", baseline, 15},
		"JPEG, progressive":                {"jpeg", decoded(t, progressive), 15},
		"JPEG that says 65,535 x 65,535":   {"jpeg", jpegStart + jpegFrame(65535, 65535) + jpegScan, 65535 * 65535},
		"JPEG with a thumbnail":            {"jpeg", jpegStart + thumbnail + jpegFrame(5, 3) + jpegScan + jpegEnd, 15},
		"JPEG with something behind it":    {"jpeg", baseline + jpegStart + jpegFrame(9000, 9000), 15},
		"JPEG with fill bytes and garbage": {"jpeg", jpegStart + "x\xff\xff" + jpegFrame(5, 3) + jpegScan, 15},
		"JPEG, cut in its scan":            {"jpeg", baseline[:len(baseline)-4], 15},
		"JPEG, cut in its header":          {"jpeg", jpegStart + jpegJFIF + jpegFrame(5, 3)[:7], 0},
		"JPEG without a scan":              {"jpeg", jpegStart + jpegFrame(5, 3) + jpegEnd + jpegFrame(9000, 9000), 0},
		"JPEG without a header":            {"jpeg", jpegStart + jpegScan + jpegEnd, 0},
		"JPEG, its height comes later":     {"jpeg", jpegStart + jpegFrame(5, 0) + jpegScan + "\xff\xdc\x00\x04\xff\xff", 0},
		"JPEG, its height comes again":     {"jpeg", jpegStart + jpegFrame(5, 3) + jpegScan + "\xff\xdc\x00\x04\xff\xff", 0},
		"JPEG with a part of no length":    {"jpeg", jpegStart + "\xff\xe1\x00\x01" + jpegFrame(5, 3) + jpegScan, 0},
		"JPEG with an unknown part":        {"jpeg", jpegStart + "\xff\x05\x00\x02" + jpegFrame(5, 3) + jpegScan, 0},
		"GIF":                              {"gif", animated, 15},
		"GIF with a huge screen":           {"gif", "GIF89a\xff\xff\xff\xff\x00\x00\x00;", 65535 * 65535},
		"GIF, cut":                         {"gif", animated[:9], 0},
		"WebP, lossy":                      {"webp", decoded(t, webpLossy), 15},
		"WebP, lossless":                   {"webp", decoded(t, webpLossless), 15},
		"WebP, extended":                   {"webp", decoded(t, webpExtended), 15},
		"WebP with a huge canvas":          {"webp", string(bigCanvas), 1 << 48},
		"WebP with a huge frame":           {"webp", string(bigFrame), 0x3FFF * 0x3FFF},
		"WebP, cut":                        {"webp", decoded(t, webpLossy)[:28], 0},
		"WebP, lossless, cut":              {"webp", decoded(t, webpLossless)[:24], 0},
		"WebP, extended, cut":              {"webp", decoded(t, webpExtended)[:28], 0},
		"WebP of nothing":                  {"webp", "RIFF\x04\x00\x00\x00WEBP", 0},
	} {
		n, ok := pixels("image/"+c.mime, []byte(c.data))
		if ok != (c.n > 0) || ok && n != c.n {
			t.Errorf("%s: %d, %v, want %d", name, n, ok, c.n)
		}
	}
	for cut := range len(baseline) { // whatever is missing
		_, _ = pixels("image/jpeg", []byte(baseline[:cut]))
		_, _ = pixels("image/webp", []byte(webpExtended[:min(cut, len(webpExtended))]))
	}
}

// WebKit draws the size of the last frame header (fact image-bomb), so the first one alone says nothing.
func TestOpen_TwoFrames(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	small, large := jpegFrame(16, 16), jpegFrame(20_000, 10_000)
	want := map[string]string{}
	for name, jfif := range map[string]string{"with JFIF": jpegJFIF, "without": ""} {
		for what, c := range map[string]struct{ data, code string }{
			"the larger one second":         {small + large + jpegScan, "failed"},
			"a little larger second":        {small + jpegFrame(16, 17) + jpegScan, "failed"},
			"the larger one after the scan": {small + jpegScan + large + jpegScan, "failed"},
			"the larger one first":          {large + small + jpegScan, "too_many_pixels"},
			"the same twice":                {small + small + jpegScan, ""},
		} {
			write(t, filepath.Join(home, what+" "+name), jpegStart+jfif+c.data+jpegEnd)
			want[what+" "+name] = c.code
		}
	}
	tab, _, f := opener(t, home)
	for name, code := range want {
		if o := tab.Open(f.ID, find(t, f, name).ID, "open"); o.Problem.Code != code || (o.Data != nil) != (code == "") {
			t.Errorf("%s: %q, %d bytes", name, o.Problem.Code, len(o.Data))
		}
	}
}

// A file that can't be shown isn't read to its end.
func TestOpen_EarlyNo(t *testing.T) {
	t.Parallel()
	most := new(atomic.Int64)
	l := zeros{liar{says: 15_000_000, has: 15_000_000}, most}
	tab := openTab(t, t.TempDir())
	connected(t, tab, func(conn io.ReadWriteCloser) {
		_ = sftp.NewRequestServer(conn, sftp.Handlers{FileGet: l, FilePut: l, FileCmd: l, FileList: l}).Serve()
	})
	f := goServer(t, tab, Where{Typed: "/"})
	if o := tab.Open(f.ID, find(t, f, "file").ID, "open"); o.Problem != named("not_viewable", "file") || o.Data != nil {
		t.Errorf("%+v", o.Problem)
	}
	if most.Load() > firstPart {
		t.Errorf("%d bytes were read", most.Load())
	}
}

type zeros struct {
	liar
	most *atomic.Int64
}

func (z zeros) Fileread(*sftp.Request) (io.ReaderAt, error) { return z, nil }
func (z zeros) ReadAt(p []byte, off int64) (int, error) {
	atLeast(z.most, off+int64(len(p)))
	return z.liar.ReadAt(p, off)
}

// atLeast raises n to v.
func atLeast(n *atomic.Int64, v int64) {
	for was := n.Load(); v > was && !n.CompareAndSwap(was, v); was = n.Load() {
	}
}

// toldTab is a tab with a record of what the page hears, whose clock the test has.
type toldTab struct {
	*Tab
	clock chan time.Time
	mu    sync.Mutex
	heard []*Opening
}

func newToldTab(t *testing.T, dir string) (*toldTab, *server, Folder) {
	t.Helper()
	tab, srv := &toldTab{clock: make(chan time.Time)}, startServer(t)
	tabs := newTabs(t)
	tabs.ticks = tab.clock
	tabs.EditsDir = filepath.Join(t.TempDir(), "edits")
	tabs.Emit = func(s State) {
		tab.mu.Lock()
		defer tab.mu.Unlock()
		tab.heard = append(tab.heard, s.Opening)
	}
	t.Cleanup(tabs.CloseAll)
	tab.Tab = tabs.Open(sshconn.Target{Host: "h"}, "id:c1", t.TempDir())
	tab.up(srv.remote, nil)
	return tab, srv, goServer(t, tab.Tab, Where{Typed: dir})
}

// openings is what the page heard of openings since the last call, without repeats.
func (t *toldTab) openings() (all []Opening) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, o := range t.heard {
		if o == nil {
			o = &Opening{}
		}
		if len(all) == 0 || all[len(all)-1] != *o {
			all = append(all, *o)
		}
	}
	t.heard = nil
	return all
}

func (s *server) waiting(t *testing.T, n int) {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.kept) >= n
	}, "no request was kept")
}

func TestOpen_Progress(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const odd = "evil\u202egnp.txt"
	for name, end := range map[string]string{odd: "", "bad.txt": "\xe9"} {
		write(t, filepath.Join(dir, name), strings.Repeat("a line\n", 20_000)+end) // five pieces
	}
	must(t, os.Symlink(odd, filepath.Join(dir, "link")))
	tab, srv, f := newToldTab(t, dir)
	for name, c := range map[string]struct{ shown, code string }{
		odd: {`evil\u202Egnp.txt`, ""}, "link": {"link", ""}, "bad.txt": {"bad.txt", "not_utf8"},
	} {
		tab.openings()
		size := int64(140_000 + len(map[string]string{"bad.txt": "x"}[name]))
		// The piece from 64 KB on waits, so what is before it has arrived.
		srv.hold(reqRead, "\x00\x00\x00\x00\x00\x01\x00\x00\x00\x00\x80\x00")
		got := make(chan Opened)
		go func() { got <- tab.Open(f.ID, find(t, f, c.shown).ID, "open") }()
		srv.waiting(t, 1)
		testutil.WaitFor(t, 10*time.Second, func() bool {
			tab.clock <- time.Now()
			o := tab.State().Opening
			return o != nil && o.Got == firstPart
		}, "no progress")
		srv.hold(0xFF, "")
		srv.release(t, "")
		o := <-got
		if o.Problem.Code != c.code {
			t.Errorf("%s: %+v", name, o.Problem)
		}
		if o.Edit != nil { // else the next name for it reads nothing
			tab.tabs.CloseEdit(o.Edit.ID, false)
		}
		heard := tab.openings()
		if heard[0] == (Opening{}) {
			heard = heard[1:]
		}
		if n := len(heard); n < 3 || heard[n-1] != (Opening{}) || heard[n-2].Got == 0 {
			t.Errorf("%s: heard %+v", name, heard)
		}
		last := int64(0)
		for i, h := range heard[:len(heard)-1] {
			if h.Name != c.shown || h.Got < last || h.Size != size && !(name == "link" && i == 0 && h.Size == 0) {
				t.Errorf("%s: heard %+v", name, h)
			}
			last = h.Got
		}
		if now := tab.State().Opening; now != nil {
			t.Errorf("%s: still %+v", name, now)
		}
	}
}

func TestOpen_Stop(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "cat.png"), picture)
	write(t, filepath.Join(dir, "notes.txt"), "hello")
	for how, c := range map[string]struct {
		stop func(tab *toldTab, srv *server, f Folder)
		want Problem
	}{
		"StopOpening": {func(tab *toldTab, _ *server, _ Folder) { tab.StopOpening() }, named("cancelled", "cat.png")},
		"another opening": {func(tab *toldTab, srv *server, f Folder) {
			srv.hold(0xFF, "")
			if o := tab.Open(f.ID, find(t, f, "notes.txt").ID, "open"); o.Kind != "text" {
				t.Errorf("the other one: %+v", o)
			}
		}, named("cancelled", "cat.png")},
		"closing the tab": {func(tab *toldTab, _ *server, _ Folder) { go tab.tabs.Close(tab.ID) }, named("cancelled", "cat.png")},
		"a lost link":     {func(_ *toldTab, srv *server, _ Folder) { srv.kill() }, failed(errLost, "cat.png")},
	} {
		t.Run(how, func(t *testing.T) {
			tab, srv, f := newToldTab(t, dir)
			srv.hold(reqRead, "")
			got := make(chan Opened)
			go func() { got <- tab.Open(f.ID, find(t, f, "cat.png").ID, "open") }()
			srv.waiting(t, 1)
			if o := tab.State().Opening; o == nil || o.Name != "cat.png" {
				t.Errorf("before: %+v", o)
			}
			stopped := make(chan struct{})
			go func() { c.stop(tab, srv, f); close(stopped) }()
			select {
			case o := <-got:
				if o.Problem != c.want || o.Data != nil || o.Kind != "" {
					t.Errorf("%+v", o)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("it still waits")
			}
			if how != "StopOpening" && how != "another opening" {
				return
			}
			<-stopped // else the opening below ends the other one
			testutil.WaitFor(t, 10*time.Second, func() bool { return tab.State().Opening == nil }, "still opening")
			tab.openings()
			srv.hold(0xFF, "")
			srv.release(t, "") // the old answer
			if o := tab.Open(f.ID, find(t, f, "notes.txt").ID, "open"); o.Kind != "text" {
				t.Errorf("afterwards: %+v", o)
			}
			for _, o := range tab.openings() {
				if o.Name == "cat.png" {
					t.Errorf("heard of the old one: %+v", o)
				}
			}
		})
	}
	tab, _, _ := newToldTab(t, dir)
	tab.StopOpening() // nothing is
	if heard := tab.openings(); slices.ContainsFunc(heard, func(o Opening) bool { return o != Opening{} }) {
		t.Errorf("%+v", heard)
	}
}

// A status OK in place of an answer ends the app where nobody looks out for it.
func TestOpen_OKForAnAnswer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "cat.png"), picture)
	must(t, os.Symlink("cat.png", filepath.Join(dir, "link")))
	for _, name := range []string{"cat.png", "link"} {
		for what, kind := range map[string]byte{"OPEN": 3, "READ": 5, "LSTAT": 7, "FSTAT": 8, "REALPATH": 16, "STAT": 17} {
			tab, srv, f := opener(t, dir)
			asked := false
			srv.hook(func(is byte) verdict {
				if is != kind {
					return pass
				}
				asked = true
				return okay
			})
			o := tab.Open(f.ID, find(t, f, name).ID, "open")
			srv.hook(nil)
			switch {
			case what == "STAT": // never asked for
				if asked || o.Problem.Code != "" {
					t.Errorf("%s, STAT: %v, %+v", name, asked, o.Problem)
				}
			case !asked || o.Problem.Code == "" || o.Data != nil:
				t.Errorf("%s, %s: asked %v, %+v", name, what, asked, o)
			}
		}
	}
}

// endless is a picture without an end. most is the furthest byte asked for.
type endless struct {
	liar
	most *atomic.Int64
}

func (e endless) Fileread(*sftp.Request) (io.ReaderAt, error) { return e, nil }
func (e endless) ReadAt(p []byte, off int64) (int, error) {
	atLeast(e.most, off+int64(len(p)))
	n, err := e.liar.ReadAt(p, off)
	if off == 0 {
		copy(p[:n], picture)
	}
	return n, err
}

func TestOpen_StopsAtTheLimit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		says, has int64
		opens     bool
	}{
		"says 10 bytes, sends without end": {10, 1 << 40, false},
		"says 21 MB":                       {21_000_000, 1 << 40, false},
		"one byte over":                    {maxOpen, maxOpen + 1, false},
		"just fits":                        {maxOpen, maxOpen, true},
		"says nothing of its size":         {0, 1000, true},
		"an absurd size":                   {-1, 1000, true},
	} {
		t.Run(name, func(t *testing.T) {
			most := new(atomic.Int64)
			l := endless{liar{says: c.says, has: c.has}, most}
			tab := openTab(t, t.TempDir())
			connected(t, tab, func(conn io.ReadWriteCloser) {
				_ = sftp.NewRequestServer(conn, sftp.Handlers{FileGet: l, FilePut: l, FileCmd: l, FileList: l}).Serve()
			})
			f := goServer(t, tab, Where{Typed: "/"})
			o := tab.Open(f.ID, find(t, f, "file").ID, "open")
			if most.Load() > maxOpen+1 {
				t.Errorf("asked for %d bytes", most.Load())
			}
			if c.opens {
				if o.Kind != "image" || o.Size != c.has || int64(len(o.Data)) != c.has {
					t.Errorf("%q, %d bytes, %+v", o.Kind, len(o.Data), o.Problem)
				}
			} else if o.Problem.Code != "too_large" || o.Data != nil || o.Kind != "" || o.Size <= maxOpen {
				t.Errorf("%q, %d of %d bytes, %+v", o.Kind, len(o.Data), o.Size, o.Problem)
			}
		})
	}
}

// A text whose size isn't the one its server says, as in /proc and /sys: a save compares the two, so it could never go up.
func TestOpen_SizeUntrue(t *testing.T) {
	t.Parallel()
	const has = "port 80\n"
	for says, readOnly := range map[int64]bool{0: true, 4096: true, int64(len(has)): false} {
		tab := openTab(t, t.TempDir())
		tab.tabs.EditsDir = filepath.Join(t.TempDir(), "edits")
		s := sipper{liar: liar{says: says}, text: has, most: func(int64) int { return pieceSize }}
		connected(t, tab, func(conn io.ReadWriteCloser) {
			_ = sftp.NewRequestServer(conn, sftp.Handlers{FileGet: s, FilePut: s, FileCmd: s, FileList: s}).Serve()
		})
		if o := openText(t, tab, goServer(t, tab, Where{Typed: "/"}), "file"); o.Text != has || o.Edit.ReadOnly != readOnly {
			t.Errorf("says %d: %q, %+v", says, o.Text, o.Edit)
		}
	}
}

func TestOpen_ClosingEndsIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "cat.png"), picture)
	tab, srv, f := opener(t, dir)
	srv.hold(reqRead, "") // the read hangs
	got := make(chan Opened)
	go func() { got <- tab.Open(f.ID, find(t, f, "cat.png").ID, "open") }()
	select {
	case o := <-got:
		t.Fatalf("it didn't wait: %+v", o)
	case <-time.After(100 * time.Millisecond):
	}
	go tab.tabs.Close(tab.ID)
	select {
	case o := <-got:
		if o.Problem.Code != "cancelled" || o.Data != nil {
			t.Errorf("%+v", o)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it still waits")
	}
}

// T-31-04: a file that is only shown is in the app's memory alone. That nothing which answers a browser or another
// Mac can reach this package is TestSFTP_NotInTheService, in the app's own package.
func TestOpen_NothingOnTheMac(t *testing.T) {
	home, temp, dir := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", temp)
	write(t, filepath.Join(dir, "cat.png"), picture)
	tab, _, f := opener(t, dir)
	places := []string{home, temp, dir, tab.mac.tilde, filepath.Dir(tab.tabs.File), filepath.Dir(tab.tabs.EditsDir)}
	files := func() (all []string) {
		for _, place := range places {
			must(t, filepath.WalkDir(place, func(path string, _ fs.DirEntry, err error) error {
				all = append(all, path)
				return err
			}))
		}
		return all
	}
	before := strings.Join(files(), "\n")
	if o := tab.Open(f.ID, find(t, f, "cat.png").ID, "open"); o.Kind != "image" {
		t.Fatalf("%+v", o)
	}
	if after := strings.Join(files(), "\n"); after != before {
		t.Errorf("before:\n%s\nafter:\n%s", before, after)
	}
}

// T-31-05: a page names a file by what it was shown, or not at all.
func TestOpen_IDsOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"cat.png", "gone.png", filepath.Join("folder", "inner.png")} {
		write(t, filepath.Join(dir, name), picture)
	}
	tab, srv, f := opener(t, dir)
	for i := range 20 { // so that its IDs are none of the server's
		write(t, filepath.Join(tab.mac.tilde, string(rune('a'+i))+".png"), picture)
	}
	mac := goTo(t, tab, Where{Typed: tab.mac.tilde})
	inner := goServer(t, tab, Where{Typed: filepath.Join(dir, "folder")})
	f = goServer(t, tab, Where{Typed: dir})
	must(t, os.Remove(filepath.Join(dir, "gone.png")))

	read := false
	srv.hook(func(kind byte) verdict {
		read = read || kind == 3 || kind == 5
		return pass
	})
	cat := find(t, f, "cat.png").ID
	for name, ids := range map[string][2]int{
		"of the left pane":    {f.ID, mac.Items[19].ID},
		"both of the left":    {mac.ID + 1000, mac.Items[19].ID},
		"of another folder":   {f.ID, find(t, inner, "inner.png").ID},
		"in the wrong folder": {inner.ID, cat},
		"a folder":            {f.ID, find(t, f, "folder").ID},
		"one that is gone":    {f.ID, find(t, f, "gone.png").ID},
		"none":                {0, 0},
		"negative":            {-1, -1},
	} {
		if o := tab.Open(ids[0], ids[1], "open"); o.Problem.Code == "" || o.Data != nil || o.Kind != "" {
			t.Errorf("%s: %+v", name, o)
		}
	}
	srv.hook(nil)
	if read {
		t.Error("something was read")
	}
	if o := tab.Open(f.ID, cat, "open"); o.Kind != "image" {
		t.Errorf("the right one: %+v", o)
	}
	if o := openTab(t, t.TempDir()).Open(1, 1, "open"); o.Problem.Reason != errLost.Error() {
		t.Errorf("without a link: %+v", o)
	}
}
