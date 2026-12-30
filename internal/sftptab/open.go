package sftptab

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path"
	"strings"

	"github.com/scottkw/portty/internal/previewfile"
)

// maxOpen is the largest file that is opened, in bytes.
const maxOpen = 20_000_000

// Opened is a file of the server for the page, or the problem with it.
type Opened struct {
	Kind string `json:"kind"` // image
	Name string `json:"name"` // as shown; a link's own
	MIME string `json:"mime"`
	// Key is the same for the same file of the same server, by whatever link or tab it is opened.
	Key     string  `json:"key"`
	Size    int64   `json:"size"`
	Data    []byte  `json:"data"`
	Problem Problem `json:"problem"` // also not_viewable, and too_large with Size
}

// Open reads a file of the server's pane into memory; it is never on this Mac's disk. A link
// gives the file it leads to. Closing the tab ends it with "cancelled".
func (t *Tab) Open(folder, item int) Opened {
	p, f := t.kept(Server, folder)
	if p == nil {
		return Opened{Problem: failed(errLost, "")}
	}
	if f == nil {
		return Opened{Problem: failed(errGone, "")}
	}
	it, ok := f.items[item]
	if !ok {
		return Opened{Problem: failed(errGone, "")}
	}
	done := make(chan Opened, 1) // a call can hang until the link ends
	go func() { done <- t.read(p.side.(remote), f.path, it.name) }()
	select {
	case <-t.ctx.Done():
		return Opened{Problem: named("cancelled", it.name)}
	case o := <-done:
		return o
	}
}

func (t *Tab) read(server remote, dir, name string) Opened {
	no := func(p Problem) Opened { return Opened{Problem: p} }
	in := serverPlace{remote: server, dir: dir}
	was, err := in.lstat(name)
	if err != nil {
		return no(failed(err, name))
	}
	if !was.replaceable() { // no file, and no link to one
		return no(named("not_viewable", name))
	}
	tooLarge := func(size int64) Opened { return Opened{Size: size, Problem: named("too_large", name)} }
	if was.size > maxOpen {
		return tooLarge(was.size)
	}
	at, as := in.follow(name, was)
	real, err := server.client.RealPath(at.(serverPlace).at(as)) // a folder above it can be a link too
	if err == nil && !path.IsAbs(real) {
		err = errAnswer
	}
	if err != nil {
		return no(failed(said(err), name))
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

	// What arrives counts, not the size it says: a file of /proc says 0, a liar anything.
	var data bytes.Buffer
	c := &counted{ctx: t.ctx, w: &data, size: maxOpen}
	switch _, err = file.WriteTo(c); {
	case errors.Is(c.err, errMoved):
		return tooLarge(max(was.size, maxOpen+1))
	case err != nil:
		return no(failed(said(err), name))
	}
	mime := previewfile.MIME(name, data.Bytes())
	if !strings.HasPrefix(mime, "image/") || mime == "image/svg+xml" { // an SVG can stop the whole window (fact image-bomb)
		return no(named("not_viewable", name))
	}
	key := sha256.Sum256([]byte(server.identity + "\x00" + real))
	o := Opened{Kind: "image", MIME: mime, Key: hex.EncodeToString(key[:16]), Size: int64(data.Len()), Data: data.Bytes()}
	o.Name, _ = shown(name)
	return o
}
