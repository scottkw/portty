package sftptab

// Phase 30 (SFTP-03, SFTP-05, SFTP-09, SFTP-10, SFTP-11): one file, both ways.
// The server is macOS's own sftp-server over a pipe that sees every packet, so a
// race or a cut happens exactly where a test wants it; one that lies is pkg/sftp's.
// Tests that set a package variable don't run in parallel.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"

	"github.com/scottkw/portty/internal/updater"
)

// Requests of SFTP version 3, as they are on the wire.
const (
	reqOpen   = 3
	reqClose  = 4
	reqWrite  = 6
	reqLstat  = 7
	reqFstat  = 8
	reqRemove = 13
	reqRename = 18
	reqExtend = 200 // the one-step swap, or a flush
)

// verdict is what the wire does with a request.
type verdict int

const (
	pass   verdict = iota
	sever          // the request never arrives, and the link is gone
	lose           // it is carried out; its answer and the link are gone
	refuse         // it is carried out; the answer is a failure
	deny           // it never arrives; the answer is a failure
	okay           // it never arrives; the answer is OK, and nothing else
)

// wire is a pipe to a server of the test.
type wire struct {
	server io.WriteCloser
	out    *io.PipeWriter

	mu      sync.Mutex
	on      func(kind byte) verdict  // for each request
	keep    func(packet []byte) bool // true: the request waits in kept
	kept    [][]byte
	told    func() // of a request that waits; nil for nobody
	pending []byte
	answers map[uint32]verdict
	dead    bool
}

func (w *wire) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = append(w.pending, p...)
	for len(w.pending) >= 4 {
		n := 4 + int(binary.BigEndian.Uint32(w.pending))
		if len(w.pending) < n {
			break
		}
		packet := w.pending[:n]
		w.pending = w.pending[n:]
		if w.keep != nil && w.keep(packet) {
			w.kept = append(w.kept, bytes.Clone(packet))
			if w.told != nil {
				w.told()
			}
			continue
		}
		v := pass
		if w.on != nil && !w.dead {
			v = w.on(packet[4])
		}
		if v == sever {
			w.cut()
		}
		if w.dead {
			return 0, io.ErrClosedPipe
		}
		id := binary.BigEndian.Uint32(packet[5:])
		if v == deny || v == okay {
			go func() { _, _ = w.out.Write(status(id, map[verdict]byte{deny: 4, okay: 0}[v])) }()
			continue
		}
		if v != pass {
			w.answers[id] = v
		}
		if _, err := w.server.Write(packet); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// hold keeps the requests of a kind that have text in them from the server.
func (w *wire) hold(kind byte, text string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.keep = func(packet []byte) bool { return packet[4] == kind && bytes.Contains(packet, []byte(text)) }
}

// release sends the kept requests that have text in them.
func (w *wire) release(t *testing.T, text string) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	was := len(w.kept)
	w.kept = slices.DeleteFunc(w.kept, func(packet []byte) bool {
		if !bytes.Contains(packet, []byte(text)) {
			return false
		}
		_, err := w.server.Write(packet)
		must(t, err)
		return true
	})
	if len(w.kept) == was {
		t.Errorf("no request with %q was kept", text)
	}
}

// cut ends the link. w.mu is held.
func (w *wire) cut() {
	w.dead = true
	_ = w.server.Close()
	_ = w.out.Close()
}

func (w *wire) Close() error { return w.server.Close() }

// pump carries the answers.
func (w *wire) pump(from io.Reader) {
	defer w.out.Close()
	for {
		head := make([]byte, 4)
		if _, err := io.ReadFull(from, head); err != nil {
			return
		}
		body := make([]byte, binary.BigEndian.Uint32(head))
		if _, err := io.ReadFull(from, body); err != nil {
			return
		}
		w.mu.Lock()
		id := binary.BigEndian.Uint32(body[1:])
		v := w.answers[id]
		delete(w.answers, id)
		if v == lose {
			w.cut()
		}
		w.mu.Unlock()
		switch v {
		case lose:
			return
		case refuse:
			head, body = nil, status(id, 4)
		}
		if _, err := w.out.Write(append(head, body...)); err != nil {
			return
		}
	}
}

// status is the answer to the request id with that code.
func status(id uint32, code byte) []byte {
	body := binary.BigEndian.AppendUint32([]byte{101}, id)
	body = append(body, 0, 0, 0, code, 0, 0, 0, 7)
	body = append(body, "Failure\x00\x00\x00\x00"...)
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...)
}

// server is an SFTP server of the test, and the client for it.
type server struct {
	remote
	*wire
	kill   func()               // ends it at once, and returns when it has ended
	signal func(syscall.Signal) // SIGSTOP freezes it
}

// hook calls on for every request from now on.
func (s *server) hook(on func(kind byte) verdict) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.on = on
}

// onRequest does v to the first request of a kind, after calling before.
func (s *server) onRequest(want byte, v verdict, before func()) {
	done := false
	s.hook(func(kind byte) verdict {
		if kind != want || done {
			return pass
		}
		done = true
		if before != nil {
			before()
		}
		return v
	})
}

func startServer(t *testing.T, args ...string) *server {
	t.Helper()
	cmd := exec.Command("/usr/libexec/sftp-server", append([]string{"-e"}, args...)...)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	s := &server{wire: &wire{server: in, out: w, answers: map[uint32]verdict{}}}
	ended := make(chan struct{})
	go func() {
		s.pump(out)
		_, _ = io.Copy(io.Discard, out)
		_ = cmd.Wait()
		close(ended)
	}()
	s.kill = func() {
		_ = cmd.Process.Kill()
		_ = r.Close()
		<-ended
	}
	t.Cleanup(s.kill)
	s.signal = func(sig syscall.Signal) { _ = cmd.Process.Signal(sig) }
	if s.remote, err = newRemote(struct {
		io.Reader
		io.WriteCloser
	}{r, s.wire}); err != nil {
		t.Fatal(err)
	}
	return s
}

// way is one direction, with a folder to copy from and one to copy to.
type way struct {
	up       bool
	from, to string
	srv      *server
	dst      place
}

func crossing(t *testing.T, up bool, args ...string) *way {
	t.Helper()
	w := &way{up: up, from: t.TempDir(), to: t.TempDir(), srv: startServer(t, args...)}
	if up {
		w.dst = serverPlace{remote: w.srv.remote, dir: w.to}
		return w
	}
	mac, err := openMacPlace(w.to)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mac.close)
	w.dst = mac
	return w
}

// both runs a test for up and for down.
func both(t *testing.T, run func(t *testing.T, w *way)) {
	t.Helper()
	t.Run("up", func(t *testing.T) { run(t, crossing(t, true)) })
	t.Run("down", func(t *testing.T) { run(t, crossing(t, false)) })
}

