package sftptab

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"sync"
)

// answers is the stream to a server without the answers that the library can't take. It reads
// the status OK as "no error" also where a handle, attributes, a name or data are due, and goes on
// without them: that ends the app, or makes half a list look whole. And it asks again without end
// after data of no length. Both become the status noAnswer here, which is an error like any other,
// so nothing above this has to look out for them.
//
// It also collects all names of a folder before it gives any, so one without end would fill the memory.
// That becomes the status tooMany: never an end of the list, which would pass for the whole folder.
type answers struct {
	io.ReadWriteCloser
	head [13]byte // of a packet from the server: length, type, request, and a status's code
	left []byte   // what isn't read yet of head
	rest int64    // and of the packet after it
	more int      // what the library has still to write of a packet

	most int64 // that a folder may take

	mu    sync.Mutex
	owed  map[uint32]string // requests that OK is no answer to; for those of a folder's names its handle
	taken map[string]int64  // by the names that came so far, about, for each handle
}

// No server has these status codes.
const (
	noAnswer = 0xFFFF_FFFF
	tooMany  = noAnswer - 1
)

// What an answer about a folder and each name in it take beside their bytes, about.
const perName = 256

// maxListing is how much memory the names of one folder may take: more than a million of them. A test sets it.
var maxListing int64 = 512 << 20

var (
	errAnswer  = errors.New("the server's answer makes no sense")
	errTooMany = errors.New("the folder has too many items")
)

// owes reports whether the request that starts so gets something in answer.
func owes(packet []byte) bool {
	switch packet[4] {
	case 3, 5, 7, 8, 11, 12, 16, 17, 19: // open, read, lstat, fstat, opendir, readdir, realpath, stat, readlink
		return true
	case 200:
		return len(packet) > 13 && bytes.HasPrefix(packet[13:], []byte("statvfs@"))
	}
	return false
}

// Write gets a packet, or its start and then the rest: the library sends them so, one after the other.
func (a *answers) Write(p []byte) (int, error) {
	if a.more == 0 && len(p) >= 9 {
		a.more = 4 + int(binary.BigEndian.Uint32(p))
		const closes, readdir = 4, 12
		handle := ""
		if p[4] == closes || p[4] == readdir {
			handle = string(p[9:]) // with its length, so not even an empty one is ""
		}
		a.mu.Lock()
		if owes(p) {
			a.owed[binary.BigEndian.Uint32(p[5:])] = handle
		}
		if p[4] == closes { // the next folder can get the same one
			delete(a.taken, handle)
		}
		a.mu.Unlock()
	}
	a.more = max(0, a.more-len(p))
	return a.ReadWriteCloser.Write(p)
}

func (a *answers) Read(p []byte) (int, error) {
	if len(a.left) == 0 && a.rest == 0 {
		if err := a.next(); err != nil && len(a.left) == 0 {
			return 0, err
		}
	}
	if len(a.left) > 0 {
		n := copy(p, a.left)
		a.left = a.left[n:]
		return n, nil
	}
	n, err := a.ReadWriteCloser.Read(p[:min(int64(len(p)), a.rest)])
	a.rest -= int64(n)
	return n, err
}

// next reads the head of a packet. What a broken stream still gave is in left.
func (a *answers) next() error {
	n, err := io.ReadFull(a.ReadWriteCloser, a.head[:4])
	if err == nil {
		size := int64(binary.BigEndian.Uint32(a.head[:]))
		n, err = io.ReadFull(a.ReadWriteCloser, a.head[4:4+min(size, 9)])
		a.rest = size - int64(n)
		n += 4
	}
	a.left = a.head[:n]
	if n < len(a.head) || a.head[4] < 100 { // a version has no request
		return err
	}
	const status, data, names = 101, 103, 104
	id, word := binary.BigEndian.Uint32(a.head[5:]), binary.BigEndian.Uint32(a.head[9:])
	a.mu.Lock()
	handle, owed := a.owed[id]
	delete(a.owed, id)
	full := false
	if handle != "" && a.head[4] == names { // word is how many
		a.taken[handle] += a.rest + perName*(1+int64(word)) // an answer without any counts too
		full = a.taken[handle] > a.most
	}
	a.mu.Unlock()
	code := uint32(noAnswer)
	switch {
	case full:
		code = tooMany
	case word == 0 && (a.head[4] == status && owed || a.head[4] == data): // a status's code, or how much data
	default:
		return err
	}
	a.head[4] = status
	binary.BigEndian.PutUint32(a.head[9:], code)
	return err
}
