package sftptab

import (
	"context"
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

var (
	errMoved = errors.New("it changed while it was copied")
	errShort = errors.New("the copy isn't complete")
	errFull  = errors.New("the disk is full")
	errTaken = errors.New("something else has the name by now")
)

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
	if was != nil {
		if !was.replaceable() {
			return errChanged
		}
		if at, as = dst.follow(name, *was); gap == "" && !at.swaps() {
			return errNoSwap
		}
		if was.kind == "file" || was.file != "" { // else a link itself is replaced
			mode, exact = was.mode.Perm(), true
		}
	}

	part, w, err := newPart(at, as, gap, mode, exact)
	if w == nil {
		if errors.Is(err, errLost) { // it may have been made
			return leftError{error: err, part: part}
		}
		return full(at, err)
	}
	if err == nil {
		err = fill(ctx, w, src, progress)
	}
	if err == nil && was != nil {
		err = w.Sync()
	}
	if cerr := w.Close(); err == nil {
		err = cerr // a full disk can show up only here
	}
	if err == nil {
		err = arrived(at, part, info.Size())
	}
	err = full(at, err)
	if err == nil && beforeCommit != nil {
		beforeCommit()
	}
	if err == nil {
		err = ctx.Err()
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
	return "", nil, errors.New("no name is free for the copy")
}

// fill copies src into w and checks that src was the same file from start to end.
// It neither knows nor changes what w is called.
func fill(ctx context.Context, w partFile, src source, progress func(n int64)) error {
	before, err := src.Stat()
	if err != nil {
		return err
	}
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

// arrived checks the part's size as the folder has it.
func arrived(at place, part string, size int64) error {
	now, err := at.lstat(part)
	if err == nil && (now.kind != "file" || now.size != size) {
		err = errShort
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
	now, err := dst.lstat(name)
	switch {
	case gone(err), err == nil && now != *was:
		return errChanged
	case err != nil:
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
