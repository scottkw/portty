package keychain

import (
	"bytes"
	"testing"
)

// The items of iCloud Keychain, which all the user's Macs share. They have a service name of their own
// and are in the other keychain than today's items, so neither side ever finds the other's.
//
// A write that succeeds says nothing about syncing: it also succeeds with iCloud Keychain off.
const (
	syncedService = "app.portty.Portty.ssh.synced"
	syncedGroup   = "S2K7P43927.app.portty.Portty" // build/entitlements.plist
)

// ReadSynced returns the secret data of account's item in iCloud Keychain. Every call here can also
// fail with ErrNoAccess.
func ReadSynced(account string) ([]byte, error) {
	if testing.Testing() {
		return fakeSynced.read(account)
	}
	return bounded(func() ([]byte, error) { return readSynced(account) })
}

// WriteSynced adds the item, or replaces its data and note, on all the user's Macs. The note is
// readable without the secret, so it never holds any of it.
func WriteSynced(account, note string, data []byte) error {
	if testing.Testing() {
		return fakeSynced.write(account, note, data)
	}
	data = bytes.Clone(data) // as in Write
	_, err := bounded(func() ([]byte, error) {
		defer clear(data)
		return nil, writeSynced(account, note, data)
	})
	return err
}

// NoteSynced returns the note of the item without reading its data; ErrNotFound without an item.
func NoteSynced(account string) (string, error) {
	if testing.Testing() {
		return fakeSynced.note(account)
	}
	got, err := bounded(func() ([]byte, error) { return noteSynced(account) })
	return string(got), err
}

// DeleteSynced removes the item on all the user's Macs; no item is not an error.
func DeleteSynced(account string) error {
	if testing.Testing() {
		return fakeSynced.remove(account)
	}
	_, err := bounded(func() ([]byte, error) { return nil, removeSynced(account) })
	return err
}
