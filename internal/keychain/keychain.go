// Package keychain keeps Portty's SSH secrets as generic passwords in the login
// Keychain. No call shows a window and none waits longer than a few seconds: a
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
)

// Read returns the secret data of account.
func Read(account string) ([]byte, error) {
	if testing.Testing() {
		return fakeRead(account)
	}
	return bounded(func() ([]byte, error) { return read(account) })
}

// Write adds the item of account, or replaces its data and note. The note is
// readable without the secret, so it never holds any of it.
func Write(account, note string, data []byte) error {
	if testing.Testing() {
		return fakeWrite(account, note, data)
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
		return fakeNote(account)
	}
	got, err := bounded(func() ([]byte, error) { return note(account) })
	return string(got), err
}

// Delete removes the item of account; no item is not an error.
func Delete(account string) error {
	if testing.Testing() {
		return fakeDelete(account)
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
func fakeItem(account string) (string, error) {
	dir, err := filepath.EvalSymlinks(os.Getenv("PORTTY_TEST_SSH_DIR"))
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

func fakeRead(account string) ([]byte, error) {
	file, err := fakeItem(account)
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

func fakeNote(account string) (string, error) {
	file, err := fakeItem(account)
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

func fakeWrite(account, note string, data []byte) error {
	file, err := fakeItem(account)
	if err != nil {
		return err
	}
	if err := os.WriteFile(noteFile(file), []byte(note), 0o600); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

func fakeDelete(account string) error {
	file, err := fakeItem(account)
	if err != nil {
		return err
	}
	for _, f := range []string{file, noteFile(file)} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
