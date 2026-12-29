package sftptab

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// local is this Mac's side. dir is the home folder it was given.
type local struct{ dir string }

func (l local) home() (string, error)      { return l.dir, nil }
func (local) join(dir, name string) string { return filepath.Join(dir, name) }
func (local) parent(dir string) string     { return filepath.Dir(dir) }

func (local) stat(path string) (fs.FileInfo, error)  { return os.Stat(path) }
func (local) lstat(path string) (fs.FileInfo, error) { return os.Lstat(path) }
func (local) readlink(path string) (string, error)   { return os.Readlink(path) }

func (local) place(dir string) (place, error) {
	p, err := openMacPlace(dir)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// inside compares the folders themselves: a path can be written in other capitals.
func (local) inside(dir, item string) (bool, error) {
	is, err := os.Lstat(item)
	if err != nil {
		return false, err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return false, err
	}
	for {
		at, err := os.Stat(dir)
		if err != nil || os.SameFile(is, at) {
			return err == nil, err
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false, nil
		}
		dir = up
	}
}

func (local) list(dir string) (items []fs.FileInfo, more bool, err error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	found, err := f.ReadDir(maxItems + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	if more = len(found) > maxItems; more {
		found = found[:maxItems]
	}
	for _, e := range found {
		info, err := e.Info() // lstat
		switch {
		case err == nil:
			items = append(items, info)
		case !errors.Is(err, fs.ErrNotExist): // else it went away in between
			items = append(items, unread{e})
		}
	}
	return items, more, nil
}

// unread is an item macOS names but doesn't describe, such as the place of a
// network disk that is gone. One of them must not keep the whole folder shut.
type unread struct{ fs.DirEntry }

func (u unread) Mode() fs.FileMode { return u.Type() }
func (unread) Size() int64         { return 0 }
func (unread) ModTime() time.Time  { return time.Time{} }
func (unread) Sys() any            { return nil }
