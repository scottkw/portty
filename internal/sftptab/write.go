package sftptab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
)

// source is an open file that is copied.
type source interface {
	io.Reader
	io.WriterTo
	Stat() (fs.FileInfo, error)
}

// leftError says that a part file is, or may be, still there.
type leftError struct {
	error
	part string
	// whole: it is the complete new file, and the old one may be gone. Nothing in
	// Portty may ever remove it.
	whole bool
	// unsure, with whole: the last rename was sent and not answered, so the new file
	// has its real name or still the part's.
	unsure bool
}

func (e leftError) Unwrap() error { return e.error }

// cutError says that a file of the server was opened to write into it, so it may be cut short.
type cutError struct{ error }

func (e cutError) Unwrap() error { return e.error }

var (
	errMoved = errors.New("it changed while it was copied")
	errShort = errors.New("the copy isn't complete")
	errFull  = errors.New("the disk is full")
	errTaken = errors.New("something else has the name by now")

	// Why an edit can't be put on the server as it should.
	errOwner  = errors.New("the file belongs to another user or group, and a new file would belong to you")
	errFolder = errors.New("you can't add files to its folder")
	errBits   = errors.New("the server can't keep its special permissions")
	errNoName = errors.New("no name is free for the copy")
)

// edited is what an edit asks of writeFile beyond a transfer: nothing of the file changes but its
// content, or nothing at all.
type edited struct {
	known string      // the hash of the content that may be replaced
	into  bool        // the user agreed to write into the file itself, which a cut leaves short
	mode  fs.FileMode // of a file that is gone and made again; one that is there keeps its own
	part  string      // what its part file is called, and nothing else: that name is on this Mac's disk already
}

// still reports with errChanged that name in at, of this size, hasn't the known content any more.
func (e edited) still(ctx context.Context, at place, name string, size int64) error {
	hash, _, err := hashIn(ctx, at, name, size)
	if errors.Is(err, errMoved) || gone(err) || err == nil && hash != e.known {
		return errChanged
	}
	return err
}

// readTo gives w a file of at, and says what that was when it was opened. errMoved: it is no file, or
// has more than limit or than at says.
func readTo(ctx context.Context, at place, name string, w io.Writer, limit int64) (seen, error) {
	file, info, err := at.open(name)
	if errors.Is(err, errIsLink) || errors.Is(err, errNotAFile) {
		err = errMoved
	}
	if err != nil {
		return seen{}, err
	}
	defer file.Close()
	was := lookAt(info)
	if was.size > limit {
		return was, errMoved
	}
	c := &counted{ctx: ctx, w: w, size: was.size}
	if _, err = file.WriteTo(c); c.err != nil {
		return was, c.err
	}
	return was, said(err)
}

// readAll is readTo into memory.
func readAll(ctx context.Context, at place, name string, limit int64) ([]byte, seen, error) {
	var all bytes.Buffer
	was, err := readTo(ctx, at, name, &all, limit)
	return all.Bytes(), was, err
}

// hashIn is hashOf a file of at, of which only a little is in memory at a time.
func hashIn(ctx context.Context, at place, name string, limit int64) (string, seen, error) {
	sum := sha256.New()
	was, err := readTo(ctx, at, name, sum, limit)
	return hex.EncodeToString(sum.Sum(nil)), was, err
}

// beforeCommit is called between the last check of the copy and finish, in tests.
var beforeCommit func()

// writeFile copies src to name in dst, and is the only way a file gets a name in
// this package. The name holds what it held before, or the whole new file; only
// between the two steps of a replacement on a server without the one-step swap it
// holds nothing.
//
// was nil: the name must be free, else errExists. Otherwise was is what the user
// agreed to replace, and anything else that is there by now gives errChanged.
// gap: the part's name in the warning that the name is missing for a moment, which
// the user has agreed to; "" for no warning, which gives errNoSwap where it is
// needed. progress gets the bytes copied so far, and may be nil.
//
// A leftError names a part file that may still be there.
func writeFile(ctx context.Context, src source, dst place, name string, was *seen, gap string, progress func(n int64)) error {
	return writeOne(ctx, src, dst, name, was, gap, nil, progress)
}

// writeEdit is writeFile for an edit. What it can't keep of the old file stops it, before that is
// touched: errOwner, errFolder, errBits, errNoMode or errNoSwap. Other content than the known one gives
// errChanged, whatever its size and time. A cutError says that the file itself was written into.
func writeEdit(ctx context.Context, src source, dst serverPlace, name string, was *seen, edit edited, progress func(n int64)) error {
	return writeOne(ctx, src, dst, name, was, "", &edit, progress)
}

