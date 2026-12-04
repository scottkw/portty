package desktop

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/scottkw/portty/internal/screencap"
)

// Shortcut is one action's chord on the desktop wire (HOST-SHORTCUTS-SPEC.md).
type Shortcut = screencap.Shortcut

// shortcutsWait is how long a message waits for the preferences read before it
// goes out without the field (Manager.scWait; tests shorten it).
const shortcutsWait = 500 * time.Millisecond

// shortcutsRead is one preferences read; done is closed once sc and err are set.
type shortcutsRead struct {
	done chan struct{}
	sc   map[string]Shortcut
	err  error
}

// shortcutsFor is the shortcuts field of a message to a viewer holding rights
// r: the Mac's chords, read fresh (no cache), for a viewer that can send input.
// It is nil, so the field is omitted, without control or when the read fails or
// outlasts scWait; the message still goes out either way. Callers that arrive
// while a read runs share it, so a wedged cfprefsd parks one goroutine, not one
// per connect. A read that ends after its callers gave up is discarded, and the
// next caller reads again.
func (m *Manager) shortcutsFor(r Rights) map[string]Shortcut {
	if r&RightsControl == 0 {
		return nil
	}
	m.scMu.Lock()
	rd := m.scRead
	if rd == nil {
		rd = &shortcutsRead{done: make(chan struct{})}
		m.scRead = rd
		go m.readShortcuts(rd)
	}
	m.scMu.Unlock()
	t := time.NewTimer(m.scWait)
	defer t.Stop()
	select {
	case <-rd.done:
	case <-t.C:
		slog.Debug("desktop: shortcuts unreadable", "err", fmt.Errorf("desktop: shortcuts read timed out after %v", m.scWait))
		return nil
	}
	if rd.err != nil {
		slog.Debug("desktop: shortcuts unreadable", "err", rd.err)
		return nil
	}
	return rd.sc
}

// readShortcuts runs rd. It clears the in-flight slot before closing done, so a
// caller that starts after done has fired always begins a fresh read.
func (m *Manager) readShortcuts(rd *shortcutsRead) {
	defer func() {
		if p := recover(); p != nil { // off the serve goroutine, whose recoverLog cannot catch it
			rd.sc, rd.err = nil, fmt.Errorf("desktop: shortcuts read panicked: %v", p)
		}
		m.scMu.Lock()
		m.scRead = nil
		m.scMu.Unlock()
		close(rd.done)
	}()
	rd.sc, rd.err = m.d.Shortcuts()
}
