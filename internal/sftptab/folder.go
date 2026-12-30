package sftptab

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"
)

// piece is a file or folder of a transfer. The first is what was selected; the rest
// is what is in it, read whole before anything is made: each folder's own files and
// folders side by side, the files first, and a folder always before what is in it.
//
// shortcut: about 200 bytes of memory for each, written to disk if trees with many
// millions of items turn up.
type piece struct {
	name  string
	kind  string // as in Item
	size  int64
	mode  fs.FileMode // a folder's, at the source
	state mark
	why   string // why it failed, the last time that it did

	in   int32 // the folder it is in; -1 for the first
	busy bool  // what it would replace changed meanwhile: no answer for all covers it, or that could go on without end

	// A folder's own.
	read         bool   // what is in it is known
	there        bool   // it was made in the target, or merged into
	merge        bool   // what has the name of a folder in it is merged into, too
	as           string // its name in the target
	strip        bool   // it has all permissions for its owner until all is in it, then last
	last         fs.FileMode
	first, count int32 // what is in it
}

// mark is what became of a piece.
type mark uint8

const (
	markOpen    mark = iota // not reached
	markCopied              // or a folder that is there; by a delete: deleted
	markSkipped             // left out: a link, no file, or the user's answer
	markBelow               // in a folder that was skipped
	markFailed
)

// count takes a folder's numbers from the marks of its pieces. Tab.mu is held.
func (r *transfer) count() {
	if !r.Folder {
		return
	}
	r.Files, r.FilesDone, r.Failed, r.Links, r.Skipped, r.Size, r.done = 0, 0, 0, 0, 0, 0, 0
	for i := range r.all {
		p := &r.all[i]
		if r.Kind == RowDelete {
			switch r.Files++; p.state {
			case markCopied:
				r.FilesDone++
			case markFailed:
				r.Failed++
			}
			continue
		}
		switch {
		case p.state == markFailed:
			r.Failed++
		case p.state == markSkipped && p.kind == "link":
			r.Links++
		case p.state == markSkipped:
			r.Skipped++
		}
		if p.kind != "file" || p.state == markBelow {
			continue
		}
		r.Files++
		if p.state == markCopied {
			r.FilesDone++
			r.done += p.size
		}
		if p.state == markCopied || p.state == markOpen {
			r.Size = min(math.MaxInt64-p.size, r.Size) + p.size // a server can say anything
		}
	}
}

// cause is why a delete took nothing: the first reason that isn't about something else in
// the folder. Tab.mu is held.
func (r *transfer) cause() (why string) {
	for i := range r.all {
		if p := &r.all[i]; p.state == markFailed {
			if why = p.why; why != errNotEmpty.Error() {
				break
			}
		}
	}
	return why
}

// fail notes why piece i wasn't copied. Tab.mu is held.
func (r *transfer) fail(i int, err error) {
	r.all[i].state, r.all[i].why = markFailed, reason(err)
}

// stops reports whether err ends the whole transfer, not only the piece it happened to.
func stops(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, errLost)
}

// way are the names that lead to folder i: at the source, or in the target.
func (r *transfer) way(i int, target bool) []string {
	var names []string
	for ; i >= 0; i = int(r.all[i].in) {
		name := r.all[i].name
		if target {
			name = r.all[i].as
		}
		names = append(names, name)
	}
	for a, b := 0, len(names)-1; a < b; a, b = a+1, b-1 {
		names[a], names[b] = names[b], names[a]
	}
	return names
}

// walk reads the folders whose content isn't known yet. src is the folder that r is in.
func (t *Tab) walk(ctx context.Context, r *transfer, src place) error {
	t.reading(r, true)
	defer t.reading(r, false)
	for i := 0; i < len(r.all); i++ {
		if p := &r.all[i]; p.kind != "folder" || p.read || p.state != markOpen && p.state != markCopied {
			continue
		}
		way := r.way(i, false)
		if r.all[i].why != "" && i > 0 { // failed before: its permissions may be others by now
			if in, err := src.sub(way[:len(way)-1]...); err == nil {
				if is, err := in.lstat(r.all[i].name); err == nil {
					r.all[i].mode = is.mode.Perm()
				}
				in.close()
			}
		}
		var items []fs.FileInfo
		var err error
		if r.spare != nil {
			err = r.spare(way)
		}
		if err == nil {
			items, err = list(ctx, src, way)
		}
		if err != nil && (i == 0 && r.Kind != RowDelete || stops(ctx, err)) {
			return err
		}
		t.mu.Lock()
		if err != nil {
			r.fail(i, err)
		} else {
			r.grow(i, items)
		}
		t.mu.Unlock()
	}
	return ctx.Err()
}

