package sftptab

// The folders last used for a server, on both sides. They are paths of this Mac
// and of its connections, and stay on it: Phase 32 must not sync this file.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"unicode/utf8"
)

// lastFolders is connection, side, path.
type lastFolders map[string]map[string]string

// folders reads the file; one that can't be read is as good as none. t.mu is held.
func (t *Tabs) folders() lastFolders {
	all := lastFolders{}
	b, err := os.ReadFile(t.File)
	if err == nil {
		err = json.Unmarshal(b, &all)
	}
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("sftp: the last folders can't be read: %s", reason(err))
		}
		return lastFolders{}
	}
	return all
}

// write replaces the file. t.mu is held.
func (t *Tabs) write(all lastFolders) {
	b, err := json.Marshal(all)
	if err == nil {
		tmp := t.File + ".tmp"
		if err = os.WriteFile(tmp, b, 0o600); err == nil {
			err = os.Rename(tmp, t.File)
		}
	}
	if err != nil {
		log.Printf("sftp: the last folders can't be saved: %s", reason(err))
	}
}

func (t *Tabs) last(key, side string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.File == "" {
		return ""
	}
	return t.folders()[key][side]
}

// remember keeps dir as the folder to start in next time.
func (t *Tab) remember(side, dir string) {
	tabs := t.tabs
	tabs.mu.Lock()
	defer tabs.mu.Unlock()
	if tabs.File == "" || tabs.forgot[t.key] || !utf8.ValidString(dir) { // JSON would change other bytes
		return
	}
	all := tabs.folders()
	if all[t.key][side] == dir {
		return
	}
	if all[t.key] == nil {
		all[t.key] = map[string]string{}
	}
	all[t.key][side] = dir
	tabs.write(all)
}

// Forget drops what is kept for a deleted connection. Its open tabs go on.
func (t *Tabs) Forget(key string) {
	t.markGone()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.forgot == nil {
		t.forgot = map[string]bool{}
	}
	t.forgot[key] = true
	if t.File == "" {
		return
	}
	if all := t.folders(); all[key] != nil {
		delete(all, key)
		t.write(all)
	}
}
