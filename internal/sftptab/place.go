package sftptab

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"

	"github.com/scottkw/portty/internal/updater"
)

// place is one folder that is written into. Every name is a single checked part
// of a path.
type place interface {
	lstat(name string) (seen, error)
	// spelling is the name as the folder has it, for the page only: a disk can
	// treat other capitals or another form of an accent as the same name.
	spelling(name string) string
	// follow is where a replacement of was goes: its own folder and name, or those
	// of the file a server's link leads to.
	follow(name string, was seen) (place, string)
	// create makes an empty file only when nothing has the name (errExists), gives
	// it a download's mark on the Mac, then its permissions: mode as it is when
	// exact, else less what the umask withholds. With a file and an error, the file
	// was made and isn't fit for use.
	create(name string, mode fs.FileMode, exact bool) (partFile, error)
	commitNew(part, name string) error // errExists when something has the name by now
	swaps() bool                       // whether swap works here
	swap(part, name string) error      // in one step; errNoSwap when the server can't
	remove(name string) error
	free() (int64, error) // bytes left, to tell "the disk is full" from other failures
	close()
}

// partFile is an open file that is written.
type partFile interface {
	io.Writer
	Sync() error
	Close() error
}

// seen is what has a name, as a question shows it. Right before a replacement
// it is compared as a whole.
type seen struct {
	kind  string // as in Item
	size  int64
	time  int64       // Unix nanoseconds; a server gives whole seconds
	mode  fs.FileMode // the permission bits, special ones included
	owner uint32      // on the server; 0 also when it sends none
	link  string      // where a link points to, as it says
	leads bool        // a link to a file; size and time are that file's, on the server mode and owner too
	file  string      // on the server: the full path of that file
}

// replaceable reports whether a file may take its place.
func (s seen) replaceable() bool { return s.kind == "file" || s.leads }

var (
	errExists  = errors.New("something already has this name")
	errChanged = errors.New("something else has the name than before")
	errNoSwap  = errors.New("the server can't swap a file in one step")
	errName    = errors.New("the name can't be used")
)

// lookAt is info as a question shows it.
func lookAt(info fs.FileInfo) seen {
	s := seen{kind: kind(info.Mode()), size: info.Size(), time: info.ModTime().UnixNano()}
	s.mode = permissions(info) | info.Mode()&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky)
	if stat, ok := info.Sys().(*sftp.FileStat); ok {
		s.owner = stat.UID
	}
	return s
}

// permissions are the rwx bits. A server that sends none gets the narrow answer.
func permissions(info fs.FileInfo) fs.FileMode {
	if stat, ok := info.Sys().(*sftp.FileStat); ok && stat.Mode == 0 {
		return 0o600
	}
	return info.Mode().Perm()
}

// check refuses names that could lead out of the folder.
func check(names ...string) error {
	for _, name := range names {
		if !usable(name) {
			return errName
		}
	}
	return nil
}

// spelled is the spelling of name among items: its own, one in other capitals, or
// that of an item same takes for it.
func spelled(name string, items []fs.FileInfo, same func(fs.FileInfo) bool) string {
	folded, other := "", ""
	for _, i := range items {
		switch {
		case i.Name() == name:
			return name
		case !same(i):
		case strings.EqualFold(i.Name(), name):
			folded = i.Name()
		default:
			other = i.Name()
		}
	}
	for _, found := range []string{folded, other} {
		if found != "" {
			return found
		}
	}
	return name
}

// macPlace is a folder of this Mac. It stays the folder it was opened as,
// whatever happens to its path meanwhile.
type macPlace struct {
	root *os.Root
	dir  *os.File // the same folder, for the calls os.Root doesn't have
}

func openMacPlace(dir string) (*macPlace, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	f, err := root.Open(".")
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return &macPlace{root, f}, nil
}

func (p *macPlace) close() {
	_ = p.dir.Close()
	_ = p.root.Close()
}

func (p *macPlace) fd() int { return int(p.dir.Fd()) }

// macUmask is what this Mac withholds from new files, read before anything runs
// beside it: the only way to read it sets it.
var macUmask = func() fs.FileMode {
	mask := syscall.Umask(0o077)
	syscall.Umask(mask)
	return fs.FileMode(mask)
}()

