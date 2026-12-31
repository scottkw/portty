//go:build vmpreview

package keychain

// VM-only stand-in for iCloud Keychain (Phase 32, M-292 and M-293): it takes the place of
// synced_darwin.go, and two guests share its folder. Never in a release build, for the reasons in
// updates_vmpreview.go. The secrets in it are ones made up for the check.
//
// keychain/ITEM is one item; late/HOSTNAME/ITEM hides it from that Mac (icloud_vmpreview.go).

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const vmCloudDir = "/Volumes/My Shared Files/icloud"

type vmItem struct {
	Note string `json:"note"`
	Data []byte `json:"data"`
}

func vmFile(account string) string { return filepath.Join(vmCloudDir, "keychain", account) }

func vmRead(account string) (vmItem, error) {
	var item vmItem
	host, _ := os.Hostname()
	if _, err := os.Stat(filepath.Join(vmCloudDir, "late", host, account)); err == nil {
		return item, ErrNotFound
	}
	b, err := os.ReadFile(vmFile(account))
	switch {
	case errors.Is(err, os.ErrNotExist):
		if _, err := os.Stat(filepath.Dir(vmFile(account))); err != nil {
			return item, ErrNoAccess
		}
		return item, ErrNotFound
	case err != nil:
		return item, fmt.Errorf("%w (%v)", ErrUnusable, err)
	}
	return item, json.Unmarshal(b, &item)
}

func readSynced(account string) ([]byte, error) {
	item, err := vmRead(account)
	return item.Data, err
}

func noteSynced(account string) ([]byte, error) {
	item, err := vmRead(account)
	return []byte(item.Note), err
}

func writeSynced(account, note string, data []byte) error {
	b, err := json.Marshal(vmItem{note, data})
	if err != nil {
		return err
	}
	part := filepath.Join(vmCloudDir, "keychain", "."+account)
	return errors.Join(os.WriteFile(part, b, 0o600), os.Rename(part, vmFile(account)))
}

func removeSynced(account string) error {
	if _, err := vmRead(account); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil // a Mac that hasn't got it yet removes nothing
		}
		return err
	}
	return os.Remove(vmFile(account))
}