// put makes a file with exactly that mode.
func put(t *testing.T, path, text string, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func (w *way) open(t *testing.T, name string) source {
	t.Helper()
	full := filepath.Join(w.from, name)
	if w.up {
		f, err := os.Open(full)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	f, err := w.srv.open(full)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// copy copies "file" to name.
func (w *way) copy(t *testing.T, name string, was *seen, gap string) error {
	t.Helper()
	return writeFile(t.Context(), w.open(t, "file"), w.dst, name, was, gap, nil)
}

// look is what a question about name would show.
func (w *way) look(t *testing.T, name string) *seen {
	t.Helper()
	f, err := w.dst.lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	return &f
}

func (w *way) at(name string) string { return filepath.Join(w.to, name) }

// has checks that name has this content and mode, and that no copy is left.
func (w *way) has(t *testing.T, name, text string, mode fs.FileMode) {
	t.Helper()
	info, err := os.Lstat(w.at(name))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != mode {
		t.Errorf("%s has the mode %v, want %v", name, info.Mode(), mode)
	}
	if got := content(t, w.at(name)); got != text {
		t.Errorf("%s has %d bytes, want %d, or others", name, len(got), len(text))
	}
	w.clean(t)
}

// clean checks that no part file is there but the ones named.
func (w *way) clean(t *testing.T, but ...string) {
	t.Helper()
	if got := parts(t, w.to); !slices.Equal(got, but) {
		t.Errorf("part files %q, want %q", got, but)
	}
}

// parts are the part files anywhere below dir, by their paths in it.
func parts(t *testing.T, dir string) (all []string) {
	t.Helper()
	must(t, filepath.WalkDir(dir, func(at string, _ fs.DirEntry, err error) error {
		if strings.HasSuffix(at, ".portty-part") {
			name, _ := filepath.Rel(dir, at)
			all = append(all, name)
		}
		if errors.Is(err, fs.ErrPermission) || errors.Is(err, unix.ENAMETOOLONG) { // no test puts one there
			return nil
		}
		return err
	}))
	return all
}

// content reads a file whatever its mode.
func content(t *testing.T, path string) string {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o400 == 0 {
		t.Fatalf("%s can't be read: %v", path, info.Mode())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// snap is everything about an item that a transfer could change.
func snap(t *testing.T, path string) string {
	t.Helper()
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "nothing"
	}
	if err != nil {
		t.Fatal(err)
	}
	s := fmt.Sprint(info.Mode(), info.Size(), info.ModTime().UnixNano(), info.Sys().(*syscall.Stat_t).Ino)
	switch {
	case info.Mode().IsRegular():
		s += content(t, path)
	case info.Mode()&fs.ModeSymlink != 0:
		to, _ := os.Readlink(path)
		s += to
	}
	return s
}

// text is n bytes that repeat nowhere, so a piece in the wrong place shows.
func text(n int) string {
	b := make([]byte, n)
	r := rand.NewChaCha8([32]byte{})
	_, _ = r.Read(b)
	return string(b)
}

// long is more than one packet can carry.
var long = text(200 << 10)

func before(t *testing.T, f func()) {
	t.Helper()
	beforeCommit = f
	t.Cleanup(func() { beforeCommit = nil })
}

// The races.

func TestWrite_RaceNew(t *testing.T) {
	newcomers := map[string]func(t *testing.T, path string){
		"file":   func(t *testing.T, path string) { put(t, path, "theirs", 0o640) },
		"empty":  func(t *testing.T, path string) { put(t, path, "", 0o600) },
		"folder": func(t *testing.T, path string) { must(t, os.Mkdir(path, 0o750)) },
		"link":   func(t *testing.T, path string) { must(t, os.Symlink("nowhere", path)) },
	}
	try := func(t *testing.T, w *way, arrive func(func())) {
		t.Helper()
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		for kind, make := range newcomers {
			theirs := ""
			arrive(func() {
				if theirs == "" {
					make(t, w.at(kind))
					theirs = snap(t, w.at(kind))
				}
			})
			if err := w.copy(t, kind, nil, ""); !errors.Is(err, errExists) {
				t.Errorf("%s: %v", kind, err)
			}
			if now := snap(t, w.at(kind)); theirs == "" || now != theirs {
				t.Errorf("the %s was touched: %.80q, was %.80q", kind, now, theirs)
			}
			w.clean(t)
		}
	}
	both(t, func(t *testing.T, w *way) {
		try(t, w, func(f func()) { before(t, f) })
	})
	t.Run("up, right before the rename", func(t *testing.T) {
		w := crossing(t, true)
		try(t, w, func(f func()) { w.srv.onRequest(reqRename, pass, f) })
	})
	refusing := func(t *testing.T, f func()) {
		t.Helper()
		real := renameExcl
		renameExcl = func(int, string, int, string) error { f(); return unix.ENOTSUP }
		t.Cleanup(func() { renameExcl = real })
	}
	t.Run("down, without RENAME_EXCL", func(t *testing.T) {
		w := crossing(t, false)
		refusing(t, func() {})
		try(t, w, func(f func()) { before(t, f) })
		before(t, nil)
		if err := w.copy(t, "new", nil, ""); err != nil {
			t.Fatal(err)
		}
		w.has(t, "new", long, 0o644)
	})
	t.Run("down, without RENAME_EXCL, right before the claim", func(t *testing.T) {
		try(t, crossing(t, false), func(f func()) { refusing(t, f) })
	})
	t.Run("down, the claim goes when the rename fails", func(t *testing.T) {
		w := crossing(t, false)
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		refusing(t, func() { must(t, os.Remove(w.at(parts(t, w.to)[0]))) })
		if err := w.copy(t, "new", nil, ""); err == nil || errors.Is(err, errExists) {
			t.Errorf("%v", err)
		}
		if now := snap(t, w.at("new")); now != "nothing" {
			t.Errorf("the claim is still there: %s", now)
		}
	})
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestWrite_RaceReplace(t *testing.T) {
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	changes := map[string]func(t *testing.T, path string){
		"longer":  func(t *testing.T, path string) { put(t, path, "theirs, and longer", 0o644) },
		"rewrite": func(t *testing.T, path string) { put(t, path, "OLD", 0o644) }, // as long, but newer
		"chmod":   func(t *testing.T, path string) { must(t, os.Chmod(path, 0o600)) },
		"removed": func(t *testing.T, path string) { must(t, os.Remove(path)) },
		"folder":  func(t *testing.T, path string) { must(t, os.Remove(path)); must(t, os.Mkdir(path, 0o755)) },
		"link":    func(t *testing.T, path string) { must(t, os.Remove(path)); must(t, os.Symlink("other", path)) },
	}
	try := func(t *testing.T, w *way, gap string) {
		t.Helper()
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		put(t, w.at("other"), "other", 0o644)
		for name, change := range changes {
			put(t, w.at(name), "old", 0o644)
			must(t, os.Chtimes(w.at(name), old, old))
			was, theirs := w.look(t, name), ""
			before(t, func() {
				change(t, w.at(name))
				theirs = snap(t, w.at(name))
			})
			if err := w.copy(t, name, was, gap); !errors.Is(err, errChanged) {
				t.Errorf("%s: %v", name, err)
			}
			if now := snap(t, w.at(name)); theirs == "" || now != theirs {
				t.Errorf("%s was touched: %.80q, was %.80q", name, now, theirs)
			}
			if got := content(t, w.at("other")); got != "other" {
				t.Errorf("%s: the other file has %.80q", name, got)
			}
			w.clean(t)
		}
	}
	both(t, func(t *testing.T, w *way) { try(t, w, "") })
	t.Run("up, without the swap", func(t *testing.T) {
		try(t, crossing(t, true, "-P", "posix-rename"), partName("x"))
	})
	t.Run("up, the link leads elsewhere", func(t *testing.T) {
		w := crossing(t, true)
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		put(t, w.at("one"), "same", 0o644)
		put(t, w.at("two"), "same", 0o644)
		must(t, os.Symlink("one", w.at("link")))
		was := w.look(t, "link")
		before(t, func() { must(t, os.Remove(w.at("link"))); must(t, os.Symlink("two", w.at("link"))) })
		if err := w.copy(t, "link", was, ""); !errors.Is(err, errChanged) {
			t.Error(err)
		}
		if content(t, w.at("one")) != "same" || content(t, w.at("two")) != "same" {
			t.Error("a file was changed")
		}
		w.clean(t)
	})
	// What can't be replaced isn't, also when it is what was shown.
	both(t, func(t *testing.T, w *way) {
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		must(t, os.Mkdir(w.at("folder"), 0o755))
		must(t, os.Symlink("folder", w.at("link")))
		must(t, os.Symlink("nowhere", w.at("broken")))
		for _, name := range []string{"folder", "link", "broken"} {
			theirs := snap(t, w.at(name))
			if err := w.copy(t, name, w.look(t, name), partName(name)); !errors.Is(err, errChanged) {
				t.Errorf("%s: %v", name, err)
			}
			if now := snap(t, w.at(name)); now != theirs {
				t.Errorf("%s was touched", name)
			}
		}
		w.clean(t)
	})
}

// linkless makes s a server whose disk has no hard links, such as exFAT: it refuses each plain
// rename. on is called for every request after the first of these, with its number from 0.
func linkless(s *server, on func(n int, kind byte) verdict) {
	n := -1
	s.hook(func(kind byte) verdict {
		switch {
		case kind == reqRename:
			n = max(n, 0)
			return deny
		case n < 0 || on == nil:
			return pass
		}
		n++
		return on(n-1, kind)
	})
}

// afterRefusal are the requests that give a name on such a disk.
var afterRefusal = []byte{reqLstat, reqLstat, reqOpen, reqClose, reqLstat, reqExtend}

func TestWrite_NoHardLinks(t *testing.T) {
	t.Parallel()
	const refusal = "the server said “Failure”"
	start := func(t *testing.T, args ...string) *way {
		t.Helper()
		t.Parallel()
		w := crossing(t, true, args...)
		put(t, filepath.Join(w.from, "file"), long, 0o640)
		return w
	}
	t.Run("new", func(t *testing.T) {
		w := start(t)
		var sent []byte
		linkless(w.srv, func(_ int, kind byte) verdict { sent = append(sent, kind); return pass })
		if err := w.copy(t, "new", nil, ""); err != nil {
			t.Fatal(err)
		}
		w.srv.hook(nil)
		w.has(t, "new", long, 0o640)
		if !bytes.Equal(sent, afterRefusal) {
			t.Errorf("sent %v, want %v", sent, afterRefusal)
		}
	})
	// Whatever turns up at any instant before the swap stays as it is.
	for at := range afterRefusal[:len(afterRefusal)-1] {
		t.Run(fmt.Sprint("something comes before request ", at), func(t *testing.T) {
			w := start(t)
			for kind, make := range map[string]func(string){
				"file":   func(path string) { put(t, path, "theirs", 0o640) },
				"folder": func(path string) { must(t, os.Mkdir(path, 0o750)) },
				"link":   func(path string) { must(t, os.Symlink("nowhere", path)) },
			} {
				theirs := ""
				linkless(w.srv, func(n int, _ byte) verdict {
					if n == at {
						_ = os.Remove(w.at(kind)) // the claim, once it is there
						make(w.at(kind))
						theirs = snap(t, w.at(kind))
					}
					return pass
				})
				if err := w.copy(t, kind, nil, ""); !errors.Is(err, errExists) {
					t.Errorf("%s: %v", kind, err)
				}
				w.srv.hook(nil)
				if now := snap(t, w.at(kind)); theirs == "" || now != theirs {
					t.Errorf("the %s was touched: %.80q, was %.80q", kind, now, theirs)
				}
				w.clean(t)
			}
		})
	}
	// What the server refuses is as if nothing had been tried.
	for name, c := range map[string]struct {
		args   []string
		deny   int // the request that is refused
		sent   int
		reason string
	}{
		"no swap in one step":     {[]string{"-P", "posix-rename"}, -1, 2, refusal}, // the look, and the part goes
		"no new empty file":       {nil, 2, 5, refusal},
		"the swap is refused":     {nil, 5, 9, refusal},
		"it isn't about the disk": {[]string{"-P", "rename"}, -1, 0, "you don't have permission"},
	} {
		t.Run(name, func(t *testing.T) {
			w := start(t, c.args...)
			sent := 0
			on := func(n int, _ byte) verdict {
				if sent++; n == c.deny {
					return deny
				}
				return pass
			}
			if linkless(w.srv, on); strings.HasPrefix(name, "it isn't") {
				w.srv.hook(func(kind byte) verdict {
					if kind == reqExtend {
						t.Error("it swapped")
					}
					return pass
				})
			}
			err := w.copy(t, "new", nil, "")
			w.srv.hook(nil)
			var left leftError
			if err == nil || reason(err) != c.reason || errors.As(err, &left) {
				t.Errorf("%v, want %q", err, c.reason)
			}
			if sent != c.sent {
				t.Errorf("%d requests, want %d", sent, c.sent)
			}
			if items, _ := os.ReadDir(w.to); len(items) != 0 {
				t.Errorf("left %v", items)
			}
		})
	}
	// Wherever the link breaks, the whole new file has its name or the part's, which the error says.
	for at, kind := range afterRefusal {
		for how, v := range map[string]verdict{"never arrives": sever, "isn't answered": lose} {
			t.Run(fmt.Sprintf("request %d %s", at, how), func(t *testing.T) {
				w := start(t)
				linkless(w.srv, func(n int, _ byte) verdict {
					if n == at {
						return v
					}
					return pass
				})
				err := w.copy(t, "new", nil, "")
				w.srv.kill() // what it had been sent is done
				var left leftError
				if !errors.Is(err, errLost) || !errors.As(err, &left) || left.whole {
					t.Fatalf("%+v: %v", left, err)
				}
				want, others := "nothing", []string{left.part}
				switch claimed := at > 2 || at == 2 && v == lose; {
				case kind == reqExtend && v == lose:
					want, others = long, nil
				case claimed:
					want = ""
				}
				now := "nothing"
				if snap(t, w.at("new")) != "nothing" {
					now = content(t, w.at("new"))
				}
				if now != want {
					t.Errorf("the name has %.40q, want %.40q", now, want)
				}
				if w.clean(t, others...); others != nil && content(t, w.at(left.part)) != long {
					t.Error("the part isn't whole")
				}
			})
		}
	}
}

// The cuts.

func TestWrite_CutInTheGap(t *testing.T) {
	for name, c := range map[string]struct {
		args   []string
		wire   func(s *server)
		old    bool // the old file is still there
		done   bool // the new one has its real name
		reason string
	}{
		"a, the answer to the remove is lost": {
			wire: func(s *server) { s.onRequest(reqRemove, lose, nil) }, reason: "the connection was lost",
		},
		"b, the remove never arrives": {
			wire: func(s *server) { s.onRequest(reqRemove, sever, nil) }, old: true, reason: "the connection was lost",
		},
		"c, cut after the answer": {
			wire: func(s *server) {
				gone := false
				s.hook(func(kind byte) verdict {
					if gone {
						return sever
					}
					gone = kind == reqRemove
					return pass
				})
			}, reason: "the connection was lost",
		},
		"d, the remove is refused": {
			args: []string{"-P", "posix-rename,remove"}, old: true, reason: "you don't have permission",
		},
		"e, the answer to the rename is lost": {
			wire: func(s *server) { s.onRequest(reqRename, lose, nil) }, done: true, reason: "the connection was lost",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := c.args
			if args == nil {
				args = []string{"-P", "posix-rename"}
			}
			w := crossing(t, true, args...)
			put(t, filepath.Join(w.from, "file"), long, 0o644)
			put(t, w.at("name"), "old", 0o640)
			was, gap := w.look(t, "name"), partName("name")
			if c.wire != nil {
				c.wire(w.srv)
			}
			err := w.copy(t, "name", was, gap)
			var left leftError
			if !errors.As(err, &left) || !left.whole || left.part != gap || left.unsure != c.done || reason(err) != c.reason {
				t.Fatalf("%+v: %v", left, err)
			}
			w.srv.kill() // what it had been sent is done
			at, others := w.at(gap), []string{gap}
			if c.done {
				at, others = w.at("name"), nil
			}
			if got := content(t, at); got != long {
				t.Errorf("the new file has %d bytes, want %d", len(got), len(long))
			}
			w.clean(t, others...)
			if !c.done {
				want := "nothing"
				if c.old {
					want = "old"
				}
				now := "nothing"
				if snap(t, w.at("name")) != "nothing" {
					now = content(t, w.at("name"))
				}
				if now != want {
					t.Errorf("the name has %.40q, want %q", now, want)
				}
			}
		})
	}
}

func TestWrite_CancelAndCut(t *testing.T) {
	try := func(t *testing.T, w *way, kill, replace bool, at string) {
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		old := "nothing"
		var was *seen
		if replace {
			put(t, w.at("name"), "old", 0o644)
			old, was = snap(t, w.at("name")), w.look(t, "name")
		}
		src := w.open(t, "file")
		ctx, cancel := context.WithCancel(t.Context())
		stop := sync.OnceFunc(func() {
			if kill {
				w.srv.kill()
			} else {
				cancel()
			}
		})
		defer cancel()
		before(t, stop)
		if at == "start" {
			stop()
		}
		err := writeFile(ctx, src, w.dst, "name", was, "", func(n int64) {
			if at == "middle" || at == "last byte" && n == int64(len(long)) {
				stop()
			}
		})
		if kill && at == "commit" && !w.up { // everything had arrived, and the Mac needs no server
			if err != nil {
				t.Error(err)
			}
			w.has(t, "name", long, 0o644)
			return
		}
		if now := snap(t, w.at("name")); now != old {
			t.Errorf("the name has %.40q, before %.40q", now, old)
		}
		if !kill {
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%v", err)
			}
			w.clean(t)
			if _, err := w.srv.lstat(w.from); err != nil {
				t.Errorf("the link: %v", err)
			}
			return
		}
		if !errors.Is(err, errLost) {
			t.Errorf("%v", err)
		}
		var left leftError
		if errors.As(err, &left) && (left.whole || left.unsure || !w.up) {
			t.Errorf("%+v", left)
		}
		for _, part := range parts(t, w.to) {
			if part != left.part {
				t.Errorf("%s is left, and the error names %q", part, left.part)
			}
		}
	}
	for _, kill := range []bool{false, true} {
		for _, replace := range []bool{false, true} {
			for _, at := range []string{"start", "middle", "last byte", "commit"} {
				t.Run(fmt.Sprintf("kill %v, replace %v, %s", kill, replace, at), func(t *testing.T) {
					both(t, func(t *testing.T, w *way) { try(t, w, kill, replace, at) })
				})
			}
		}
	}
}

func TestWrite_NoSwapServer(t *testing.T) {
	setUp := func(t *testing.T, args string) (*way, *seen) {
		w := crossing(t, true, "-P", args)
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		put(t, w.at("name"), "old", 0o600)
		return w, w.look(t, "name")
	}
	t.Run("not agreed to", func(t *testing.T) {
		t.Parallel()
		w, was := setUp(t, "posix-rename")
		old := snap(t, w.at("name"))
		if err := writeFile(t.Context(), w.open(t, "file"), w.dst, "name", was, "", func(int64) { t.Error("copied") }); !errors.Is(err, errNoSwap) {
			t.Error(err)
		}
		if w.dst.swaps() || snap(t, w.at("name")) != old {
			t.Error("the old file was touched")
		}
		w.clean(t)
	})
	t.Run("agreed to", func(t *testing.T) {
		t.Parallel()
		w, was := setUp(t, "posix-rename")
		if err := w.copy(t, "name", was, partName("name")); err != nil {
			t.Error(err)
		}
		w.has(t, "name", long, 0o600)
	})
	t.Run("the rename is refused", func(t *testing.T) {
		t.Parallel()
		w, was := setUp(t, "posix-rename,rename")
		gap := partName("name")
		err := w.copy(t, "name", was, gap)
		var left leftError
		if !errors.As(err, &left) || !left.whole || left.unsure || left.part != gap || reason(err) != "you don't have permission" {
			t.Errorf("%+v: %v", left, err)
		}
		if snap(t, w.at("name")) != "nothing" || content(t, w.at(gap)) != long {
			t.Error("the whole new file isn't there")
		}
	})
	t.Run("the name is taken in the gap", func(t *testing.T) {
		t.Parallel()
		w, was := setUp(t, "posix-rename")
		gap := partName("name")
		w.srv.onRequest(reqRename, pass, func() { put(t, w.at("name"), "theirs", 0o644) })
		err := w.copy(t, "name", was, gap)
		var left leftError
		if !errors.As(err, &left) || !left.whole || left.unsure || errors.Is(err, errExists) {
			t.Errorf("%+v: %v", left, err)
		}
		if content(t, w.at("name")) != "theirs" || content(t, w.at(gap)) != long {
			t.Error("a file is gone")
		}
	})
}

// One file without anything in the way.

func TestWrite_New(t *testing.T) {
	real := macUmask
	t.Cleanup(func() { macUmask = real })
	for _, umask := range []fs.FileMode{0o022, 0o077} {
		for _, up := range []bool{true, false} {
			t.Run(fmt.Sprintf("up %v, umask %o", up, umask), func(t *testing.T) {
				macUmask = umask
				w := crossing(t, up, "-u", fmt.Sprintf("%o", umask))
				for i, mode := range []fs.FileMode{0o644, 0o755, 0o600, 0o755 | fs.ModeSetuid, 0o775 | fs.ModeSetgid} {
					name := fmt.Sprint("new", i)
					body := []string{long, "short", "", long, "x"}[i]
					put(t, filepath.Join(w.from, name), body, mode)
					last := int64(0)
					if err := writeFile(t.Context(), w.open(t, name), w.dst, name, nil, "", func(n int64) { last = n }); err != nil {
						t.Fatal(err)
					}
					w.has(t, name, body, mode.Perm()&^umask)
					if last != int64(len(body)) {
						t.Errorf("progress ended at %d of %d", last, len(body))
					}
				}
			})
		}
	}
}

// Each disk of a server has its own idea of modes: exFAT gives all files 0700. What one gave
// says nothing about the next.
func TestWrite_ModesOfEachDisk(t *testing.T) {
	t.Parallel()
	w := crossing(t, true)
	put(t, filepath.Join(w.from, "file"), "x", 0o664)
	must(t, os.Mkdir(w.at("exfat"), 0o755))
	exfat, err := w.dst.sub("exfat")
	must(t, err)
	// Such a disk: a new file there has these modes when the server is asked about it.
	w.srv.hook(func(kind byte) verdict {
		if kind == reqFstat {
			items, _ := os.ReadDir(w.at("exfat"))
			for _, i := range items {
				must(t, os.Chmod(filepath.Join(w.at("exfat"), i.Name()), 0o700))
			}
		}
		return pass
	})
	for i, c := range []struct {
		dst  place
		dir  string
		want fs.FileMode
	}{{exfat, "exfat", 0o600}, {w.dst, "", 0o644}, {exfat, "exfat", 0o600}, {w.dst, "", 0o644}} {
		name := fmt.Sprint("copy", i)
		must(t, writeFile(t.Context(), w.open(t, "file"), c.dst, name, nil, "", nil))
		if info, err := os.Lstat(filepath.Join(w.to, c.dir, name)); err != nil || info.Mode() != c.want {
			t.Errorf("%s in %q has %v, %v; want %v", name, c.dir, info.Mode(), err, c.want)
		}
	}
}

func TestWrite_ReadOnly(t *testing.T) {
	t.Parallel()
	both(t, func(t *testing.T, w *way) {
		for _, mode := range []fs.FileMode{0o444, 0o400} {
			name := fmt.Sprintf("%o", mode)
			_ = os.Remove(filepath.Join(w.from, "file"))
			put(t, filepath.Join(w.from, "file"), long, mode)
			if err := w.copy(t, name, nil, ""); err != nil {
				t.Fatal(err)
			}
			w.has(t, name, long, mode)
			w.marked(t, name)
			put(t, w.at(name+" old"), "old", mode)
			if err := w.copy(t, name+" old", w.look(t, name+" old"), ""); err != nil {
				t.Fatal(err)
			}
			w.has(t, name+" old", long, mode)
			w.marked(t, name+" old")
		}
	})
}

// marked checks that a download has the mark and an upload has none.
func (w *way) marked(t *testing.T, name string) {
	t.Helper()
	b := make([]byte, 200)
	n, err := unix.Getxattr(w.at(name), updater.QuarantineAttr, b)
	if w.up {
		if !errors.Is(err, unix.ENOATTR) {
			t.Errorf("%s: %q, %v", name, b[:max(0, n)], err)
		}
		return
	}
	if err != nil || !strings.HasPrefix(string(b[:n]), "0081;") || !strings.HasSuffix(string(b[:n]), ";Portty;") {
		t.Errorf("%s: %q, %v", name, b[:max(0, n)], err)
	}
}

func TestWrite_Replace(t *testing.T) {
	t.Parallel()
	both(t, func(t *testing.T, w *way) {
		put(t, filepath.Join(w.from, "file"), long, 0o600)
		put(t, w.at("name"), "old", 0o755|fs.ModeSetuid)
		reader, err := os.Open(w.at("name"))
		must(t, err)
		defer reader.Close()
		was := w.look(t, "name")
		if was.kind != "file" || was.size != 3 || was.mode != 0o755|fs.ModeSetuid || !was.replaceable() {
			t.Errorf("found %+v", was)
		}
		if err := w.copy(t, "name", was, ""); err != nil {
			t.Fatal(err)
		}
		w.has(t, "name", long, 0o755)
		w.marked(t, "name")
		if b, err := io.ReadAll(reader); err != nil || string(b) != "old" {
			t.Errorf("a reader of the old file gets %.40q, %v", b, err)
		}
	})
}

// hookedPlace is a place whose files and errors a test can change.
type hookedPlace struct {
	place
	create_ func(p place, name string) (partFile, error) // nil, nil: the real one
	wrap    func(partFile) partFile
	left    int64 // bytes free, -1 for the real number
}

func (h hookedPlace) create(name string, mode fs.FileMode, exact bool) (partFile, error) {
	if h.create_ != nil {
		if f, err := h.create_(h.place, name); f != nil || err != nil {
			return f, err
		}
	}
	f, err := h.place.create(name, mode, exact)
	if h.wrap != nil && err == nil {
		f = h.wrap(f)
	}
	return f, err
}

func (h hookedPlace) follow(name string, was seen) (place, string) {
	h.place, name = h.place.follow(name, was)
	return h, name
}

func (h hookedPlace) free() (int64, error) {
	if h.left < 0 {
		return h.place.free()
	}
	return h.left, nil
}

type badFile struct {
	partFile
	write, sync, close error
}

func (b badFile) Write(p []byte) (int, error) {
	if b.write != nil {
		return 0, b.write
	}
	return b.partFile.Write(p)
}

func (b badFile) Sync() error {
	if b.sync != nil {
		return b.sync
	}
	return b.partFile.Sync()
}

func (b badFile) Close() error {
	if err := b.partFile.Close(); err != nil || b.close == nil {
		return err
	}
	return b.close
}

func TestWrite_CloseFails(t *testing.T) {
	t.Parallel()
	try := func(t *testing.T, w *way, fail func(), want string) {
		t.Helper()
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		put(t, w.at("old"), "old", 0o644)
		old := snap(t, w.at("old"))
		for name, was := range map[string]*seen{"new": nil, "old": w.look(t, "old")} {
			if fail != nil {
				fail()
			}
			if err := w.copy(t, name, was, ""); err == nil || reason(err) != want {
				t.Errorf("%s: %v", name, err)
			}
		}
		if snap(t, w.at("new")) != "nothing" || snap(t, w.at("old")) != old {
			t.Error("something was committed")
		}
		w.clean(t)
	}
	t.Run("up", func(t *testing.T) {
		w := crossing(t, true)
		try(t, w, func() { w.srv.onRequest(reqClose, refuse, nil) }, "the server said “Failure”")
	})
	t.Run("up, on a full disk", func(t *testing.T) {
		w := crossing(t, true)
		w.dst = hookedPlace{place: w.dst}
		try(t, w, func() { w.srv.onRequest(reqClose, refuse, nil) }, "the disk is full")
	})
	for name, c := range map[string]struct {
		bad  badFile
		want string
	}{
		"close": {badFile{close: &fs.PathError{Op: "close", Path: "x", Err: syscall.EDQUOT}}, "the disk is full"},
		"write": {badFile{write: &fs.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}}, "the disk is full"},
		"other": {badFile{close: &fs.PathError{Op: "close", Path: "x", Err: syscall.EIO}}, "input/output error"},
	} {
		t.Run("down, "+name, func(t *testing.T) {
			w := crossing(t, false)
			w.dst = hookedPlace{place: w.dst, left: -1, wrap: func(f partFile) partFile { c.bad.partFile = f; return c.bad }}
			try(t, w, nil, c.want)
		})
	}
	t.Run("down, the old file can't be flushed over", func(t *testing.T) {
		w := crossing(t, false)
		w.dst = hookedPlace{place: w.dst, left: -1, wrap: func(f partFile) partFile { return badFile{partFile: f, sync: syscall.EIO} }}
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		put(t, w.at("old"), "old", 0o644)
		if err := w.copy(t, "old", w.look(t, "old"), ""); !errors.Is(err, syscall.EIO) {
			t.Error(err)
		}
		w.has(t, "old", "old", 0o644)
	})
}

func TestWrite_Links(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"-P", "posix-rename"}} {
		t.Run(fmt.Sprint("up ", args), func(t *testing.T) {
			w := crossing(t, true, args...)
			put(t, filepath.Join(w.from, "file"), long, 0o644)
			must(t, os.Mkdir(w.at("sub"), 0o755))
			put(t, w.at("sub/real"), "old", 0o640)
			must(t, os.Symlink("sub/real", w.at("near")))
			must(t, os.Symlink("near", w.at("link")))
			was := w.look(t, "link")
			real, err := filepath.EvalSymlinks(w.at("sub/real"))
			must(t, err)
			if was.kind != "link" || was.link != "near" || was.file != real || was.size != 3 || was.mode != 0o640 || !was.replaceable() {
				t.Errorf("found %+v", was)
			}
			gap := ""
			if args != nil {
				gap = partName("real")
			}
			if err := w.copy(t, "link", was, gap); err != nil {
				t.Fatal(err)
			}
			if to, err := os.Readlink(w.at("link")); err != nil || to != "near" {
				t.Errorf("the link leads to %q, %v", to, err)
			}
			w.has(t, "sub/real", long, 0o640)
			if left := parts(t, w.at("sub")); left != nil {
				t.Errorf("left %q", left)
			}
		})
	}
	t.Run("down", func(t *testing.T) {
		w := crossing(t, false)
		put(t, filepath.Join(w.from, "file"), long, 0o640)
		elsewhere := filepath.Join(t.TempDir(), "real")
		put(t, elsewhere, "old", 0o644)
		target := snap(t, elsewhere)
		must(t, os.Symlink(elsewhere, w.at("link")))
		was := w.look(t, "link")
		if was.kind != "link" || was.link != elsewhere || was.size != 3 || !was.replaceable() {
			t.Errorf("found %+v", was)
		}
		if err := w.copy(t, "link", was, ""); err != nil {
			t.Fatal(err)
		}
		w.has(t, "link", long, 0o640&^macUmask)
		if snap(t, elsewhere) != target {
			t.Error("the file the link led to was touched")
		}
	})
}