// What a disk can refuse, for tests.
var (
	fsetxattr  = unix.Fsetxattr
	renameExcl = func(dir int, part, name string) error {
		return unix.RenameatxNp(dir, part, dir, name, unix.RENAME_EXCL)
	}
)

func (p *macPlace) lstat(name string) (seen, error) {
	if err := check(name); err != nil {
		return seen{}, err
	}
	info, err := p.root.Lstat(name)
	if err != nil {
		return seen{}, err
	}
	s := lookAt(info)
	if s.kind != "link" {
		return s, nil
	}
	if s.link, err = p.root.Readlink(name); err != nil {
		return seen{}, err
	}
	var to unix.Stat_t // os.Root follows no link that leads out of the folder
	if unix.Fstatat(p.fd(), name, &to, 0) == nil && to.Mode&unix.S_IFMT == unix.S_IFREG {
		s.leads, s.size, s.time = true, to.Size, to.Mtim.Nano()
	}
	return s, nil
}

func (p *macPlace) spelling(name string) string {
	if check(name) != nil {
		return name
	}
	info, err := p.root.Lstat(name)
	if err != nil {
		return name
	}
	dir, err := p.root.Open(".") // a handle of its own: reading moves it on
	if err != nil {
		return name
	}
	defer dir.Close()
	items, _ := dir.Readdir(-1)
	return spelled(name, items, func(i fs.FileInfo) bool { return os.SameFile(info, i) })
}

// follow: a link on the Mac is replaced itself.
func (p *macPlace) follow(name string, _ seen) (place, string) { return p, name }

func (p *macPlace) create(name string, mode fs.FileMode, exact bool) (partFile, error) {
	if err := check(name); err != nil {
		return nil, err
	}
	f, err := p.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	switch {
	case errors.Is(err, fs.ErrExist):
		return nil, errExists
	case err != nil:
		return nil, err
	}
	if !exact {
		mode &^= macUmask
	}
	// macOS refuses the mark on a file that can't be written, so it comes first.
	err = fsetxattr(int(f.Fd()), updater.QuarantineAttr, []byte(updater.QuarantineFlag(time.Now())), 0)
	if err == nil {
		err = f.Chmod(mode.Perm())
	}
	return f, err
}

func (p *macPlace) commitNew(part, name string) error {
	if err := check(part, name); err != nil {
		return err
	}
	switch err := renameExcl(p.fd(), part, name); {
	case errors.Is(err, unix.EEXIST):
		return errExists
	case errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EOPNOTSUPP), errors.Is(err, unix.EINVAL):
		return p.claim(part, name)
	default:
		return err
	}
}

// claim is commitNew on a disk without RENAME_EXCL: an empty file takes the name,
// and the part takes its place. A crash in between can leave the empty file.
func (p *macPlace) claim(part, name string) error {
	f, err := p.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	switch {
	case errors.Is(err, fs.ErrExist):
		return errExists
	case err != nil:
		return err
	}
	mine, statErr := f.Stat()
	_ = f.Close()
	if err = unix.Renameat(p.fd(), part, p.fd(), name); err != nil && statErr == nil {
		if now, lerr := p.root.Lstat(name); lerr == nil && os.SameFile(mine, now) && now.Size() == 0 {
			_ = p.remove(name)
		}
	}
	return err
}

func (p *macPlace) swaps() bool { return true }

func (p *macPlace) swap(part, name string) error {
	if err := check(part, name); err != nil {
		return err
	}
	return unix.Renameat(p.fd(), part, p.fd(), name)
}

// remove never removes a folder, which os.Root would.
func (p *macPlace) remove(name string) error {
	if err := check(name); err != nil {
		return err
	}
	return unix.Unlinkat(p.fd(), name, 0)
}

func (p *macPlace) free() (int64, error) {
	var disk unix.Statfs_t
	err := unix.Fstatfs(p.fd(), &disk)
	return int64(disk.Bavail) * int64(disk.Bsize), err
}

// serverPlace is a folder of the server. SFTP knows no handle of a folder, so it
// is the full path: whoever may change the folders above it on the server decides
// where that leads.
type serverPlace struct {
	remote
	dir string
}

func (p serverPlace) close() {}

func (p serverPlace) at(name string) string { return path.Join(p.dir, name) }

