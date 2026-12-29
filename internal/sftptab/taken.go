package sftptab

import (
	"path"
	"strings"
	"sync"
)

// taken says when a name got something new: from the user or from a transfer, in any tab. An
// answer for all transfers doesn't cover what came after it, nor does the question of a delete.
// Its lock is the innermost one.
type taken struct {
	mu    sync.Mutex
	now   int // goes up with each change that is over
	from  int // what was before isn't known any more
	names map[name]*change
}

// name is a full path without links, in small letters: for a disk that tells capitals apart that
// can only mean a question too many. by is byUser or byMac, else the identity of a server: what a
// transfer makes on one says nothing about another, but the user's own names count on every
// side, since a server can be this Mac.
type name struct{ by, full string }

const (
	byUser = "user"
	byMac  = "mac"
)

type change struct {
	at    int // when the last one was over
	going int
}

func (n name) in(way string) name { return name{n.by, path.Join(n.full, way)} }

func (n name) folded() name { return name{n.by, strings.ToLower(path.Clean(n.full))} }

// begin notes that n gets something, before it does; over is for afterwards, when it did or
// may have, or didn't.
func (t *taken) begin(n name) (over func(did bool)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n = n.folded()
	c := t.names[n]
	if c == nil {
		if t.names == nil {
			t.names = map[name]*change{}
		}
		c = &change{}
		t.names[n] = c
	}
	c.going++
	return func(did bool) {
		t.mu.Lock()
		defer t.mu.Unlock()
		if c.going--; did {
			t.now++
			c.at = t.now
		}
	}
}

// time is now, for since.
func (t *taken) time() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.now
}

// since reports whether n has something newer than then: what a transfer made, or what the user
// gave this name or that of a folder it is in.
func (t *taken) since(then int, n name) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	newer := func(n name) bool {
		c := t.names[n]
		return c != nil && (c.going > 0 || c.at > then)
	}
	n = n.folded()
	if then < t.from || newer(n) {
		return true
	}
	for full := n.full; full != path.Dir(full); full = path.Dir(full) {
		if newer(name{byUser, full}) {
			return true
		}
	}
	return false
}

// forget drops what nobody will ask about: nothing that began before now goes on.
func (t *taken) forget() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.from = t.now
	for n, c := range t.names {
		if c.going == 0 {
			delete(t.names, n)
		}
	}
}