func TestWrite_SameNameOtherCase(t *testing.T) {
	t.Parallel()
	const composed, decomposed = "caf\u00e9.txt", "cafe\u0301.txt"
	both(t, func(t *testing.T, w *way) {
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		for there, name := range map[string]string{"README": "Readme", composed: decomposed} {
			put(t, w.at(there), "old", 0o644)
			if err := w.copy(t, name, nil, ""); !errors.Is(err, errExists) {
				t.Errorf("%q over %q: %v", name, there, err)
			}
			if got := content(t, w.at(there)); got != "old" {
				t.Errorf("%q was changed", there)
			}
			if got := w.dst.spelling(name); got != there {
				t.Errorf("%q is spelled %q, want %q", name, got, there)
			}
			if got := w.dst.spelling(there); got != there {
				t.Errorf("%q is spelled %q", there, got)
			}
			if err := w.copy(t, name, w.look(t, name), ""); err != nil {
				t.Errorf("%q instead of %q: %v", name, there, err)
			}
			w.has(t, name, long, 0o644)
		}
		if items, err := os.ReadDir(w.to); err != nil || len(items) != 2 {
			t.Errorf("%v, %v", items, err)
		}
		if got := w.dst.spelling("not there"); got != "not there" {
			t.Errorf("%q", got)
		}
	})
}

