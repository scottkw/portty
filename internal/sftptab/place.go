package sftptab

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"

	"github.com/scottkw/portty/internal/updater"
)

// place is one folder that is read or written into. Every name is a single checked
// part of a path.
type place interface {
	// sub is the folder that the names lead to, one inside the other and never
	// through a link: errMoved when one of them isn't a folder.
	sub(names ...string) (place, error)
	same() error                                      // whether it is still the folder that sub found
	real() string                                     // its full path without links, as far as that can be known
	items(ctx context.Context) ([]fs.FileInfo, error) // links as links
	open(name string) (openFile, fs.FileInfo, error)  // a file, never through a link
	// mkdir makes a folder only when nothing has the name (errExists), and gives it a
	// download's mark on the Mac. all is mode less what the umask withholds; until
	// setMode the folder has that and everything for its owner, so it can be filled.
	mkdir(name string, mode fs.FileMode) (all fs.FileMode, err error)
	setMode(name string, mode fs.FileMode) error // of a folder
	rmdir(name string) error                     // an empty folder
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
	// bring is commitNew for an item of any kind out of from, a folder of the same side.
	bring(from place, item, name string) error
	swaps() bool                  // whether swap works here
	swap(part, name string) error // in one step; errNoSwap when the server can't
	remove(name string) error
	free() (int64, error) // bytes left, to tell "the disk is full" from other failures
	close()
}

// openFile is a source that is closed when it was copied.
type openFile interface {
	source
	io.Closer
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
	group uint32      // the same
	bare  bool        // the server doesn't say which permissions it has; mode is the narrow guess
	link  string      // where a link points to, as it says
	leads bool        // a link to a file; size and time are that file's, on the server mode and owner too
	file  string      // on the server: the full path of that file
}

// replaceable reports whether a file may take its place.
func (s seen) replaceable() bool { return s.kind == "file" || s.leads }

var (
	errExists   = errors.New("something already has this name")
	errChanged  = errors.New("something else has the name than before")
	errNoSwap   = errors.New("the server can't swap a file in one step")
	errName     = errors.New("the name can't be used")
	errIsLink   = errors.New("links aren't copied")
	errNotAFile = errors.New("it isn't a file or a folder")
)

// isFile is why what has this mode can't be copied as a file.
func isFile(mode fs.FileMode) error {
	switch kind(mode) {
	case "link":
		return errIsLink
	case "folder":
		return errMoved
	case "other":
		return errNotAFile
	}
	return nil
}

