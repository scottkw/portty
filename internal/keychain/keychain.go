// Package keychain keeps Portty's SSH secrets as generic passwords in the login
// Keychain, and those the user picked also in iCloud Keychain (synced.go). No call shows a window and none waits longer than a few seconds: a
// Mac nobody sits at can answer neither.
package keychain

import (
	"bytes"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// service names every item; the account says which connection and which secret.
const service = "app.portty.Portty.ssh"

// limit bounds one call: a Keychain that doesn't answer counts as locked.
const limit = 5 * time.Second

var (
	ErrNotFound = errors.New("keychain: no such item")
	ErrLocked   = errors.New("keychain: locked, or no answer in time")
	ErrUnusable = errors.New("keychain: the item can't be read or written")
	// ErrNoAccess: this build isn't signed for iCloud Keychain (synced.go), so nothing of it is there.
	ErrNoAccess = errors.New("keychain: this build has no iCloud Keychain")
)

// Read returns the secret data of account.
func Read(account string) ([]byte, error) {
	if testing.Testing() {
		return fakeOwn.read(account)
	}
	return bounded(func() ([]byte, error) { return read(account) })
}

// Write adds the item of account, or replaces its data and note. The note is
// readable without the secret, so it never holds any of it.
func Write(account, note string, data []byte) error {
	if testing.Testing() {
		return fakeOwn.write(account, note, data)
	}
	// A copy: a call that outlives limit must not see the caller clear data.
	data = bytes.Clone(data)
	_, err := bounded(func() ([]byte, error) {
		defer clear(data)
		return nil, write(account, note, data)
	})
	return err
}

// Note returns the note of account's item without reading its data, so its
// access list is not asked; ErrNotFound without an item.
func Note(account string) (string, error) {
	if testing.Testing() {
		return fakeOwn.note(account)
	}
	got, err := bounded(func() ([]byte, error) { return note(account) })
	return string(got), err
}

// Delete removes the item of account; no item is not an error.
func Delete(account string) error {
	if testing.Testing() {
		return fakeOwn.remove(account)
	}
	_, err := bounded(func() ([]byte, error) { return nil, remove(account) })
	return err
}

// bounded gives up on a call after limit.
func bounded(call func() ([]byte, error)) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := call()
		done <- result{data, err}
	}()
	select {
	case r := <-done:
		return r.data, r.err
	case <-time.After(limit):
		return nil, ErrLocked
	}
}

// A test binary never reaches the framework, so no test touches the developer's
// Keychain: the items, and their notes, are files in the scratch folder ssh
// gets (sshconn), and a file "keychain-locked" or "keychain-unusable" there stands for that state.
// The items of iCloud Keychain are files in a folder of their own, which several "Macs" can share.
type fakeStore struct{ env string }

var (
	fakeOwn    = fakeStore{"PORTTY_TEST_SSH_DIR"}
	fakeSynced = fakeStore{"PORTTY_TEST_SYNCED_DIR"}
)

// OnTestChange, set by a test, sees every write and removal before it happens. It returns what is
// stored, nil for nothing at all, or the error of a call that did nothing.
var OnTestChange func(synced bool, account string, data []byte) ([]byte, error)

func (s fakeStore) item(account string) (string, error) {
	folder := os.Getenv(s.env)
	if folder == "" && s == fakeSynced {
		return "", ErrNoAccess // as in a build that nobody signed for it
	}
	dir, err := filepath.EvalSymlinks(folder)
	if err != nil || !underTemp(dir) {
		return "", errors.New("keychain: test binary without a scratch folder")
	}
	for file, state := range map[string]error{"keychain-locked": ErrLocked, "keychain-unusable": ErrUnusable} {
		if _, err := os.Stat(filepath.Join(dir, file)); err == nil {
			return "", state
		}
	}
	return filepath.Join(dir, "keychain-item-"+url.PathEscape(account)), nil
}

func underTemp(dir string) bool {
	for _, root := range []string{os.TempDir(), "/tmp"} {
		if root, err := filepath.EvalSymlinks(root); err == nil && strings.HasPrefix(dir, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (s fakeStore) read(account string) ([]byte, error) {
	file, err := s.item(account)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return data, err
}

// noteFile is where the note of the item in file is.
func noteFile(file string) string {
	return filepath.Join(filepath.Dir(file), strings.Replace(filepath.Base(file), "keychain-item-", "keychain-note-", 1))
}

func (s fakeStore) note(account string) (string, error) {
	file, err := s.item(account)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotFound
	}
	note, err := os.ReadFile(noteFile(file))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(note), err
}

func (s fakeStore) write(account, note string, data []byte) error {
	file, err := s.item(account)
	if err != nil {
		return err
	}
	if OnTestChange != nil {
		if data, err = OnTestChange(s == fakeSynced, account, data); err != nil || data == nil {
			return err
		}
	}
	if err := os.WriteFile(noteFile(file), []byte(note), 0o600); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

func (s fakeStore) remove(account string) error {
	file, err := s.item(account)
	if err != nil {
		return err
	}
	if OnTestChange != nil {
		if _, err := OnTestChange(s == fakeSynced, account, nil); err != nil {
			return err
		}
	}
	for _, f := range []string{file, noteFile(file)} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