// Sources and servers that don't keep their word.

func TestWrite_ChangedWhileCopied(t *testing.T) {
	t.Parallel()
	big := text(5 << 20) // more than is on its way at once
	for name, change := range map[string]func(path string) error{
		"grows": func(path string) error {
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
			if err == nil {
				_, err = f.WriteString("more")
				err = errors.Join(err, f.Close())
			}
			return err
		},
		"shrinks":  func(path string) error { return os.Truncate(path, 1<<20) },
		"new time": func(path string) error { return os.Chtimes(path, time.Time{}, time.Unix(1e9, 0)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			both(t, func(t *testing.T, w *way) {
				from := filepath.Join(w.from, "file")
				put(t, from, big, 0o644)
				once, most := false, int64(0)
				err := writeFile(t.Context(), w.open(t, "file"), w.dst, "name", nil, "", func(n int64) {
					if !once {
						once = true
						must(t, change(from))
					}
					most = n
				})
				if err == nil || reason(err) != "it changed while it was copied" || most > int64(len(big)) {
					t.Errorf("%v, after %d bytes", err, most)
				}
				if snap(t, w.at("name")) != "nothing" {
					t.Error("it has its name")
				}
				w.clean(t)
			})
		})
	}
}

// liar is a server whose file has another size than it says. What is written to
// it goes nowhere.
type liar struct {
	says, has int64
	removed   *string
}

