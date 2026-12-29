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
type answers struct {
	io.ReadWriteCloser
	head [13]byte // of a packet from the server: length, type, request, and a status's code
	left []byte   // what isn't read yet of head
	rest int64    // and of the packet after it
	more int      // what the library has still to write of a packet

	mu   sync.Mutex
	owed map[uint32]bool // requests that OK is no answer to
}

const noAnswer = 0xFFFF_FFFF // no server has this status

var errAnswer = errors.New("the server's answer makes no sense")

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
		if owes(p) {
			a.mu.Lock()
			a.owed[binary.BigEndian.Uint32(p[5:])] = true
			a.mu.Unlock()
		}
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
	const status, data = 101, 103
	id, word := binary.BigEndian.Uint32(a.head[5:]), binary.BigEndian.Uint32(a.head[9:])
	a.mu.Lock()
	owed := a.owed[id]
	delete(a.owed, id)
	a.mu.Unlock()
	if word == 0 && (a.head[4] == status && owed || a.head[4] == data) { // a status's code, or how much data
		a.head[4] = status
		binary.BigEndian.PutUint32(a.head[9:], noAnswer)
	}
	return err
}
