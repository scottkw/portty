package sshconn

// The saved connection, read at the moment it is used: by the daemon for a new
// tab, and by the supervisor for the next attempt after a lost link.

import (
	"errors"
	"slices"
	"strconv"
)

// Why SavedTarget refuses.
var (
	ErrCatalogUnreadable = errors.New("the saved connections file can't be read or isn't valid")
	ErrNotFound          = errors.New("it isn't among your saved connections any more")
	ErrInvalidRecord     = errors.New("the saved connection has a field that isn't valid")
)

// KeyMissingError says the chosen key file isn't on this Mac.
type KeyMissingError struct{ KeyFile string } // as saved

func (e KeyMissingError) Error() string { return "the key file isn't on this Mac" }

// SavedTarget reads the saved connection id from the catalog in dir and judges
// it by the same rules as at save, so a hand edit gets no further (CONN-05).
// The caller names a record, never a file.
func SavedTarget(dir, id string) (t Target, name string, err error) {
	entries, status := OpenCatalog(dir).List()
	if status == CatalogUnreadable {
		return Target{}, "", ErrCatalogUnreadable
	}
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.ID == id })
	if i < 0 {
		return Target{}, "", ErrNotFound
	}
	c := entries[i]
	if len(c.FieldErrors) > 0 {
		return Target{}, "", ErrInvalidRecord
	}
	t = Target{Host: c.Host, User: c.User, ConnectionID: id}
	t.Port, _ = strconv.Atoi(c.Port) // checked: digits, or empty for 0
	switch c.Auth {
	case AuthPassword:
		t.PasswordOnly = true
	case AuthKey:
		path, ok := FindKey(c.KeyFile)
		if !ok {
			return Target{}, "", KeyMissingError{c.KeyFile}
		}
		t.KeyFile = path
	}
	return t, c.DisplayName(), nil
}