func (l liar) ReadAt(p []byte, off int64) (int, error) {
	n := int(max(0, min(int64(len(p)), l.has-off)))
	clear(p[:n])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
func (liar) WriteAt(p []byte, _ int64) (int, error)          { return len(p), nil }
func (l liar) Fileread(*sftp.Request) (io.ReaderAt, error)   { return l, nil }
func (l liar) Filewrite(*sftp.Request) (io.WriterAt, error)  { return l, nil }
func (l liar) Filelist(*sftp.Request) (sftp.ListerAt, error) { return l, nil }
func (l liar) ListAt(to []fs.FileInfo, from int64) (int, error) {
	if from > 0 {
		return 0, io.EOF
	}
	to[0] = sized{l.says}
	return 1, nil
}
func (l liar) Filecmd(r *sftp.Request) error {
	if r.Method == "Remove" {
		*l.removed = r.Filepath
	}
	return nil
}

type sized struct{ size int64 }

func (sized) Name() string       { return "file" }
func (s sized) Size() int64      { return s.size }
func (sized) Mode() fs.FileMode  { return 0o644 }
func (sized) ModTime() time.Time { return time.Unix(1e9, 0) }
func (sized) IsDir() bool        { return false }
func (sized) Sys() any           { return nil }

// sipper gives less for a read than was asked for, which SFTP allows at any time.
type sipper struct {
	liar
	text  string
	most  func(off int64) int // for the read at off
	grows *atomic.Bool        // it says one byte more once it was read; nil: it doesn't
}

func (s sipper) Fileread(*sftp.Request) (io.ReaderAt, error) { return s, nil }
func (s sipper) ReadAt(p []byte, off int64) (int, error) {
	if s.grows != nil {
		s.grows.Store(true)
	}
	if off >= int64(len(s.text)) {
		return 0, io.EOF
	}
	return copy(p[:min(len(p), s.most(off))], s.text[off:]), nil
}

func (s sipper) Filelist(*sftp.Request) (sftp.ListerAt, error) {
	if s.grows != nil && s.grows.Load() {
		s.says++
	}
	return s.liar, nil
}

func TestWrite_ShortReads(t *testing.T) {
	t.Parallel()
	for name, most := range map[string]func(off int64) int{
		"4 KB":           func(int64) int { return 4 << 10 },
		"changing sizes": func(off int64) int { return 1 + int(off*7919%40_000) },
		"now and then":   func(off int64) int { return map[bool]int{true: 100, false: 1 << 20}[off == 3*32<<10] },
	} {
		for _, size := range []int{0, 1, 4 << 10, 32 << 10, 32<<10 + 1, 1_000_003} {
			t.Run(fmt.Sprint(name, ", ", size, " bytes"), func(t *testing.T) {
				t.Parallel()
				want, dir := text(size), t.TempDir()
				dst, err := openMacPlace(dir)
				must(t, err)
				defer dst.close()
				src, err := served(t, sipper{liar: liar{says: int64(size)}, text: want, most: most}).open("/file")
				must(t, err)
				must(t, writeFile(t.Context(), src, dst, "name", nil, "", nil))
				if got := content(t, filepath.Join(dir, "name")); got != want {
					t.Errorf("%d bytes arrived, or others", len(got))
				}
			})
		}
	}
	const size = 300_000
	for name, s := range map[string]sipper{
		"it grew":            {liar: liar{says: size}, text: text(size), grows: new(atomic.Bool)},
		"it has more":        {liar: liar{says: size}, text: text(size + 1)},
		"it has less":        {liar: liar{says: size}, text: text(size - 1)},
		"it ends far sooner": {liar: liar{says: size}, text: text(10)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			dst, err := openMacPlace(dir)
			must(t, err)
			defer dst.close()
			s.most = func(int64) int { return 4 << 10 }
			src, err := served(t, s).open("/file")
			must(t, err)
			if err := writeFile(t.Context(), src, dst, "name", nil, "", nil); !errors.Is(err, errMoved) {
				t.Error(err)
			}
			if items, _ := os.ReadDir(dir); len(items) != 0 {
				t.Errorf("left %v", items)
			}
		})
	}
}

// moded is a file as the library describes one with this mode; 0: none was sent.
type moded struct {
	sized
	mode uint32
}

func (m moded) Mode() fs.FileMode { return (&sftp.FileStat{Mode: m.mode}).FileMode() }
func (m moded) Sys() any          { return &sftp.FileStat{Mode: m.mode} }

// served is the client of a server with h's files.
func served(t *testing.T, h interface {
	sftp.FileReader
	sftp.FileWriter
	sftp.FileCmder
	sftp.FileLister
}) remote {
	t.Helper()
	here, there := net.Pipe()
	go func() {
		_ = sftp.NewRequestServer(there, sftp.Handlers{FileGet: h, FilePut: h, FileCmd: h, FileList: h}).Serve()
	}()
	r, err := newRemote(here)
	must(t, err)
	t.Cleanup(func() { _ = r.client.Close() })
	return r
}

func TestWrite_LyingServer(t *testing.T) {
	t.Parallel()
	for name, l := range map[string]liar{
		"more":             {says: 100_000, has: 1 << 40},
		"a little more":    {says: 100_000, has: 100_001},
		"fewer":            {says: 100_000, has: 99_999},
		"no size":          {says: 0, has: 100_000},
		"an absurd size":   {says: -1, has: 100_000},
		"a lot, and has 0": {says: 1 << 50, has: 0},
	} {
		t.Run("down, "+name, func(t *testing.T) {
			dir := t.TempDir()
			dst, err := openMacPlace(dir)
			must(t, err)
			defer dst.close()
			src, err := served(t, l).open("/file")
			must(t, err)
			most := int64(0)
			err = writeFile(t.Context(), src, dst, "name", nil, "", func(n int64) { most = n })
			if err == nil || reason(err) != "it changed while it was copied" || most > max(0, l.says) {
				t.Errorf("%v, after %d bytes", err, most)
			}
			if items, _ := os.ReadDir(dir); len(items) != 0 {
				t.Errorf("left %v", items)
			}
		})
	}
	t.Run("up, it kept fewer", func(t *testing.T) {
		from := filepath.Join(t.TempDir(), "file")
		put(t, from, long, 0o644)
		src, err := os.Open(from)
		must(t, err)
		defer src.Close()
		removed := ""
		dst := serverPlace{remote: served(t, liar{says: 5, removed: &removed}), dir: "/"}
		if err := writeFile(t.Context(), src, hookedPlace{place: dst, left: -1, create_: nameFree}, "name", nil, "", nil); !errors.Is(err, errShort) {
			t.Error(err)
		}
		if !strings.HasSuffix(removed, ".portty-part") {
			t.Errorf("removed %q", removed)
		}
	})
}

func nameFree(place, string) (partFile, error) { return nil, nil }

// What a download may do on this Mac.

// spy calls first before a source gives its first byte.
type spy struct {
	source
	first func()
}

func (s spy) WriteTo(w io.Writer) (int64, error) { s.first(); return s.source.WriteTo(w) }
func (s spy) Read(p []byte) (int, error)         { s.first(); return s.source.Read(p) }

func TestWrite_Quarantine(t *testing.T) {
	both(t, func(t *testing.T, w *way) {
		put(t, filepath.Join(w.from, "file"), long, 0o755)
		checked := false
		src := spy{w.open(t, "file"), sync.OnceFunc(func() {
			checked = true
			part := parts(t, w.to)[0]
			w.marked(t, part)
			if info, err := os.Lstat(w.at(part)); err != nil || info.Size() != 0 || info.Mode() != 0o755&^macUmask {
				t.Errorf("before the first byte: %v, %v", info, err)
			}
		})}
		must(t, writeFile(t.Context(), src, w.dst, "name", nil, "", nil))
		w.marked(t, "name")
		if !checked {
			t.Error("nothing was copied")
		}
	})
	t.Run("refused", func(t *testing.T) {
		w := crossing(t, false)
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		real := fsetxattr
		fsetxattr = func(int, string, []byte, int) error { return unix.ENOTSUP }
		t.Cleanup(func() { fsetxattr = real })
		src := spy{w.open(t, "file"), func() { t.Error("copied without the mark") }}
		if err := writeFile(t.Context(), src, w.dst, "name", nil, "", nil); !errors.Is(err, unix.ENOTSUP) {
			t.Error(err)
		}
		if items, _ := os.ReadDir(w.to); len(items) != 0 {
			t.Errorf("left %v", items)
		}
	})
}

func TestWrite_StaysInFolder(t *testing.T) {
	t.Parallel()
	both(t, func(t *testing.T, w *way) {
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		put(t, w.at("good"), "good", 0o644)
		outside := filepath.Join(filepath.Dir(w.to), "outside")
		put(t, outside, "outside", 0o644)
		for _, bad := range []string{"", ".", "..", "../outside", "a/b", "/", outside, "a\x00b"} {
			for method, err := range map[string]error{
				"lstat":         second(w.dst.lstat(bad)),
				"create":        second(w.dst.create(bad, 0o644, true)),
				"commitNew to":  w.dst.commitNew("good", bad),
				"commitNew":     w.dst.commitNew(bad, "x"),
				"swap to":       w.dst.swap("good", bad),
				"swap":          w.dst.swap(bad, "good"),
				"remove":        w.dst.remove(bad),
				"the whole way": w.copy(t, bad, nil, ""),
			} {
				if !errors.Is(err, errName) {
					t.Errorf("%s of %q: %v", method, bad, err)
				}
			}
			if got := w.dst.spelling(bad); got != bad {
				t.Errorf("%q is spelled %q", bad, got)
			}
		}
		if content(t, outside) != "outside" || content(t, w.at("good")) != "good" {
			t.Error("a file was touched")
		}
		if items, _ := os.ReadDir(w.to); len(items) != 1 {
			t.Errorf("%v", items)
		}
	})
	t.Run("down, the folder is swapped for a link", func(t *testing.T) {
		w := crossing(t, false)
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		moved, elsewhere := w.to+" moved", t.TempDir()
		err := writeFile(t.Context(), w.open(t, "file"), w.dst, "name", nil, "", func(int64) {
			if _, err := os.Lstat(moved); err != nil {
				must(t, os.Rename(w.to, moved))
				must(t, os.Symlink(elsewhere, w.to))
			}
		})
		must(t, err)
		if items, _ := os.ReadDir(elsewhere); len(items) != 0 {
			t.Errorf("written elsewhere: %v", items)
		}
		if content(t, filepath.Join(moved, "name")) != long {
			t.Error("it isn't in the chosen folder")
		}
	})
	t.Run("down, a folder is never removed", func(t *testing.T) {
		w := crossing(t, false)
		must(t, os.Mkdir(w.at("folder"), 0o755))
		if err := w.dst.remove("folder"); err == nil {
			t.Error("removed")
		}
		if _, err := os.Lstat(w.at("folder")); err != nil {
			t.Error(err)
		}
	})
}

func second[T any](_ T, err error) error { return err }