func (t *Tab) reading(r *transfer, on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r.Reading = on
}

func list(ctx context.Context, src place, way []string) ([]fs.FileInfo, error) {
	dir, err := src.sub(way...)
	if err != nil {
		return nil, err
	}
	defer dir.close()
	return dir.items(ctx)
}

// grow adds what is in folder i. Tab.mu is held.
func (r *transfer) grow(i int, items []fs.FileInfo) {
	first := len(r.all)
	for _, folders := range []bool{false, true} {
		for _, info := range items {
			p := piece{name: info.Name(), kind: kind(info.Mode()), size: max(0, info.Size()), mode: info.Mode().Perm(), in: int32(i)}
			if (p.kind == "folder") != folders {
				continue
			}
			switch {
			case !usable(p.name):
				p.state, p.why = markFailed, reason(errName)
			case r.Kind != RowDelete && (p.kind == "link" || p.kind == "other"):
				p.state = markSkipped
			}
			r.all = append(r.all, p)
		}
	}
	r.all[i].read, r.all[i].first, r.all[i].count = true, int32(first), int32(len(items))
}

// with reports for each piece whether it is one of these, or one of these is in it.
func (r *transfer) with(these func(*piece) bool) []bool {
	yes := make([]bool, len(r.all))
	for i := len(r.all) - 1; i >= 0; i-- {
		p := &r.all[i]
		yes[i] = yes[i] || these(p)
		if yes[i] && p.in >= 0 {
			yes[p.in] = true
		}
	}
	return yes
}

