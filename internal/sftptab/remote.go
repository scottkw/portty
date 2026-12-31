package sftptab

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unicode"

	"github.com/pkg/sftp"
)

// remote is the server's side, over one SFTP connection. A call can hang for as
// long as the server likes, also in its write; the pane leaves it, and the end
// of the connection ends it.
type remote struct {
	client *sftp.Client
	made   *atomic.Pointer[made]
	user   string // who is signed in
	// identity says whose files on which server these are: user@host:port, all as ssh itself
	// evaluates them, so that another HostName behind an alias shows. Whatever outlives a
	// connection and stands for something on the server keeps it, and goes on only with the
	// same one. It doesn't show another jump host, or a name that leads to another machine now.
	identity string
}

// made is a file made here, as the server made it: it shows what the server withholds from new
// files, and which owner number is the signed-in user's. Each disk can withhold something else,
// as exFAT does, so the modes count for its own folder alone.
type made struct {
	dir  string
	info fs.FileInfo
}

// newRemote starts SFTP on conn, which leads to a server.
func newRemote(conn io.ReadWriteCloser) (remote, error) {
	conn = &answers{ReadWriteCloser: conn, most: maxListing, owed: map[uint32]string{}, taken: map[string]int64{}}
	client, err := sftp.NewClientPipe(conn, conn)
	return remote{client: client, made: new(atomic.Pointer[made])}, err
}

// spelled is a path with its accents in the form that the folders have: a server's disk can take
// two forms for the same name, and one folder must not go by two paths.
func (r remote) spelled(full string) string {
	dir := "/"
	for _, name := range steps(full) {
		if odd(name) {
			name = serverPlace{remote: r, dir: dir}.spelling(name)
		}
		dir = path.Join(dir, name)
	}
	return dir
}

// odd reports whether name has more than ASCII, so perhaps an accent.
func odd(name string) bool {
	return strings.ContainsFunc(name, func(r rune) bool { return r > unicode.MaxASCII })
}

// open opens a file for reading.
func (r remote) open(path string) (serverFile, error) {
	f, err := r.client.Open(path)
	return serverFile{f, false}, said(err)
}

// serverFile is an open file of the server, with its errors as the panes know them.
type serverFile struct {
	*sftp.File
	flushes bool
}

func (f serverFile) Stat() (fs.FileInfo, error) {
	info, err := f.File.Stat()
	return info, said(err)
}

func (f serverFile) Close() error { return said(f.File.Close()) }

// Copies read so many pieces of a file at once, each as long as every server can give it. The
// library has the same numbers.
const (
	piecesAhead = 64
	pieceSize   = 32 << 10
)