func TestWrite_ForeignPart(t *testing.T) {
	t.Parallel()
	both(t, func(t *testing.T, w *way) {
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		theirs := ""
		w.dst = hookedPlace{place: w.dst, left: -1, create_: func(_ place, name string) (partFile, error) {
			if theirs == "" {
				theirs = name
				put(t, w.at(name), "theirs", 0o644)
			}
			return nil, nil
		}}
		must(t, w.copy(t, "name", nil, ""))
		if content(t, w.at("name")) != long {
			t.Error("the copy isn't there")
		}
		if content(t, w.at(theirs)) != "theirs" {
			t.Error("another's file was touched")
		}
		w.clean(t, theirs)
	})
}

func TestWrite_BigFile(t *testing.T) {
	const size, limit = 64 << 20, 32 << 20
	both(t, func(t *testing.T, w *way) {
		from := filepath.Join(w.from, "file")
		put(t, from, "", 0o644)
		must(t, os.Truncate(from, size))
		heap := func() uint64 {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			return m.HeapAlloc
		}
		src := w.open(t, "file")
		runtime.GC()
		start, most, calls := heap(), uint64(0), 0
		must(t, writeFile(t.Context(), src, w.dst, "name", nil, "", func(int64) {
			if calls++; calls%64 == 0 {
				most = max(most, heap())
			}
		}))
		if info, err := os.Lstat(w.at("name")); err != nil || info.Size() != size {
			t.Errorf("%v, %v", info, err)
		}
		if most == 0 || most > start+limit {
			t.Errorf("%d MB of memory at first, %d MB while it was copied", start>>20, most>>20)
		}
	})
}

func TestWrite_BrokenAnswers(t *testing.T) {
	t.Parallel()
	for mode, want := range map[uint32]fs.FileMode{0: 0o600, 0o100000: 0, 0o104751: 0o751} {
		if got := permissions(moded{mode: mode}); got != want {
			t.Errorf("a server's mode %o gives %v, want %v", mode, got, want)
		}
	}
	for text, err := range map[string]error{
		"the connection was lost":    fmt.Errorf("failed to send packet: %w", io.ErrClosedPipe),
		"it's no longer there":       fs.ErrNotExist,
		"the server said “too much”": errors.New("too much"),
	} {
		if got := reason(said(err)); got != text {
			t.Errorf("%v: %q, want %q", err, got, text)
		}
	}
	if !bytes.Equal([]byte(long), []byte(text(len(long)))) {
		t.Error("the test's text isn't always the same")
	}
}

// What a transfer asks of a server, request by request: what an edit needs beyond it (31-03) costs a
// transfer nothing.
func TestWrite_Requests(t *testing.T) {
	t.Parallel()
	w := crossing(t, true)
	put(t, filepath.Join(w.from, "file"), "short", 0o644)
	put(t, w.at("old"), "old", 0o644)
	var sent []byte
	for i, c := range []struct {
		name string
		was  *seen
		want []byte
	}{
		{"new", nil, []byte{reqOpen, reqFstat, 10, reqWrite, reqClose, reqLstat, reqLstat, reqRename}}, // 10: the permissions
		{"old", w.look(t, "old"), []byte{reqOpen, 10, reqWrite, reqExtend, reqClose, reqLstat, reqLstat, reqExtend}},
	} {
		w.srv.hook(func(kind byte) verdict { sent = append(sent, kind); return pass })
		must(t, w.copy(t, c.name, c.was, ""))
		w.srv.hook(nil)
		if !bytes.Equal(sent, c.want) {
			t.Errorf("%d: sent %v, want %v", i, sent, c.want)
		}
		sent = nil
	}
}

// Phase 31 (FILE-05, FILE-06): what an edit asks of the write routine beyond a transfer.

// edit puts the file "file" on the server as an edit of name, whose content was known.
func (w *way) edit(t *testing.T, name, known string, was *seen, into bool) error {
	t.Helper()
	return writeEdit(t.Context(), w.open(t, "file"), w.dst.(serverPlace), name, was, edited{known: hashOf([]byte(known)), into: into, part: partName(name)}, nil)
}

// owned is a server with files of other users in one folder, all in memory. It does to modes what
// systems do: a new owner or content takes setuid and setgid away.
type owned struct {
	mu    sync.Mutex
	files map[string]*ownedFile
	uid   uint32 // who is signed in, and gets new files
	gid   uint32
	// refuse is asked before each change: Open, Setstat with uid or mode, Write, PosixRename, Remove.
	refuse func(what, path string) error
	lies   bool   // it says yes to a new owner, and does nothing
	shared bool   // who is signed in may write to files of others
	drops  uint32 // permission bits that it takes away without a word
	log    []string
}

type ownedFile struct {
	data     []byte
	mode     uint32
	uid, gid uint32
	at       time.Time
}

type ownedInfo struct {
	sized
	f ownedFile
}

func (i ownedInfo) Mode() fs.FileMode {
	return (&sftp.FileStat{Mode: 0o100000 | i.f.mode}).FileMode()
}
func (i ownedInfo) ModTime() time.Time { return i.f.at }
func (i ownedInfo) Uid() uint32        { return i.f.uid }
func (i ownedInfo) Gid() uint32        { return i.f.gid }

type ownedList []fs.FileInfo

func (l ownedList) ListAt(to []fs.FileInfo, from int64) (int, error) {
	if from >= int64(len(l)) {
		return 0, io.EOF
	}
	return copy(to, l[from:]), nil
}

// ask notes a change, and says whether it is refused. o.mu is held.
func (o *owned) ask(what, path string) error {
	o.log = append(o.log, what)
	if o.refuse == nil {
		return nil
	}
	return o.refuse(what, path)
}

func (o *owned) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f := o.files[r.Filepath]
	if f == nil {
		return nil, fs.ErrNotExist
	}
	return bytes.NewReader(bytes.Clone(f.data)), nil
}

func (o *owned) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	how, f := r.Pflags(), o.files[r.Filepath]
	switch {
	case f == nil && !how.Creat:
		return nil, fs.ErrNotExist
	case f != nil && how.Excl:
		return nil, errors.New("Failure")
	case f != nil && (f.uid != o.uid && !o.shared || f.mode&0o200 == 0):
		return nil, sftp.ErrSSHFxPermissionDenied
	}
	if err := o.ask("open", r.Filepath); err != nil {
		return nil, err
	}
	if f == nil {
		f = &ownedFile{mode: 0o644, uid: o.uid, gid: o.gid, at: time.Unix(1e9, 0)}
		o.files[r.Filepath] = f
	}
	if how.Trunc {
		f.data = nil
	}
	return ownedWriter{o, r.Filepath, f}, nil
}

type ownedWriter struct {
	*owned
	path string
	f    *ownedFile
}

func (w ownedWriter) WriteAt(p []byte, off int64) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.ask("write", w.path); err != nil {
		return 0, err
	}
	w.f.data = append(w.f.data, make([]byte, max(0, int(off)+len(p)-len(w.f.data)))...)
	w.f.mode &= 0o1777
	return copy(w.f.data[off:], p), nil
}

func (o *owned) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f := o.files[r.Filepath]
	if f == nil {
		return nil, fs.ErrNotExist
	}
	return ownedList{ownedInfo{sized{int64(len(f.data))}, *f}}, nil
}

func (o *owned) Filecmd(r *sftp.Request) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	f := o.files[r.Filepath]
	if f == nil {
		return fs.ErrNotExist
	}
	switch {
	case r.Method == "Remove":
		if err := o.ask("remove", r.Filepath); err != nil {
			return err
		}
		delete(o.files, r.Filepath)
	case r.Method == "Setstat" && r.AttrFlags().UidGid:
		if err := o.ask("own", r.Filepath); err != nil || o.lies {
			return err
		}
		f.uid, f.gid, f.mode = r.Attributes().UID, r.Attributes().GID, f.mode&0o1777
	case r.Method == "Setstat" && r.AttrFlags().Permissions:
		if err := o.ask("mode", r.Filepath); err != nil {
			return err
		}
		f.mode = r.Attributes().Mode & 0o7777 &^ o.drops
	default:
		return errors.ErrUnsupported
	}
	return nil
}

func (o *owned) PosixRename(r *sftp.Request) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.ask("swap", r.Filepath); err != nil {
		return err
	}
	o.files[r.Target] = o.files[r.Filepath]
	delete(o.files, r.Filepath)
	return nil
}

// edit writes long over /name, a file of 40:50 when nothing else is said, and gives what is there then.
func (o *owned) edit(t *testing.T, old ownedFile) (now ownedFile, err error) {
	t.Helper()
	old.data, old.at = []byte("old"), time.Unix(1e9, 0)
	o.uid, o.gid, o.files = 40, 50, map[string]*ownedFile{"/name": &old}
	from := filepath.Join(t.TempDir(), "file")
	put(t, from, long, 0o600)
	src, err := os.Open(from)
	must(t, err)
	defer src.Close()
	dst := serverPlace{remote: served(t, o), dir: "/"}
	was, err := dst.lstat("name")
	must(t, err)
	err = writeEdit(t.Context(), src, dst, "name", &was, edited{known: hashOf([]byte("old")), part: partName("name")}, nil)
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.files) != 1 {
		t.Errorf("%d files are there", len(o.files))
	}
	return *o.files["/name"], err
}

// untouched says what of the old file isn't as before.
func untouched(t *testing.T, now, old ownedFile) {
	t.Helper()
	if string(now.data) != "old" || now.mode != old.mode || now.uid != old.uid || now.gid != old.gid {
		t.Errorf("the old file has %.20q, %o, %d:%d; before %o, %d:%d", now.data, now.mode, now.uid, now.gid, old.mode, old.uid, old.gid)
	}
}

// The name is on this Mac's disk by then: with any other one a crash would leave a file that nobody knows.
func TestWriteEdit_NameTaken(t *testing.T) {
	t.Parallel()
	w := crossing(t, true)
	put(t, filepath.Join(w.from, "file"), "new", 0o644)
	taken := partName("name")
	put(t, filepath.Join(w.to, taken), "somebody's", 0o600)
	err := writeEdit(t.Context(), w.open(t, "file"), w.dst.(serverPlace), "name", nil, edited{part: taken, mode: 0o644}, nil)
	if !errors.Is(err, errNoName) || content(t, filepath.Join(w.to, taken)) != "somebody's" || len(inside(t, w.to)) != 1 {
		t.Errorf("%v, %q", err, inside(t, w.to))
	}
}

