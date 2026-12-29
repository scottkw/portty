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

func writeFile(ctx context.Context, src source, dst place, name string, was *seen, gap string, progress func(n int64)) error {
	return errors.New("not written yet")
}