// WriteTo copies the file to w. The library's own way takes a read that gives less than was asked
// for as the end of its piece, but a server may answer so at any time.
func (f serverFile) WriteTo(w io.Writer) (written int64, err error) {
	var size int64
	if c, ok := w.(*counted); ok {
		size = c.size // it was asked for just now
	} else if info, err := f.Stat(); err == nil {
		size = info.Size()
	} else {
		return 0, err
	}
	type piece struct {
		b   []byte
		err error
	}
	stop := make(chan struct{})
	pieces := make(chan chan piece, piecesAhead)
	var asking sync.WaitGroup
	defer asking.Wait()
	defer close(stop)
	asking.Go(func() {
		defer close(pieces)
		for off, n := int64(0), int64(0); off <= max(0, size); off += n {
			// At the end a byte more, which must not be there. It is asked for on its own, or
			// each file would take a round trip more: a piece that isn't full is asked for again.
			n = max(1, min(pieceSize, size-off))
			b := make([]byte, n)
			got := make(chan piece, 1)
			select {
			case pieces <- got:
			case <-stop:
				return
			}
			asking.Go(func() {
				n, err := f.ReadAt(b, off) // asks again until b is full
				got <- piece{b[:n], err}
			})
		}
	})
	for got := range pieces {
		p := <-got
		n, err := w.Write(p.b)
		written += int64(n)
		if err == nil {
			err = p.err
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

// Sync puts the file on the server's disk, where the server offers that.
func (f serverFile) Sync() error {
	if !f.flushes {
		return nil
	}
	return said(f.File.Sync())
}

func (r remote) flushes() bool {
	version, ok := r.client.HasExtension("fsync@openssh.com")
	return ok && version == "1"
}

// home is where the server puts a new connection, as a full path whatever it says.
func (r remote) home() (string, error) {
	home, err := r.client.RealPath(".")
	return path.Clean("/" + home), said(err)
}

func (remote) join(dir, name string) string { return path.Join(dir, name) }
func (remote) parent(dir string) string     { return path.Dir(dir) }

func (r remote) stat(path string) (fs.FileInfo, error) {
	info, err := r.client.Stat(path)
	return info, said(err)
}

func (r remote) lstat(path string) (fs.FileInfo, error) {
	info, err := r.client.Lstat(path)
	return info, said(err)
}

func (r remote) readlink(path string) (string, error) {
	target, err := r.client.ReadLink(path)
	return target, said(err)
}

func (r remote) place(dir string) (place, error) { return serverPlace{remote: r, dir: dir}, nil }

// inside goes by the full paths. Where that isn't enough, such as with other capitals on
// a disk that ignores them, the server refuses the rename.
func (r remote) inside(dir, item string) (bool, error) {
	dir, err := r.client.RealPath(dir)
	if err == nil {
		item, err = r.client.RealPath(item)
	}
	return err == nil && (dir == item || strings.HasPrefix(dir, item+"/")), said(err)
}

// list reads the whole folder, which is all the library offers. One that takes more than maxListing is an error.
//
// shortcut: about half a KB of memory per item, read in pieces if folders of a
// million items turn up.
func (r remote) list(dir string) (items []fs.FileInfo, more bool, err error) {
	items, err = r.client.ReadDir(dir)
	if err != nil {
		return nil, false, said(err)
	}
	if more = len(items) > maxItems; more {
		items = items[:maxItems:maxItems]
	}
	return items, more, nil
}

var errLost = errors.New("the connection was lost")

// maxSaid is how many characters of a server's own words are shown.
const maxSaid = 200

// said is err as the panes know errors: missing and forbidden as on the Mac, a
// lost link, or the server's own words.
func said(err error) error {
	switch {
	case err == nil, errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrPermission):
		return err
	case errors.Is(err, sftp.ErrSSHFxConnectionLost),
		// What was sent last can find the pipe closed before the library knows.
		errors.Is(err, io.ErrClosedPipe), errors.Is(err, fs.ErrClosed), errors.Is(err, syscall.EPIPE):
		return errLost
	}
	text := err.Error()
	var status *sftp.StatusError
	if errors.As(err, &status) {
		switch status.Code {
		case noAnswer:
			return errAnswer
		case tooMany:
			return errTooMany
		}
		// The library keeps the words to itself: `sftp: "words" (code)`.
		if quoted, qerr := strconv.QuotedPrefix(strings.TrimPrefix(text, "sftp: ")); qerr == nil {
			if words, _ := strconv.Unquote(quoted); words != "" {
				text = words
			}
		}
	}
	return serverSaid(plain(text))
}

// serverSaid is an error only the server has words for.
type serverSaid string

func (s serverSaid) Error() string { return "the server said “" + string(s) + "”" }

// answered reports whether err is the server's own answer to a request. After any
// other error the request may have been carried out.
func answered(err error) bool {
	var status *sftp.StatusError
	return errors.As(err, &status) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission)
}

// plain is another's words for one line of Portty's own.
func plain(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control) {
			return -1
		}
		return r
	}, text)
	if words := []rune(text); len(words) > maxSaid {
		text = string(words[:maxSaid])
	}
	return text
}

// lastLine is the last thing ssh said, as the end of a sentence.
func lastLine(said string) string {
	said = strings.TrimSpace(said)
	return strings.TrimRight(plain(said[strings.LastIndexByte(said, '\n')+1:]), ". ")
}
