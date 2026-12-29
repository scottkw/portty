package sftptab

import (
	"errors"
	"io/fs"

	"github.com/pkg/sftp"
)

var (
	errNoMode = errors.New("the server doesn't say which permissions it has")
	errMask   = errors.New("only read, write and execute can change")
)

// SetPermissions switches permission bits of items of a folder on show on the server on (set)
// and off (clear), one by one; all other bits stay as they are by then. Links are left out:
// they have none. The Problem is the first one's.
//
// SFTP changes what a name leads to, and asks and changes in two steps: something that takes
// the name in between gets the bits, and of a link its target.
func (t *Tab) SetPermissions(in int, items []int, set, clear uint32) Changed {
	return t.changing(Server, in, func(_ *pane, f *folder, in place) Changed {
		if (set|clear)&^uint32(fs.ModePerm) != 0 || set&clear != 0 {
			return Changed{Problem: failed(errMask, ""), Failed: len(items)}
		}
		var changing []entry
		for _, id := range items {
			item, ok := f.items[id]
			if !ok {
				return Changed{Problem: failed(errGone, ""), Failed: len(items)}
			}
			if item.kind != "link" {
				changing = append(changing, item)
			}
		}
		var c Changed
		for i, item := range changing {
			err := in.(serverPlace).chmod(item, fs.FileMode(set), fs.FileMode(clear))
			if err == nil {
				continue
			}
			if c.Failed++; c.Failed == 1 {
				c.Problem = failed(err, item.name)
			}
			if errors.Is(err, errLost) {
				c.Failed += len(changing) - i - 1
				break
			}
		}
		if c.Failed < len(changing) {
			t.changedIn(Server, f.path)
		}
		return c
	})
}

func (p serverPlace) chmod(item entry, set, clear fs.FileMode) error {
	info, err := p.remote.lstat(p.at(item.name))
	if err != nil {
		return err
	}
	if stat, ok := info.Sys().(*sftp.FileStat); !ok || stat.Mode == 0 {
		return errNoMode
	}
	mode := info.Mode()
	if kind(mode) != item.kind {
		return errTaken
	}
	if to := mode&^clear | set; to != mode {
		return said(p.client.Chmod(p.at(item.name), to))
	}
	return nil
}