func TestWriteEdit_Bits(t *testing.T) {
	t.Parallel()
	modes := map[uint32]fs.FileMode{
		0o4755: 0o755 | fs.ModeSetuid, 0o2755: 0o755 | fs.ModeSetgid, 0o1644: 0o644 | fs.ModeSticky, 0o6750: 0o750 | fs.ModeSetuid | fs.ModeSetgid,
		0o640: 0o640, 0o600: 0o600,
	}
	w := crossing(t, true)
	put(t, filepath.Join(w.from, "file"), long, 0o644)
	for n, mode := range modes {
		name := fmt.Sprintf("%o", n)
		if put(t, w.at(name), "old", 0o644); os.Chmod(w.at(name), mode) != nil {
			t.Logf("this Mac doesn't allow %s; the invented server has it", name)
			continue
		}
		before := 0
		w.srv.hook(func(byte) verdict {
			for _, part := range parts(t, w.to) {
				before++
				if info, err := os.Lstat(w.at(part)); err == nil && info.Mode() != info.Mode().Perm() && info.Size() < int64(len(long)) {
					t.Errorf("%s: %v with %d bytes", name, info.Mode(), info.Size())
				}
			}
			return pass
		})
		if err := w.edit(t, name, "old", w.look(t, name), false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		w.srv.hook(nil)
		if w.has(t, name, long, mode); before == 0 {
			t.Error("no part file was seen")
		}
		must(t, w.copy(t, name, w.look(t, name), "")) // a transfer brings something else
		w.has(t, name, long, mode.Perm())
	}
	for n := range modes {
		for _, old := range []ownedFile{{mode: n, uid: 40, gid: 50}, {mode: n, uid: 1, gid: 2}} {
			now, err := new(owned).edit(t, old)
			if err != nil || string(now.data) != long || now.mode != n || now.uid != old.uid || now.gid != old.gid {
				t.Errorf("%o: %v; %d bytes, %o, %d:%d", n, err, len(now.data), now.mode, now.uid, now.gid)
			}
		}
	}
}

// A file that is gone gets the mode it had, whatever the server withholds from new ones.
func TestWriteEdit_NewFile(t *testing.T) {
	t.Parallel()
	w := crossing(t, true, "-u", "077")
	put(t, filepath.Join(w.from, "file"), long, 0o600)
	again := func() error {
		return writeEdit(t.Context(), w.open(t, "file"), w.dst.(serverPlace), "name", nil, edited{part: partName("name"), mode: 0o664 | fs.ModeSetuid}, nil)
	}
	must(t, again())
	w.has(t, "name", long, 0o664|fs.ModeSetuid)
	if err := again(); !errors.Is(err, errExists) {
		t.Error(err)
	}
	w.has(t, "name", long, 0o664|fs.ModeSetuid)
}

func TestWriteEdit_BitsRefused(t *testing.T) {
	t.Parallel()
	old := ownedFile{mode: 0o2755, uid: 40, gid: 50}
	for name, o := range map[string]*owned{
		"without a word":  {drops: 0o2000},
		"an ordinary bit": {drops: 0o001},
		"with an error":   {},
	} {
		if o.drops == 0 {
			o.refuse = func(what, _ string) error { // the first gives the rwx bits
				if what == "mode" && slices.Contains(o.log, "write") {
					return sftp.ErrSSHFxPermissionDenied
				}
				return nil
			}
		}
		now, err := o.edit(t, old)
		if !errors.Is(err, errBits) || slices.Contains(o.log, "swap") {
			t.Errorf("%s: %v, %v", name, err, o.log)
		}
		untouched(t, now, old)
	}

	// A server that sends no permissions: nobody can say what would change.
	info := moded{mode: 0}
	was := lookAt(info)
	if !was.bare || lookAt(moded{mode: 0o100644}).bare {
		t.Errorf("%+v", was)
	}
	w := crossing(t, true)
	put(t, filepath.Join(w.from, "file"), long, 0o644)
	put(t, w.at("name"), "old", 0o644)
	was = *w.look(t, "name")
	was.bare = true
	if err := w.edit(t, "name", "old", &was, false); !errors.Is(err, errNoMode) {
		t.Error(err)
	}
	w.has(t, "name", "old", 0o644)
}

func TestWriteEdit_Owner(t *testing.T) {
	t.Parallel()
	for name, old := range map[string]ownedFile{
		"another owner": {mode: 0o640, uid: 7, gid: 50}, "another group": {mode: 0o664, uid: 40, gid: 8}, "both": {mode: 0o600, uid: 7, gid: 8},
	} {
		first := ""
		o := &owned{}
		o.refuse = func(what, path string) error {
			if what == "write" && first == "" {
				f := o.files[path]
				first = fmt.Sprintf("%o %d:%d, %d bytes", f.mode, f.uid, f.gid, len(f.data))
			}
			return nil
		}
		now, err := o.edit(t, old)
		if err != nil || string(now.data) != long || now.mode != old.mode || now.uid != old.uid || now.gid != old.gid {
			t.Errorf("%s: %v; %d bytes, %o, %d:%d", name, err, len(now.data), now.mode, now.uid, now.gid)
		}
		if want := fmt.Sprintf("%o %d:%d, 0 bytes", old.mode, old.uid, old.gid); first != want {
			t.Errorf("%s: before the first byte %s, want %s", name, first, want)
		}
		for how, o := range map[string]*owned{
			"refused": {refuse: func(what, _ string) error {
				if what == "own" {
					return sftp.ErrSSHFxPermissionDenied
				}
				return nil
			}},
			"in the server's words": {refuse: func(what, _ string) error {
				if what == "own" {
					return errors.New("Failure")
				}
				return nil
			}},
			"only said": {lies: true},
		} {
			now, err := o.edit(t, old)
			if !errors.Is(err, errOwner) || slices.Contains(o.log, "write") {
				t.Errorf("%s, %s: %v, %v", name, how, err, o.log)
			}
			untouched(t, now, old)
		}
	}
	if now, err := new(owned).edit(t, ownedFile{mode: 0o644, uid: 40, gid: 50}); err != nil || now.uid != 40 {
		t.Errorf("the user's own: %v", err)
	}

	// The real server, and a group that the user is in.
	w := crossing(t, true)
	put(t, filepath.Join(w.from, "file"), long, 0o644)
	put(t, w.at("name"), "old", 0o644)
	group := func() uint32 {
		info, err := os.Lstat(w.at("name"))
		must(t, err)
		return info.Sys().(*syscall.Stat_t).Gid
	}
	usual := group()
	groups, err := os.Getgroups()
	must(t, err)
	at := slices.IndexFunc(groups, func(g int) bool { return uint32(g) != usual })
	if at < 0 {
		t.Log("this user is in one group only")
		return
	}
	must(t, os.Chown(w.at("name"), -1, groups[at]))
	must(t, os.Chmod(w.at("name"), 0o664|fs.ModeSetgid))
	must(t, w.edit(t, "name", "old", w.look(t, "name"), false))
	w.has(t, "name", long, 0o664|fs.ModeSetgid)
	if got := group(); got != uint32(groups[at]) {
		t.Errorf("group %d, want %d, usual %d", got, groups[at], usual)
	}
}

func TestWriteEdit_Folder(t *testing.T) {
	t.Parallel()
	w := crossing(t, true)
	put(t, filepath.Join(w.from, "file"), long, 0o644)
	put(t, w.at("name"), "old", 0o644)
	old := snap(t, w.at("name"))
	must(t, os.Chmod(w.to, 0o500))
	err := w.edit(t, "name", "old", w.look(t, "name"), false)
	must(t, os.Chmod(w.to, 0o700))
	if !errors.Is(err, errFolder) || snap(t, w.at("name")) != old {
		t.Error(err)
	}
	w.clean(t)

	for _, words := range []error{sftp.ErrSSHFxPermissionDenied, errors.New("Failure")} {
		o := &owned{refuse: func(what, _ string) error {
			if what == "open" {
				return words
			}
			return nil
		}}
		mine := ownedFile{mode: 0o644, uid: 40, gid: 50}
		now, err := o.edit(t, mine)
		if !errors.Is(err, errFolder) {
			t.Errorf("%v: %v", words, err)
		}
		untouched(t, now, mine)
	}

	w = crossing(t, true, "-P", "posix-rename")
	put(t, filepath.Join(w.from, "file"), long, 0o644)
	put(t, w.at("name"), "old", 0o644)
	was := w.look(t, "name")
	w.srv.hook(func(kind byte) verdict { t.Errorf("request %d", kind); return pass })
	if err := w.edit(t, "name", "old", was, false); !errors.Is(err, errNoSwap) {
		t.Error(err)
	}
	w.srv.hook(nil)
	w.has(t, "name", "old", 0o644)
}

func TestWriteEdit_SameSecond(t *testing.T) {
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	for _, into := range []bool{false, true} {
		w := crossing(t, true)
		put(t, filepath.Join(w.from, "file"), long, 0o644)
		must(t, os.Mkdir(w.at("sub"), 0o755))
		put(t, w.at("sub/name"), "old", 0o644)
		must(t, os.Symlink("sub/name", w.at("link")))
		must(t, os.Chtimes(w.at("sub/name"), at, at))
		was, theirs := w.look(t, "link"), ""
		before(t, func() {
			put(t, w.at("sub/name"), "new", 0o644)
			must(t, os.Chtimes(w.at("sub/name"), at, at))
			theirs = snap(t, w.at("sub/name"))
			if now := w.look(t, "link"); *now != *was {
				t.Errorf("it shows without the content: %+v, %+v", now, was)
			}
		})
		if err := w.edit(t, "link", "old", was, into); !errors.Is(err, errChanged) {
			t.Errorf("into %v: %v", into, err)
		}
		if now := snap(t, w.at("sub/name")); theirs == "" || now != theirs {
			t.Errorf("into %v: %s, theirs was %s", into, now, theirs)
		}
		if left := parts(t, w.to); left != nil {
			t.Errorf("left %q", left)
		}
		// And what shows without the content.
		before(t, func() { must(t, os.Remove(w.at("link"))); must(t, os.Symlink("nowhere", w.at("link"))) })
		if err := w.edit(t, "link", "new", w.look(t, "link"), into); !errors.Is(err, errChanged) || snap(t, w.at("sub/name")) != theirs {
			t.Errorf("into %v, the link was turned: %v", into, err)
		}
	}
}

func TestWriteEdit_MayWrite(t *testing.T) {
	t.Parallel()
	w := crossing(t, true)
	at := w.dst.(serverPlace)
	all := func(name string) string { // with the time of the last change of anything
		info, err := os.Lstat(w.at(name))
		must(t, err)
		return fmt.Sprint(snap(t, w.at(name)), info.Sys().(*syscall.Stat_t).Ctimespec)
	}
	for name, c := range map[string]struct {
		mode fs.FileMode
		want error
	}{"mine": {0o644, nil}, "read only": {0o444, fs.ErrPermission}} {
		put(t, w.at(name), "text", c.mode)
		old := all(name)
		if err := at.mayWrite(name); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if now := all(name); now != old {
			t.Errorf("%s: %s, before %s", name, now, old)
		}
	}
	if err := at.mayWrite("gone"); !gone(err) || snap(t, w.at("gone")) != "nothing" {
		t.Errorf("gone: %v", err)
	}
	if err := at.mayWrite("../mine"); !errors.Is(err, errName) {
		t.Error(err)
	}
	o := &owned{uid: 40, files: map[string]*ownedFile{"/theirs": {data: []byte("x"), mode: 0o644, uid: 7}}}
	if err := (serverPlace{remote: served(t, o), dir: "/"}).mayWrite("theirs"); !errors.Is(err, fs.ErrPermission) || len(o.log) != 0 {
		t.Errorf("another user's: %v, %v", err, o.log)
	}
}

func TestWriteEdit_Into(t *testing.T) {
	t.Parallel()
	const attr, flush = "org.example.note", reqExtend
	for name, c := range map[string]struct {
		args []string
		last []byte // the requests after the last byte
	}{
		"with a flush": {nil, []byte{flush, reqClose, reqLstat}},
		"without":      {[]string{"-P", "fsync"}, []byte{reqClose, reqLstat}},
		"no swap":      {[]string{"-P", "posix-rename"}, []byte{flush, reqClose, reqLstat}},
	} {
		t.Run(name, func(t *testing.T) {
			w := crossing(t, true, c.args...)
			put(t, filepath.Join(w.from, "file"), long, 0o600)
			put(t, w.at("name"), "old", 0o640|fs.ModeSticky)
			must(t, unix.Setxattr(w.at("name"), attr, []byte("theirs"), 0))
			must(t, os.Symlink("name", w.at("link")))
			inode := func() uint64 {
				info, err := os.Lstat(w.at("name"))
				must(t, err)
				return info.Sys().(*syscall.Stat_t).Ino
			}
			old, was := inode(), w.look(t, "link")
			must(t, os.Chmod(w.to, 0o500)) // as in a folder of somebody else
			var sent []byte
			w.srv.hook(func(kind byte) verdict {
				if sent = append(sent, kind); len(parts(t, w.to)) > 0 {
					t.Error("a part file was made")
				}
				return pass
			})
			err := w.edit(t, "link", "old", was, true)
			w.srv.hook(nil)
			must(t, os.Chmod(w.to, 0o700))
			must(t, err)
			w.has(t, "name", long, 0o640|fs.ModeSticky)
			b := make([]byte, 20)
			if n, err := unix.Getxattr(w.at("name"), attr, b); err != nil || string(b[:n]) != "theirs" || inode() != old {
				t.Errorf("another file: %q, %v, %d and %d", b, err, inode(), old)
			}
			if to, err := os.Readlink(w.at("link")); err != nil || to != "name" {
				t.Errorf("the link: %q, %v", to, err)
			}
			if at := bytes.LastIndexByte(sent, reqWrite); !bytes.Equal(sent[at+1:], c.last) {
				t.Errorf("after the last byte %v, want %v", sent[at+1:], c.last)
			}
		})
	}
	for _, special := range []fs.FileMode{fs.ModeSetuid, fs.ModeSetgid} {
		w := crossing(t, true)
		put(t, filepath.Join(w.from, "file"), long, 0o600)
		put(t, w.at("name"), "old", 0o755|special)
		was := w.look(t, "name")
		w.srv.hook(func(kind byte) verdict { t.Errorf("request %d", kind); return pass })
		if err := w.edit(t, "name", "old", was, true); !errors.Is(err, errBits) {
			t.Error(err)
		}
		w.srv.hook(nil)
		w.has(t, "name", "old", 0o755|special)
	}
	// A disk that is full, wherever that shows.
	for name, nth := range map[string]struct {
		kind byte
		n    int
	}{"write": {reqWrite, 3}, "flush": {flush, 2}, "close": {reqClose, 2}} { // the first are the question for free space and the look at the content
		t.Run("full at the "+name, func(t *testing.T) {
			w := crossing(t, true)
			put(t, filepath.Join(w.from, "file"), long, 0o600)
			put(t, w.at("name"), "old", 0o644)
			was, n := w.look(t, "name"), 0
			w.srv.hook(func(kind byte) verdict {
				if kind != nth.kind {
					return pass
				}
				if n++; n == nth.n {
					w.srv.keep = w.srv.noneFree(1)
					return refuse
				}
				return pass
			})
			err := w.edit(t, "name", "old", was, true)
			var cut cutError
			if !errors.Is(err, errFull) || !errors.As(err, &cut) {
				t.Errorf("%v", err)
			}
		})
	}
	// It is full before: nothing is touched. One that doesn't know its size is written to.
	w := crossing(t, true)
	put(t, filepath.Join(w.from, "file"), long, 0o600)
	put(t, w.at("name"), "old", 0o644)
	old := snap(t, w.at("name"))
	w.srv.nothingFree()
	err := w.edit(t, "name", "old", w.look(t, "name"), true)
	var cut cutError
	if !errors.Is(err, errFull) || errors.As(err, &cut) || snap(t, w.at("name")) != old {
		t.Errorf("%v, %s", err, snap(t, w.at("name")))
	}
	w.srv.mu.Lock()
	w.srv.keep = w.srv.noneFree(0)
	w.srv.mu.Unlock()
	must(t, w.edit(t, "name", "old", w.look(t, "name"), true))
	w.has(t, "name", long, 0o644)
}

// nothingFree makes the server's disk one without a free byte, as far as it says.
func (s *server) nothingFree() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keep = s.noneFree(1)
}

