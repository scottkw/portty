//go:build vmpreview

// VM-only stand-in for iCloud's key-value storage (Phase 32, M-291 to M-294): two guests share one
// folder of the host. Never in a release build, for the reasons in updates_vmpreview.go; what it shows
// says nothing about Apple's half.
//
// The folder is fixed. kvs/KEY is one key, "account" the Apple Account. late/HOSTNAME/KEY hides a key from
// that Mac, and late/HOSTNAME/notice holds its notices back. Without the folder there is no iCloud.

package main

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/scottkw/portty/internal/cloudsync"
)

const vmCloudDir = "/Volumes/My Shared Files/icloud"

func init() { macStore = vmStore{} }

type vmStore struct{}

func vmLate(name string) bool {
	host, _ := os.Hostname()
	_, err := os.Stat(filepath.Join(vmCloudDir, "late", host, name))
	return err == nil
}

func (vmStore) Account() []byte {
	b, _ := os.ReadFile(filepath.Join(vmCloudDir, "account"))
	return b
}

func (s vmStore) SameAccount(saved []byte) bool {
	now := s.Account()
	return len(now) > 0 && bytes.Equal(now, saved)
}

func (s vmStore) HasCopy() bool {
	all, _, _ := s.Read()
	for key := range all {
		if cloudsync.ConnectionKey(key) {
			return true
		}
	}
	return false
}

func (vmStore) Read() (map[string]string, []string, error) {
	files, err := os.ReadDir(filepath.Join(vmCloudDir, "kvs"))
	if err != nil {
		return nil, nil, errNoICloud
	}
	all := map[string]string{}
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".") || vmLate(f.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(vmCloudDir, "kvs", f.Name()))
		if errors.Is(err, os.ErrNotExist) {
			continue // the other Mac has just removed it
		} else if err != nil {
			return nil, nil, errNoICloud
		}
		all[f.Name()] = string(b)
	}
	return all, nil, nil
}

func (s vmStore) Write(set map[string]string, remove []string) error {
	if len(s.Account()) == 0 {
		return errNoICloud
	}
	for key, value := range set {
		file := filepath.Join(vmCloudDir, "kvs", key)
		part := filepath.Join(filepath.Dir(file), "."+key)
		if err := errors.Join(os.WriteFile(part, []byte(value), 0o600), os.Rename(part, file)); err != nil {
			return errNoICloud
		}
	}
	for _, key := range remove {
		if err := os.Remove(filepath.Join(vmCloudDir, "kvs", key)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errNoICloud
		}
	}
	return nil
}

// Start gives the first notice after two seconds, as the end of the first download, and then one for
// each change, this Mac's own ones too.
func (s vmStore) Start(notice func(reason int)) {
	go func() {
		var seen map[string]string
		account := s.Account()
		for ; ; time.Sleep(2 * time.Second) {
			if now := s.Account(); !bytes.Equal(now, account) {
				account = now
				notice(cloudsync.NoticeIdentity)
			}
			if vmLate("notice") {
				continue
			}
			if now, _, err := s.Read(); err == nil && (seen == nil || !maps.Equal(now, seen)) {
				seen = now
				notice(0)
			}
		}
	}()
}
