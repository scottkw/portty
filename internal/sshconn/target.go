package sshconn

// The saved connection, read at the moment it is used: by the daemon for a new
// tab, and by the supervisor for the next attempt after a lost link.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// errAliasGone: the ssh config was read in full and no longer lists the host. It
// is an ErrNotFound too.
var errAliasGone error = aliasGone{}

type aliasGone struct{}

func (aliasGone) Error() string        { return "the ssh config no longer lists this host" }
func (aliasGone) Is(target error) bool { return target == ErrNotFound }

// Again is again for the app. ErrNotFound: t can't be connected to any more.
func Again(t Target, dir, home string) (Target, error) { return t.again(dir, home) }

// again reads t's connection as it is now, for the next attempt. dir holds the
// saved connections, home the ssh config.
func (t Target) again(dir, home string) (Target, error) {
	if t.ConnectionID != "" {
		next, _, err := SavedTarget(dir, t.ConnectionID)
		next.NoOffer = t.NoOffer // the tab's, not the record's
		return next, err
	}
	// Without a list read in full, a name that isn't in it proves nothing.
	if aliases, status := ListAliases(home); status == ConfigOK && !slices.Contains(aliases, t.Host) {
		return Target{}, errAliasGone
	}
	return t, nil
}

// refusal is what the tab says when the next attempt for host can't be made,
// and the state it leaves. Browsers see the tab: apart from the ssh config's
// standard name, no line names a path.
func refusal(err error, host string) (line, state string) {
	var noKey KeyMissingError
	switch {
	case errors.Is(err, errAliasGone):
		return "Portty: " + host + " is no longer in ~/.ssh/config, so this tab can't reconnect.", LinkGone
	case errors.Is(err, ErrNotFound):
		return "Portty: this connection was deleted, so this tab can't reconnect.", LinkGone
	case errors.Is(err, ErrCatalogUnreadable):
		return "Portty: couldn't read your saved connections. Press Return to try again.", LinkLost
	case errors.Is(err, ErrInvalidRecord):
		return "Portty: the saved connection isn't valid. Fix it on the Mac running this tab, then press Return to try again.", LinkLost
	case errors.As(err, &noKey):
		return "Portty: the key file for this connection isn't on this Mac. Press Return to try again.", LinkLost
	}
	return startLine, LinkLost
}

// catalogDir is the folder of the saved connections, as the app and the daemon
// name it.
func catalogDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "portty"), nil
}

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
		// A saved key signs in without the file (CRED-03), also one from another Mac (SYNC-03).
		if !ok && (path == "" || !keySaved(c.Connection)) {
			return Target{}, "", KeyMissingError{c.KeyFile}
		}
		t.KeyFile = path
	}
	return t, c.DisplayName(), nil
}