// noneFree answers the question for free space, for a disk with so many blocks.
func (s *server) noneFree(blocks byte) func(packet []byte) bool {
	return func(packet []byte) bool {
		if packet[4] != reqExtend || !bytes.Contains(packet, []byte("statvfs@")) {
			return false
		}
		body := append([]byte{201}, packet[5:9]...)
		body = append(body, make([]byte, 11*8)...)
		body[5+3*8-1] = blocks
		go func() { _, _ = s.out.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...)) }()
		return true
	}
}

func TestWriteEdit_IntoCut(t *testing.T) {
	t.Parallel()
	try := func(t *testing.T, kind byte, n int, v verdict) (w *way, err error) {
		t.Helper()
		w = crossing(t, true)
		put(t, filepath.Join(w.from, "file"), long, 0o600)
		put(t, w.at("name"), long+"and more", 0o644)
		was, seen := w.look(t, "name"), 0
		w.srv.hook(func(k byte) verdict {
			if k != kind {
				return pass
			}
			if seen++; seen == n {
				return v
			}
			return pass
		})
		err = w.edit(t, "name", long+"and more", was, true)
		w.srv.kill() // what it had been sent is done
		return w, err
	}
	for piece := range (len(long) + pieceSize - 1) / pieceSize {
		for _, v := range []verdict{sever, lose} {
			w, err := try(t, reqWrite, piece+1, v)
			var cut cutError
			if !errors.Is(err, errLost) || !errors.As(err, &cut) {
				t.Errorf("piece %d: %v", piece, err)
			}
			has := piece * pieceSize
			if v == lose {
				has = min(len(long), has+pieceSize)
			}
			if got := content(t, w.at("name")); got != long[:has] {
				t.Errorf("piece %d: %d bytes, want the first %d", piece, len(got), has)
			}
		}
	}
	// The opening itself: the second, the first is to read.
	for v, want := range map[verdict]string{sever: long + "and more", lose: ""} {
		w, err := try(t, reqOpen, 2, v)
		var cut cutError
		if !errors.Is(err, errLost) || !errors.As(err, &cut) || content(t, w.at("name")) != want {
			t.Errorf("%d: %v, %d bytes", v, err, len(content(t, w.at("name"))))
		}
	}
	w, err := try(t, reqOpen, 1, sever)
	var cut cutError
	if !errors.Is(err, errLost) || errors.As(err, &cut) || content(t, w.at("name")) != long+"and more" {
		t.Errorf("before it: %v", err)
	}
}

func TestWriteEdit_IntoShorter(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"x", ""} {
		w := crossing(t, true)
		put(t, filepath.Join(w.from, "file"), text, 0o600)
		put(t, w.at("name"), long, 0o644)
		must(t, w.edit(t, "name", long, w.look(t, "name"), true))
		w.has(t, "name", text, 0o644)
	}
}

func TestWriteEdit_OKForAnAnswer(t *testing.T) {
	t.Parallel()
	for name, do := range map[string]func(t *testing.T, w *way, was *seen) error{
		"may write": func(_ *testing.T, w *way, _ *seen) error { return w.dst.(serverPlace).mayWrite("name") },
		"read all": func(t *testing.T, w *way, _ *seen) error {
			got, was, err := readAll(t.Context(), w.dst, "name", 100)
			if err == nil && (string(got) != "old" || was.size != 3) {
				t.Errorf("%q, %+v", got, was)
			}
			return err
		},
		"swap": func(t *testing.T, w *way, was *seen) error { return w.edit(t, "name", "old", was, false) },
		"into": func(t *testing.T, w *way, was *seen) error { return w.edit(t, "name", "old", was, true) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for at := 0; ; at++ {
				w := crossing(t, true)
				put(t, filepath.Join(w.from, "file"), long, 0o644)
				put(t, w.at("name"), "old", 0o755|map[bool]fs.FileMode{true: fs.ModeSetuid}[name == "swap"])
				old, was := snap(t, w.at("name")), w.look(t, "name")
				n, opened := -1, 0
				var hit byte
				w.srv.hook(func(kind byte) verdict {
					if kind == reqOpen && hit == 0 {
						opened++
					}
					if !owes([]byte{0, 0, 0, 0, kind}) {
						return pass
					}
					if n++; n != at {
						return pass
					}
					hit = kind
					return okay
				})
				err := do(t, w, was)
				w.srv.hook(nil)
				if hit == 0 {
					if err != nil || at == 0 {
						t.Errorf("without one, after %d: %v", at, err)
					}
					return
				}
				if err == nil {
					t.Errorf("OK for request %d, of kind %d, was fine", at, hit)
				}
				if into := name == "into" && (opened > 2 || opened == 2 && hit != reqOpen); !into && snap(t, w.at("name")) != old {
					t.Errorf("OK for request %d, of kind %d: the file was touched", at, hit)
				}
			}
		})
	}
}