// tree copies what is still open of a folder, or returns the question that has to be
// answered first. src is the folder that it is in, to the one it goes into.
//
// shortcut: several files at once only within one folder, and one folder after the other. Go on
// with the next folder meanwhile if trees of many folders with few files each prove too slow.
func (t *Tab) tree(ctx context.Context, r *transfer, server remote, src place, to *view) (*question, error) {
	if top := &r.all[0]; !top.there {
		is, err := src.lstat(top.name)
		switch {
		case err != nil:
			return nil, err
		case is.kind == "link":
			return nil, errIsLink
		case is.kind != "folder":
			return nil, errMoved
		}
		top.mode = is.mode.Perm()
		// Asked before the reading, which can take long.
		if ask, err := t.one(ctx, r, server, 0, src, to, true); ask != nil || err != nil || top.state == markSkipped {
			return ask, err
		}
	}
	if err := t.walk(ctx, r, src); err != nil {
		return nil, err
	}

	todo := r.with(func(p *piece) bool { return p.state == markOpen })
	dead := make([]bool, len(r.all)) // folders that can't be written into now
	up := to
	defer func() {
		if up != to {
			up.close()
		}
	}()
	for f := range r.all {
		p := &r.all[f]
		if p.kind != "folder" || !todo[f] || p.state == markBelow {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if in := int(p.in); in >= 0 {
			if dead[f] = dead[in] || p.state == markFailed; dead[f] {
				continue
			}
			if up.folder != in { // those of one folder follow each other
				next, err := to.sub(r, in)
				if err != nil {
					if stops(ctx, err) {
						return nil, err
					}
					t.mu.Lock()
					r.fail(in, err)
					t.mu.Unlock()
					dead[in], dead[f] = true, true
					continue
				}
				if up != to {
					up.close()
				}
				up = next
			}
		}
		ask, err := t.fill(ctx, r, server, f, src, up)
		if ask != nil || err != nil && (stops(ctx, err) || errors.Is(err, errRedo)) {
			return ask, err
		}
		if err != nil {
			t.mu.Lock()
			r.fail(f, err)
			t.mu.Unlock()
			dead[f] = true
		}
	}
	return nil, t.strip(ctx, r, to)
}

// fill makes folder f in up, or merges it, and copies its own files, several at once. An error is
// one of the folder's. A question waits until the files under way are over, and no other file
// begins. Of several questions it gives the first; the others come up again.
func (t *Tab) fill(ctx context.Context, r *transfer, server remote, f int, src place, up *view) (*question, error) {
	p := &r.all[f]
	var files []int
	for i := int(p.first); i < int(p.first+p.count); i++ {
		if r.all[i].kind == "file" && r.all[i].state == markOpen {
			files = append(files, i)
		}
	}
	var from place
	if len(files) > 0 { // before anything is made
		var err error
		if from, err = src.sub(r.way(f, false)...); err != nil {
			return nil, err
		}
		defer from.close()
	}
	before := p.there
	if !before {
		if ask, err := t.one(ctx, r, server, f, src, up, false); ask != nil || err != nil || p.state == markSkipped {
			return ask, err
		}
	}
	to, err := up.sub(r, f)
	if before && gone(err) {
		t.redo(r, f)
		return nil, errRedo
	}
	if err != nil {
		return nil, err
	}
	defer to.close()
	t.mu.Lock()
	p.state = markCopied // it is there, whatever failed about it before
	t.mu.Unlock()

	type result struct {
		i, pieces int
		ask       *question
		err       error
		folder    bool // err is about one of the two folders
	}
	over := make(chan result)
	going, pieces := 0, 0
	var ask *question
	var fault error
	wait := func() {
		e := <-over
		going, pieces = going-1, pieces-e.pieces
		to.release(e.i)
		if e.err != nil && !e.folder && !errors.Is(e.err, context.Canceled) {
			t.mu.Lock()
			r.fail(e.i, e.err)
			t.mu.Unlock()
		}
		if stop := e.err != nil && stops(ctx, e.err); stop || e.folder && fault == nil {
			fault = e.err
		}
		if e.ask != nil && (ask == nil || e.i < ask.turn.at) {
			ask = e.ask
		}
	}
	busy := func(n int) bool { return going > 0 && (going == maxFiles || pieces+n > piecesAhead) }
	for _, i := range files {
		n := int(min(r.all[i].size/pieceSize+1, piecesAhead))
		// Two that a disk can take for one never go together: the second has to meet the first.
		for busy(n) || !to.claim(i, r.all[i].name) || r.turn != nil && r.turn.at == i && !to.claim(i, r.turn.name) {
			wait()
		}
		if ask != nil || fault != nil {
			break
		}
		going, pieces = going+1, pieces+n
		// Replace through a link changes a file that can be one of these by its own name.
		alone := r.turn != nil && r.turn.at == i && r.turn.was != nil && r.turn.was.file != ""
		go func() {
			e := result{i: i, pieces: n, folder: true}
			if e.err = from.same(); e.err == nil {
				e.err = to.same()
			}
			if e.err == nil {
				e.folder = false
				e.ask, e.err = t.one(ctx, r, server, i, from, to, false)
			}
			over <- e
		}()
		if alone {
			wait()
		}
	}
	for going > 0 {
		wait()
	}
	if fault != nil {
		return nil, fault
	}
	return ask, nil
}

// errRedo: a folder that was made is gone, so the list has to be gone through again.
var errRedo = errors.New("the folder is gone")

// redo marks folder i and what was copied into it as not copied.
func (t *Tab) redo(r *transfer, i int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	lost := make([]bool, len(r.all))
	for j := i; j < len(r.all); j++ {
		p := &r.all[j]
		if lost[j] = j == i || lost[p.in]; !lost[j] {
			continue
		}
		p.there, p.merge, p.strip = false, false, false
		if p.state == markCopied {
			p.state = markOpen
		}
	}
	r.count()
	r.copied.Store(r.done)
}

// skip leaves out piece i with all that is in it. Tab.mu is held.
func (r *transfer) skip(i int) {
	r.all[i].state = markSkipped
	for j := i + 1; j < len(r.all); j++ {
		if in := r.all[r.all[j].in].state; in == markSkipped || in == markBelow {
			r.all[j].state = markBelow
		}
	}
}

// strip gives the folders that may not be written into their permissions, once all is in them.
func (t *Tab) strip(ctx context.Context, r *transfer, to *view) error {
	missing := r.with(func(p *piece) bool { return p.state == markOpen || p.state == markFailed })
	for f := len(r.all) - 1; f >= 0; f-- {
		p := &r.all[f]
		if !p.strip || missing[f] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		up, err := to.sub(r, int(p.in))
		if err == nil {
			err = up.setMode(p.as, p.last)
			if up != to {
				up.close()
			}
		}
		if err != nil && stops(ctx, err) {
			return err
		}
		t.mu.Lock()
		if p.strip = false; err != nil {
			p.strip = true
			r.fail(f, err)
		}
		t.mu.Unlock()
	}
	return nil
}

// folder makes the piece whose turn it is, a folder, in to unless something has its name,
// which is a question. look: only that, for now.
func (t *Tab) folder(ctx context.Context, r *transfer, server remote, turn *turn, to *view, look bool) (*question, error) {
	p := &r.all[turn.at]
	now, err := to.lstat(turn.name)
	switch {
	case err == nil && turn.name != p.name:
		return nil, errExists
	case err == nil:
		return t.question(ctx, r, server, turn, to, now, Stamp{})
	case !gone(err):
		return nil, err
	case look:
		return nil, nil
	}

	// A server can be this same Mac: then what is made there shows up here.
	var source side = local{}
	if r.Kind == RowDownload {
		source = server
	}
	itself := path.Join(to.dir, turn.name)
	inside := turn.at == 0 && strings.HasPrefix(itself, strings.TrimSuffix(r.from, "/")+"/")
	if inside {
		if _, err := source.lstat(itself); !gone(err) {
			inside = false
		}
	}
	over := r.batch.taken.begin(to.real.in(turn.name))
	all, err := to.mkdir(turn.name, p.mode)
	if err == nil && inside {
		if _, err := source.lstat(itself); err == nil {
			_ = to.rmdir(turn.name)
			over(false)
			return nil, fmt.Errorf("“%s” can't be copied into itself", r.Name)
		}
	}
	over(err == nil)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	p.there, p.as, p.state = true, turn.name, markCopied
	p.strip, p.last = all&0o700 != 0o700, all
	t.queue.receive(r, to.dir)
	return nil, nil
}

// maxDetails is how many lines of each kind Details gives.
const maxDetails = 200

// Details are what of a row wasn't copied, or wasn't deleted.
type Details struct {
	Failed      []Detail `json:"failed"`
	Skipped     []Detail `json:"skipped"`
	MoreFailed  int      `json:"moreFailed"` // that aren't in the lists
	MoreSkipped int      `json:"moreSkipped"`
}

type Detail struct {
	Path   string `json:"path"`   // inside the folder, as shown
	Reason string `json:"reason"` // names a copy that is left, too
}

// Details lists what of a folder's row failed or was left out, and every copy that is
// left somewhere in it.
func (t *Tab) Details(row int) Details {
	t.mu.Lock()
	defer t.mu.Unlock()
	d := Details{Failed: []Detail{}, Skipped: []Detail{}}
	i := slices.IndexFunc(t.queue.rows, func(r *transfer) bool { return r.ID == row })
	if i < 0 {
		return d
	}
	r := t.queue.rows[i]
	left := map[int][]string{}
	for _, n := range r.notes {
		left[n.piece] = append(left[n.piece], n.text(r.all[n.piece].name))
	}
	for i := range r.all {
		p := &r.all[i]
		why, list, more := "", &d.Failed, &d.MoreFailed
		switch {
		case p.state == markFailed:
			why = p.why
		case p.state == markSkipped:
			list, more = &d.Skipped, &d.MoreSkipped
			switch p.kind {
			case "link":
				why = errIsLink.Error()
			case "other":
				why = errNotAFile.Error()
			default:
				why = "you chose Skip"
			}
		case len(left[i]) == 0:
			continue
		case p.state == markOpen:
			why = "it wasn't copied"
		}
		if len(*list) == maxDetails {
			*more++
			continue
		}
		way := r.way(i, false)
		if r.Of < 2 { // else each begins with one of the selected items
			way = way[min(1, len(way)-1):]
		}
		at, _ := shown(strings.Join(way, "/"))
		if why != "" && len(left[i]) > 0 {
			why += ". "
		}
		*list = append(*list, Detail{at, why + strings.Join(left[i], " ")})
	}
	return d
}

// text says in a sentence what is left of a file name, as the page does for a row.
func (n note) text(name string) string {
	part, _ := shown(n.part)
	name, _ = shown(name)
	switch {
	case n.unsure:
		return fmt.Sprintf("The new file is there as “%s” or still as “%s”.", name, part)
	case n.whole:
		return fmt.Sprintf("The new file is still there as “%s”.", part)
	}
	return fmt.Sprintf("An unfinished copy may be left as “%s”.", part)
}