func (p serverPlace) lstat(name string) (seen, error) {
	if err := check(name); err != nil {
		return seen{}, err
	}
	info, err := p.remote.lstat(p.at(name))
	if err != nil {
		return seen{}, err
	}
	s := lookAt(info)
	if s.kind != "link" {
		return s, nil
	}
	if s.link, err = p.readlink(p.at(name)); err != nil {
		return seen{}, err
	}
	real, err := p.client.RealPath(p.at(name))
	if err != nil {
		err = said(err)
	} else {
		info, err = p.remote.lstat(real)
	}
	switch {
	case errors.Is(err, errLost):
		return seen{}, err
	case err != nil: // it leads nowhere, or where this user can't go
		return s, nil
	}
	// A server that doesn't resolve links answers with a link again.
	if to := lookAt(info); to.kind == "file" && path.IsAbs(real) {
		to.kind, to.link, to.leads, to.file = "link", s.link, true, path.Clean(real)
		return to, nil
	}
	return s, nil
}

func (p serverPlace) spelling(name string) string {
	if check(name) != nil {
		return name
	}
	info, err := p.remote.lstat(p.at(name))
	if err != nil {
		return name
	}
	items, err := p.client.ReadDir(p.dir)
	if err != nil {
		return name
	}
	// SFTP doesn't say which file it is, so one that looks the same has to do.
	want := lookAt(info)
	return spelled(name, items, func(i fs.FileInfo) bool { return lookAt(i) == want })
}

func (p serverPlace) follow(name string, was seen) (place, string) {
	if was.file == "" {
		return p, name
	}
	return serverPlace{p.remote, path.Dir(was.file)}, path.Base(was.file)
}

// create leaves an empty file with the server's own default mode for a round trip:
// the library can't send one along.
func (p serverPlace) create(name string, mode fs.FileMode, exact bool) (partFile, error) {
	if err := check(name); err != nil {
		return nil, err
	}
	f, err := p.client.OpenFile(p.at(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		if err = said(err); !errors.Is(err, errLost) && p.has(name) { // SFTP has no word for it
			err = errExists
		}
		return nil, err
	}
	file := serverFile{f, p.flushes()}
	first := p.first.Load()
	if first == nil {
		info, err := file.Stat()
		if err != nil {
			return file, err
		}
		first = &info
		p.first.CompareAndSwap(nil, first)
	}
	if !exact {
		// What it gave to a file it made with every read and write bit, and execute
		// wherever that can be read.
		allowed := permissions(*first)
		mode &= allowed | allowed&0o444>>2
	}
	return file, said(f.Chmod(mode.Perm()))
}

// has reports whether something has the name for certain.
func (p serverPlace) has(name string) bool {
	_, err := p.remote.lstat(p.at(name))
	return err == nil
}

// commitNew looks, then uses SFTP's plain rename. OpenSSH does that with a hard
// link, which fails when the name exists. Another server may overwrite a file that
// appears between the two; SFTP has no better request.
func (p serverPlace) commitNew(part, name string) error {
	if err := check(part, name); err != nil {
		return err
	}
	if _, err := p.remote.lstat(p.at(name)); err == nil {
		return errExists
	} else if !gone(err) {
		return err
	}
	err := p.client.Rename(p.at(part), p.at(name))
	switch {
	case err == nil:
		return nil
	case !answered(err):
		return unanswered{said(err)}
	case p.has(name):
		return errExists
	}
	return said(err)
}

// unanswered is the error of a rename that was sent, so it may have been done.
type unanswered struct{ error }

func (u unanswered) Unwrap() error { return u.error }

func (p serverPlace) swaps() bool {
	_, ok := p.client.HasExtension("posix-rename@openssh.com")
	return ok
}

func (p serverPlace) swap(part, name string) error {
	if err := check(part, name); err != nil {
		return err
	}
	if !p.swaps() {
		return errNoSwap
	}
	return said(p.client.PosixRename(p.at(part), p.at(name)))
}

func (p serverPlace) remove(name string) error {
	if err := check(name); err != nil {
		return err
	}
	return said(p.client.Remove(p.at(name)))
}

func (p serverPlace) free() (int64, error) {
	disk, err := p.client.StatVFS(p.dir)
	if err != nil {
		return 0, said(err)
	}
	return int64(disk.Bavail * disk.Frsize), nil
}