// writeOne is both; edit is nil for a transfer.
func writeOne(ctx context.Context, src source, dst place, name string, was *seen, gap string, edit *edited, progress func(n int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := check(name); err != nil {
		return err
	}
	info, err := src.Stat()
	if err != nil {
		return err
	}
	at, as, mode, exact := dst, name, permissions(info), false
	if edit != nil {
		mode, exact = edit.mode, true
	}
	if was != nil {
		if !was.replaceable() {
			return errChanged
		}
		if edit != nil && edit.into {
			return writeInto(ctx, src, info, dst, name, *was, *edit, progress)
		}
		if at, as = dst.follow(name, *was); gap == "" && !at.swaps() {
			return errNoSwap
		}
		if was.kind == "file" || was.file != "" { // else a link itself is replaced
			mode, exact = was.mode.Perm(), true
		}
		if edit != nil { // whatever ran with setuid may still do so: it is the same file
			if mode = was.mode; was.bare {
				return errNoMode
			}
		}
	}

	var part string
	var w partFile
	if edit == nil {
		part, w, err = newPart(at, as, gap, mode.Perm(), exact)
	} else if w, err = at.create(edit.part, mode.Perm(), exact); errors.Is(err, errExists) {
		return errNoName
	} else {
		part = edit.part
	}
	if w == nil {
		if mayBe(err) {
			return leftError{error: err, part: part}
		}
		err = full(at, err)
		var words serverSaid
		if edit != nil && (errors.Is(err, fs.ErrPermission) || errors.As(err, &words)) {
			return errFolder
		}
		return err
	}
	if err == nil && edit != nil && was != nil {
		err = w.(serverFile).own(*was)
	}
	if err == nil {
		err = fill(ctx, w, src, info, progress)
	}
	if err == nil && edit != nil && mode != mode.Perm() {
		err = w.(serverFile).special(mode, info.Size())
	}
	if err == nil && was != nil {
		err = w.Sync()
	}
	if cerr := w.Close(); err == nil {
		err = cerr // a full disk can show up only here
	}
	var now seen
	if err == nil {
		now, err = arrived(at, part, info.Size())
	}
	switch {
	case err != nil || edit == nil:
	case was != nil && (now.owner != was.owner || now.group != was.group):
		err = errOwner
	case now.mode != mode:
		err = errBits
	}
	err = full(at, err)
	if err == nil && beforeCommit != nil {
		beforeCommit()
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil && edit != nil && was != nil {
		err = edit.still(ctx, at, as, was.size) // a server's times are whole seconds, so finish alone can miss a change
	}
	if err == nil {
		err = finish(dst, part, name, was, gap != "")
	}
	var left leftError
	if err == nil || errors.As(err, &left) {
		return err
	}
	if rerr := at.remove(part); rerr != nil && !gone(rerr) {
		return leftError{error: err, part: part}
	}
	return err
}

// inOrder is a file of the server that is written front to back. The library's own way sends many
// pieces at once.
type inOrder struct{ partFile }

func (f inOrder) ReadFromWithConcurrency(r io.Reader, _ int) (int64, error) {
	return io.Copy(struct{ io.Writer }{f.partFile}, r)
}

// writeInto writes an edit into the file itself, front to back: a cut leaves the beginning of it.
func writeInto(ctx context.Context, src source, info fs.FileInfo, dst place, name string, was seen, edit edited, progress func(n int64)) error {
	if was.mode&(fs.ModeSetuid|fs.ModeSetgid) != 0 {
		return errBits // the system takes them away, and may not give them back
	}
	if beforeCommit != nil {
		beforeCommit()
	}
	at, as := dst.follow(name, was)
	err := edit.still(ctx, at, as, was.size)
	if err == nil {
		err = unchanged(dst, name, was)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return err
	}
	if left, ferr := at.free(); ferr == nil && left < info.Size() {
		return errFull // it would be cut short; what the old content gives back can be out of the user's reach
	}
	w, err := at.(serverPlace).into(as)
	if err != nil && !mayBe(err) {
		return full(at, err)
	}
	if err == nil {
		if err = fill(ctx, inOrder{w}, src, info, progress); err == nil {
			err = w.Sync()
		}
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			_, err = arrived(at, as, info.Size())
		}
		err = full(at, err)
	}
	if err != nil {
		return cutError{err}
	}
	return nil
}

// newPart makes the part file for name, called first unless that is "" or taken.
// It never touches a file that is there.
func newPart(at place, name, first string, mode fs.FileMode, exact bool) (string, partFile, error) {
	part := first
	for range 10 {
		if part == "" {
			part = partName(name)
		}
		w, err := at.create(part, mode, exact)
		if !errors.Is(err, errExists) {
			return part, w, err
		}
		part = ""
	}
	return "", nil, errNoName
}

// fill copies src into w and checks that src is still the file that it was before.
// It neither knows nor changes what w is called.
func fill(ctx context.Context, w partFile, src source, before fs.FileInfo, progress func(n int64)) (err error) {
	if !before.Mode().IsRegular() { // it was when it was listed
		return errMoved
	}
	c := &counted{ctx: ctx, r: src, w: w, size: before.Size(), progress: progress}
	if up, ok := w.(interface {
		ReadFromWithConcurrency(io.Reader, int) (int64, error)
	}); ok {
		_, err = up.ReadFromWithConcurrency(c, 0) // 0: as many as the library allows
	} else {
		_, err = src.WriteTo(c)
	}
	switch {
	case c.err != nil:
		return c.err
	case err != nil:
		return said(err)
	case c.n != c.size:
		return errMoved
	}
	after, err := src.Stat()
	if err != nil {
		return err
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return errMoved
	}
	return nil
}

// counted is this Mac's end of a copy. It counts, stops at the size the source
// announced, and carries the cancel, which the library doesn't know: its copies end
// with the first error they get here.
type counted struct {
	ctx      context.Context
	r        io.Reader
	w        io.Writer
	size, n  int64
	progress func(n int64)
	err      error // this end's own; any other error is the server's
}

func (c *counted) Read(p []byte) (int, error) {
	if c.err = c.ctx.Err(); c.err != nil {
		return 0, c.err
	}
	n, err := c.r.Read(p)
	fits := c.fits(n)
	c.add(fits)
	if fits < n {
		err = errMoved
	}
	if err != io.EOF {
		c.err = err
	}
	return fits, err
}

func (c *counted) Write(p []byte) (int, error) {
	if c.err = c.ctx.Err(); c.err != nil {
		return 0, c.err
	}
	fits := c.fits(len(p))
	n, err := c.w.Write(p[:fits])
	c.add(n)
	if err == nil && fits < len(p) {
		err = errMoved
	}
	c.err = err
	return n, err
}

// fits is how many of n more bytes the announced size has room for.
func (c *counted) fits(n int) int { return int(max(0, min(int64(n), c.size-c.n))) }

func (c *counted) add(n int) {
	c.n += int64(n)
	if n > 0 && c.progress != nil {
		c.progress(c.n)
	}
}

// arrived checks the part's size as the folder has it, and gives the rest of what that says.
func arrived(at place, part string, size int64) (seen, error) {
	now, err := at.lstat(part)
	if err == nil && (now.kind != "file" || now.size != size) {
		err = errShort
	}
	return now, err
}

// unchanged looks whether name is still what it was, as far as the folder tells.
func unchanged(dst place, name string, was seen) error {
	now, err := dst.lstat(name)
	if gone(err) || err == nil && now != was {
		return errChanged
	}
	return err
}

// full is err, or errFull when a server had no better word for a full disk.
func full(at place, err error) error {
	var words serverSaid
	if !errors.As(err, &words) && !errors.Is(err, errShort) {
		return err
	}
	if left, ferr := at.free(); ferr == nil && left < 1<<20 {
		return errFull
	}
	return err
}

// finish gives the whole part file its name. What was agreed to be replaced is
// looked at once more right before: what another program writes in the instant after
// that goes with the old file, which no file system call prevents.
func finish(dst place, part, name string, was *seen, gap bool) error {
	if was == nil {
		return dst.commitNew(part, name)
	}
	err := unchanged(dst, name, *was)
	if err != nil {
		return err
	}
	at, as := dst.follow(name, *was)
	if err = at.swap(part, as); !gap || !errors.Is(err, errNoSwap) {
		return err
	}
	// From here on the part may be the only copy there is, whatever is answered.
	if err = at.remove(as); err == nil || gone(err) {
		err = at.commitNew(part, as)
	}
	if err == nil {
		return nil
	}
	if errors.Is(err, errExists) {
		err = errTaken // no question can help any more
	}
	var sent unanswered
	return leftError{error: err, part: part, whole: true, unsure: errors.As(err, &sent)}
}