// lookAt is info as a question shows it.
func lookAt(info fs.FileInfo) seen {
	s := seen{kind: kind(info.Mode()), size: info.Size(), time: info.ModTime().UnixNano()}
	s.mode = permissions(info) | info.Mode()&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky)
	if stat, ok := info.Sys().(*sftp.FileStat); ok {
		s.owner, s.group, s.bare = stat.UID, stat.GID, stat.Mode == 0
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

// real asks for the path of the open folder, which also has the disk's own form of accents.
func (p *macPlace) real() string {
	var full [unix.PathMax]byte
	if _, _, no := unix.Syscall(unix.SYS_FCNTL, uintptr(p.fd()), unix.F_GETPATH, uintptr(unsafe.Pointer(&full))); no != 0 {
		return p.root.Name()
	}
	return unix.ByteSliceToString(full[:])
}

func (p *macPlace) sub(names ...string) (place, error) {
	at := p
	for _, name := range names {
		next, err := at.into(name)
		if at != p {
			at.close()
		}
		if err != nil {
			return nil, err
		}
		at = next
	}
	return at, nil
}

// into opens a folder of p. os.Root would follow a link that stays inside, so what is
// open then must be what was looked at.
func (p *macPlace) into(name string) (*macPlace, error) {
	if err := check(name); err != nil {
		return nil, err
	}
	was, err := p.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !was.IsDir() {
		return nil, errMoved
	}
	root, err := p.root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	dir, err := root.Open(".")
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	in := &macPlace{root, dir}
	if now, err := dir.Stat(); err != nil || !os.SameFile(was, now) {
		in.close()
		return nil, errMoved
	}
	return in, nil
}

func (p *macPlace) same() error { return nil }

func (p *macPlace) items(ctx context.Context) (all []fs.FileInfo, err error) {
	dir, err := p.root.Open(".") // a handle of its own: reading moves it on
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	for ctx.Err() == nil {
		names, err := dir.Readdirnames(1000)
		for _, name := range names {
			switch info, err := p.root.Lstat(name); {
			case err == nil:
				all = append(all, info)
			case !gone(err):
				all = append(all, undescribed(name))
			}
		}
		if err == io.EOF {
			return all, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, ctx.Err()
}

// undescribed is an item that macOS names but doesn't describe. It counts as a file,
// so opening it says why.
type undescribed string

func (u undescribed) Name() string     { return string(u) }
func (undescribed) Size() int64        { return 0 }
func (undescribed) Mode() fs.FileMode  { return 0 }
func (undescribed) ModTime() time.Time { return time.Time{} }
func (undescribed) IsDir() bool        { return false }
func (undescribed) Sys() any           { return nil }

func (p *macPlace) open(name string) (openFile, fs.FileInfo, error) {
	if err := check(name); err != nil {
		return nil, nil, err
	}
	info, err := p.root.Lstat(name)
	if err == nil {
		err = isFile(info.Mode())
	}
	if err != nil {
		return nil, nil, err
	}
	// A pipe or a link that took the name just now must not hold this back or lead away.
	fd, err := unix.Openat(p.fd(), name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	_ = unix.SetNonblock(fd, false)
	return os.NewFile(uintptr(fd), name), info, nil
}

func (p *macPlace) mkdir(name string, mode fs.FileMode) (fs.FileMode, error) {
	if err := check(name); err != nil {
		return 0, err
	}
	err := p.root.Mkdir(name, 0o700)
	switch {
	case errors.Is(err, fs.ErrExist):
		return 0, errExists
	case err != nil:
		return 0, err
	}
	mode = mode.Perm() &^ macUmask
	in, err := p.into(name)
	if err == nil {
		defer in.close()
		if err = in.mark(in.dir); err == nil {
			err = in.dir.Chmod(mode | 0o700)
		}
	}
	if err != nil {
		_ = p.rmdir(name)
	}
	return mode, err
}

// mark gives f the mark of a download.
func (*macPlace) mark(f *os.File) error {
	return fsetxattr(int(f.Fd()), updater.QuarantineAttr, []byte(updater.QuarantineFlag(time.Now())), 0)
}

func (p *macPlace) setMode(name string, mode fs.FileMode) error {
	in, err := p.into(name)
	if err != nil {
		return err
	}
	defer in.close()
	return in.dir.Chmod(mode.Perm())
}

func (p *macPlace) rmdir(name string) error {
	if err := check(name); err != nil {
		return err
	}
	return unix.Unlinkat(p.fd(), name, unix.AT_REMOVEDIR)
}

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
	renameExcl = func(from int, item string, to int, name string) error {
		return unix.RenameatxNp(from, item, to, name, unix.RENAME_EXCL)
	}
	renameat = unix.Renameat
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
	if err = p.mark(f); err == nil {
		err = f.Chmod(mode.Perm())
	}
	return f, err
}

func (p *macPlace) commitNew(part, name string) error { return p.bring(p, part, name) }

func (p *macPlace) bring(from place, item, name string) error {
	if err := check(item, name); err != nil {
		return err
	}
	old := from.(*macPlace)
	switch err := renameExcl(old.fd(), item, p.fd(), name); {
	case errors.Is(err, unix.EEXIST):
		return errExists
	case errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EOPNOTSUPP), errors.Is(err, unix.EINVAL):
		return p.claim(old, item, name)
	default:
		return err
	}
}

// claim is bring on a disk without RENAME_EXCL: an empty file takes the name, for a
// folder an empty folder, and the item takes its place. macOS puts a folder only in the
// place of one that is still empty. A crash in between can leave the claim.
func (p *macPlace) claim(from *macPlace, item, name string) error {
	is, err := from.root.Lstat(item)
	if err != nil {
		return err
	}
	var mine fs.FileInfo // the claim; nil when it couldn't be looked at
	if is.IsDir() {
		if err = p.root.Mkdir(name, 0o700); err == nil {
			mine, _ = p.root.Lstat(name)
		}
	} else {
		var f *os.File
		if f, err = p.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); err == nil {
			mine, _ = f.Stat()
			_ = f.Close()
		}
	}
	switch {
	case errors.Is(err, fs.ErrExist):
		return errExists
	case err != nil:
		return err
	}
	if err = renameat(from.fd(), item, p.fd(), name); err == nil {
		return nil
	}
	if now, lerr := p.root.Lstat(name); mine != nil && lerr == nil && os.SameFile(mine, now) {
		if now.IsDir() {
			_ = p.rmdir(name) // refused when something is in it by now
		} else if now.Size() == 0 {
			_ = p.remove(name)
		}
	}
	if errors.Is(err, unix.ENOTEMPTY) {
		err = errExists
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
// where that leads. For the folders of a transfer Portty looks right before each
// step that none has become a link, which leaves them an instant.
type serverPlace struct {
	remote
	dir  string
	deep int // how many folders at the end of dir may be no links
}

// maxPath is the longest path a real server takes. One that names folders inside
// folders without end is cut short by it.
const maxPath = 4096

func (p serverPlace) close() {}

func (p serverPlace) at(name string) string { return path.Join(p.dir, name) }

func (p serverPlace) sub(names ...string) (place, error) {
	if err := check(names...); err != nil {
		return nil, err
	}
	p.dir, p.deep = path.Join(append([]string{p.dir}, names...)...), p.deep+len(names)
	if len(p.dir) > maxPath {
		return nil, syscall.ENAMETOOLONG
	}
	if err := p.same(); err != nil {
		return nil, err
	}
	return p, nil
}

// same asks about all the folders at once.
func (p serverPlace) same() error {
	errs := make([]error, p.deep)
	var asking sync.WaitGroup
	dir := p.dir
	for i := p.deep - 1; i >= 0; i-- {
		at := dir
		asking.Go(func() {
			info, err := p.remote.lstat(at)
			if err == nil && !info.IsDir() {
				err = errMoved
			}
			errs[i] = err
		})
		dir = path.Dir(dir)
	}
	asking.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (p serverPlace) real() string {
	if full, err := p.client.RealPath(p.dir); err == nil && path.IsAbs(full) {
		return full
	}
	return p.dir
}

func (p serverPlace) items(ctx context.Context) ([]fs.FileInfo, error) {
	items, err := p.client.ReadDirContext(ctx, p.dir)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return items, said(err)
}

func (p serverPlace) open(name string) (openFile, fs.FileInfo, error) {
	if err := check(name); err != nil {
		return nil, nil, err
	}
	info, err := p.remote.lstat(p.at(name))
	if err == nil {
		err = isFile(info.Mode())
	}
	if err != nil {
		return nil, nil, err
	}
	f, err := p.remote.open(p.at(name))
	if err != nil {
		return nil, nil, err
	}
	return f, info, nil
}

// mkdir: the library can't send the permissions along, so the server gives its own,
// which show what its umask allows.
func (p serverPlace) mkdir(name string, mode fs.FileMode) (fs.FileMode, error) {
	if err := check(name); err != nil {
		return 0, err
	}
	if err := said(p.client.Mkdir(p.at(name))); err != nil {
		if !errors.Is(err, errLost) && p.has(name) { // SFTP has no word for it
			err = errExists
		}
		return 0, err
	}
	now, err := p.lstat(name)
	mode &= now.mode.Perm()
	if want := mode | 0o700; err == nil && want != now.mode.Perm() {
		err = p.setMode(name, want)
	}
	if err != nil && !errors.Is(err, errLost) {
		_ = p.rmdir(name)
	}
	return mode, err
}

func (p serverPlace) setMode(name string, mode fs.FileMode) error {
	now, err := p.lstat(name)
	switch {
	case err != nil:
		return err
	case now.kind != "folder":
		return errMoved
	}
	return said(p.client.Chmod(p.at(name), mode.Perm()|now.mode&^fs.ModePerm))
}

func (p serverPlace) rmdir(name string) error {
	if err := check(name); err != nil {
		return err
	}
	return said(p.client.RemoveDirectory(p.at(name)))
}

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
	return serverPlace{remote: p.remote, dir: path.Dir(was.file)}, path.Base(was.file)
}

// create leaves an empty file with the server's own default mode for a round trip:
// the library can't send one along.
func (p serverPlace) create(name string, mode fs.FileMode, exact bool) (partFile, error) {
	if err := check(name); err != nil {
		return nil, err
	}
	f, err := p.client.OpenFile(p.at(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		if err = said(err); !mayBe(err) && p.has(name) { // SFTP has no word for it
			err = errExists
		}
		return nil, err
	}
	file := serverFile{f, p.flushes()}
	like := p.made.Load()
	if like == nil || like.dir != p.dir {
		info, err := file.Stat()
		if err != nil {
			return file, err
		}
		like = &made{p.dir, info}
		p.made.Store(like)
	}
	if !exact {
		// What it gave to a file it made with every read and write bit, and execute
		// wherever that can be read.
		allowed := permissions(like.info)
		mode &= allowed | allowed&0o444>>2
	}
	return file, said(f.Chmod(mode.Perm()))
}

// own gives a part file the owner and the group of the file it is to replace, unless it has them.
func (f serverFile) own(was seen) error {
	has := func() (bool, error) {
		info, err := f.Stat()
		if err != nil {
			return false, err
		}
		now := lookAt(info)
		return now.owner == was.owner && now.group == was.group, nil
	}
	ok, err := has()
	if ok || err != nil {
		return err
	}
	if err = said(f.Chown(int(was.owner), int(was.group))); err == nil {
		ok, err = has() // before a byte is in it that a wrong group could read
	}
	if !ok && !mayBe(err) {
		err = errOwner
	}
	return err
}

// special gives a part file of this size all twelve bits of mode, once its content is there.
func (f serverFile) special(mode fs.FileMode, size int64) error {
	info, err := f.Stat()
	switch {
	case err != nil:
		return err
	case info.Size() != size:
		return errShort
	}
	if err = said(f.Chmod(mode)); err != nil && !mayBe(err) {
		err = errBits
	}
	return err
}

// mayWrite asks the server whether the user may write to a file, without changing anything of it
// (31-RESULTS.md, fact write-check).
func (p serverPlace) mayWrite(name string) error {
	if err := check(name); err != nil {
		return err
	}
	f, err := p.client.OpenFile(p.at(name), os.O_WRONLY)
	if err != nil {
		return said(err)
	}
	return said(f.Close())
}

// readOnly is mayWrite for a file that is opened: no answer, or no file any more, isn't a no.
func (p serverPlace) readOnly(name string) (bool, error) {
	err := p.mayWrite(name)
	if mayBe(err) || gone(err) {
		return false, err
	}
	return err != nil, nil
}

// into opens a file that is there for writing, and empties it.
func (p serverPlace) into(name string) (partFile, error) {
	if err := check(name); err != nil {
		return nil, err
	}
	f, err := p.client.OpenFile(p.at(name), os.O_WRONLY|os.O_TRUNC)
	return serverFile{f, p.flushes()}, said(err)
}

// mayBe reports whether a file may have been made in spite of err.
func mayBe(err error) bool { return errors.Is(err, errLost) || errors.Is(err, errAnswer) }

// has reports whether something has the name for certain.
func (p serverPlace) has(name string) bool {
	_, err := p.remote.lstat(p.at(name))
	return err == nil
}

func (p serverPlace) commitNew(part, name string) error { return p.bring(p, part, name) }

// bring looks, then uses SFTP's plain rename. OpenSSH does that with a hard link, which
// fails when the name exists; for a folder or a link it looks and then renames, and the
// system refuses a folder that isn't empty. Another server may overwrite a file that
// appears between the two; SFTP has no better request. Where the disk has no hard links, claim
// goes on.
func (p serverPlace) bring(from place, item, name string) error {
	if err := check(item, name); err != nil {
		return err
	}
	if _, err := p.remote.lstat(p.at(name)); err == nil {
		return errExists
	} else if !gone(err) {
		return err
	}
	old := from.(serverPlace)
	err := p.client.Rename(old.at(item), p.at(name))
	switch {
	case err == nil:
		return nil
	case !answered(err):
		return unanswered{said(err)}
	}
	var status *sftp.StatusError
	switch _, lerr := p.remote.lstat(p.at(name)); {
	case lerr == nil:
		return errExists
	case errors.Is(lerr, errLost):
		return lerr
	case gone(lerr) && errors.As(err, &status) && status.FxCode() == sftp.ErrSSHFxFailure && p.swaps():
		return p.claim(old, item, name, said(err))
	}
	return said(err)
}

// claim is bring for a file on a disk without hard links, such as exFAT on a Mac: there the
// server refuses the plain rename with no reason, which is why. An empty file that is made only
// when nothing has the name takes it, and the item takes its place in one step. Right before,
// Portty looks that the name still has an empty file; what another program puts there in the
// instant after that goes, as with finish.
//
// The item is whole at every instant, under its old name or the new one. A cut before the claim
// leaves nothing else, one after it the empty file under the new name, and one after the swap
// was sent either that or all done. Nothing here removes the empty file later: by then it can be
// somebody's.
func (p serverPlace) claim(from serverPlace, item, name string, why error) error {
	switch info, err := p.remote.lstat(from.at(item)); {
	case err != nil:
		return err
	case !info.Mode().IsRegular(): // the server renames it without a link, so it isn't that
		return why
	}
	f, err := p.client.OpenFile(p.at(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		switch err = said(err); {
		case mayBe(err):
			return err
		case p.has(name):
			return errExists
		}
		return why
	}
	mine := func() error {
		info, err := p.remote.lstat(p.at(name))
		if err == nil && (!info.Mode().IsRegular() || info.Size() != 0) {
			err = errExists
		}
		return err
	}
	if err = said(f.Close()); err == nil {
		err = mine()
	}
	if err == nil {
		err = p.client.PosixRename(from.at(item), p.at(name))
		switch {
		case err == nil:
			return nil
		case !answered(err):
			return unanswered{said(err)}
		}
		err = said(err)
	}
	if !errors.Is(err, errExists) && mine() == nil {
		_ = p.remove(name)
	}
	return err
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
	err := said(p.client.Remove(p.at(name)))
	if gone(err) {
		if _, ferr := p.remote.lstat(p.dir); gone(ferr) {
			return errAway
		}
	}
	return err
}

// errAway: the folder was moved or removed, so nobody knows what became of the things in it.
var errAway = errors.New("the folder is no longer there")

func (p serverPlace) free() (int64, error) {
	disk, err := p.client.StatVFS(p.dir)
	if err != nil {
		return 0, said(err)
	}
	if disk.Blocks == 0 { // some have no size, and say 0 to everything
		return 0, errors.ErrUnsupported
	}
	return int64(disk.Bavail * disk.Frsize), nil
}
