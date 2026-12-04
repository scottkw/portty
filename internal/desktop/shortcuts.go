package desktop

import (
	"log/slog"

	"github.com/scottkw/portty/internal/screencap"
)

// Shortcut is one action's chord on the desktop wire (HOST-SHORTCUTS-SPEC.md).
type Shortcut = screencap.Shortcut

// shortcutsFor is the shortcuts field of a message to a viewer holding rights
// r: the Mac's chords, read fresh (no cache), for a viewer that can send input.
// It is nil, so the field is omitted, without control or when the read fails;
// the message still goes out either way.
func (m *Manager) shortcutsFor(r Rights) map[string]Shortcut {
	if r&RightsControl == 0 {
		return nil
	}
	sc, err := m.d.Shortcuts()
	if err != nil {
		slog.Debug("desktop: shortcuts unreadable", "err", err)
		return nil
	}
	return sc
}
