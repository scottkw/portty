package sftptab

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// maxRunning is how many rows of a tab are copied at once.
//
// shortcut: a fixed number, make it depend on the link if three prove too few.
const maxRunning = 3

const (
	tickEvery  = 500 * time.Millisecond // how often progress is told
	speedOver  = 5 * time.Second        // the time a speed is the average of
	stallAfter = 10 * time.Second       // without bytes
	readAgain  = time.Second            // at least between two reads of a folder that receives files
	closeWait  = 2 * time.Second        // for the unfinished copies of a tab that closes
)

// The kinds and states of a row.
const (
	RowUpload   = "upload"
	RowDownload = "download"

	RowWaiting    = "waiting"
	RowRunning    = "running"
	RowStalled    = "stalled" // running, and no bytes came for a while
	RowAsking     = "asking"
	RowCancelling = "cancelling"
	RowCancelled  = "cancelled"
	RowDone       = "done"
	RowSkipped    = "skipped"
	RowLink       = "link" // skipped, because links aren't copied
	RowFailed     = "failed"
	RowPartly     = "partly" // a folder with some of it copied and some not
)

// Row is one transfer, as the page shows it.
type Row struct {
	ID     int    `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"` // as shown
	From   string `json:"from"` // the source's full path, as shown
	State  string `json:"state"`
	Bytes  int64  `json:"bytes"`
	Size   int64  `json:"size"`
	Speed  int64  `json:"speed"` // bytes a second
	Reason string `json:"reason"`
	Part   string `json:"part"`   // a copy that may be left, as shown
	Whole  bool   `json:"whole"`  // Part is the whole new file: Portty never removes it
	Unsure bool   `json:"unsure"` // with Whole: the rename wasn't answered, so the file may have its real name
	Retry  bool   `json:"retry"`  // it can be tried again

	// A folder's own.
	Folder    bool   `json:"folder"`
	Reading   bool   `json:"reading"` // what is in it isn't known yet
	Files     int    `json:"files"`   // known so far, without those below a folder that is left out
	FilesDone int    `json:"filesDone"`
	Failed    int    `json:"failed"`  // files and folders
	Links     int    `json:"links"`   // left out, as links are
	Skipped   int    `json:"skipped"` // left out otherwise: by an answer, or for being no file
	PartOf    string `json:"partOf"`  // the file in it that Part is a copy of
}

func (r Row) unfinished() bool {
	switch r.State {
	case RowWaiting, RowRunning, RowStalled, RowAsking, RowCancelling:
		return true
	}
	return false
}

// Totals are the numbers over a tab's rows. Bytes and Size leave out what won't
// be copied any more.
type Totals struct {
	Rows       int   `json:"rows"`
	Done       int   `json:"done"`
	Failed     int   `json:"failed"`
	Retry      int   `json:"retry"` // failed and cancelled ones that can be tried again
	Unfinished int   `json:"unfinished"`
	Bytes      int64 `json:"bytes"`
	Size       int64 `json:"size"`
	Speed      int64 `json:"speed"`
}

// Conflict is the question what to do about a name that exists.
type Conflict struct {
	ID       int    `json:"id"`
	Case     string `json:"case"`     // file, folder, file_on_folder, folder_on_file, link, other: what meets what
	All      bool   `json:"all"`      // "Apply to all" may be offered
	Name     string `json:"name"`     // the existing item's own spelling
	New      string `json:"new"`      // the new item's
	Folder   string `json:"folder"`   // its own name
	KeepBoth string `json:"keepBoth"` // the name the new item would get
	Now      Stamp  `json:"now"`
	Then     Stamp  `json:"then"`     // the new one's
	SameName bool   `json:"sameName"` // the two differ only in capitals or accents
	Link     string `json:"link"`     // the file a link on the server leads to; "mac" for a link on the Mac
	Owner    bool   `json:"owner"`    // it belongs to somebody else on the server
	Gap      string `json:"gap"`      // the unfinished copy's name, when the server can't swap in one step
}

// Stamp is a file's size and time.
type Stamp struct {
	Size int64 `json:"size"`
	Time int64 `json:"time"` // Unix seconds
}

// Target is the folder that is copied into: Folder, or the folder Item in it.
type Target struct {
	Folder int `json:"folder"`
	Item   int `json:"item"`
}

// transfer is a row with all it needs.
type transfer struct {
	Row          // Tab.mu guards it
	batch int    // the same for those started together
	from  string // the source's full path
	item  string // its name
	to    string // the target folder's full path

	// What the answers so far say. Never changed while the row runs, which reads them.
	name string // the name it gets
	was  *seen  // what is replaced; nil: the name must be free
	gap  string // see writeFile

	ask    *question // while it asks
	cancel context.CancelFunc
	copied atomic.Int64
	pace   []sample // the last speedOver
	moved  time.Time
}

type sample struct {
	at    time.Time
	bytes int64
}

// question is a Conflict with the names and facts an answer needs.
type question struct {
	Conflict
	was  *seen  // nil: it can't be replaced
	keep string // KeepBoth as it is
}

// leftover is an unfinished copy of this tab that may still be on the server.
type leftover struct {
	server    string // remote.at
	dir, part string
	row       *transfer
}

// queue is a tab's transfers. Tab.mu guards it.
type queue struct {
	rows      []*transfer
	last      int // the last row's ID, and the last batch
	batch     int
	busy      int       // rows that hold a place
	asking    *transfer // whose question is on show
	left      []leftover
	received  map[string]map[string]bool // by side: the folders that got a file since the page heard of it
	receiveAt map[string]time.Time       // when it did
	watched   bool
	closing   bool
	working   sync.WaitGroup // rows that hold a place, and clean-ups
}

var (
	errIsLink   = errors.New("links aren't copied")
	errNotAFile = errors.New("it isn't a file")
	errFolder   = errors.New("folders can't be copied yet")
)

// Transfer copies files of a folder on the side from into a folder on the other one.
func (t *Tab) Transfer(from string, folder int, items []int, to Target) Problem {
	kind, other := RowUpload, Server
	if from != Mac {
		kind, other = RowDownload, Mac
	}
	source, f := t.kept(from, folder)
	target, into := t.kept(other, to.Folder)
	if source == nil || target == nil {
		return failed(errLost, "")
	}
	if f == nil || into == nil {
		return failed(errGone, "")
	}
	dir := into.path
	if to.Item != 0 {
		in := into.items[to.Item]
		if in.kind != "folder" {
			return failed(errGone, "")
		}
		dir = target.side.join(dir, in.name)
	}
	rows := make([]*transfer, len(items))
	for i, id := range items {
		item, ok := f.items[id]
		switch {
		case !ok:
			return failed(errGone, "")
		case item.kind == "folder":
			return failed(errFolder, item.name)
		}
		full := source.side.join(f.path, item.name)
		r := &transfer{from: full, item: item.name, to: dir}
		r.Kind, r.From, r.Size = kind, source.short(full), item.size
		r.Name, _ = shown(item.name)
		rows[i] = r
	}

	// Under this lock Unfinished counts, too: a count and a start can't cross.
	t.tabs.mu.Lock()
	defer t.tabs.mu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	q := &t.queue
	if t.state.Link != LinkUp || q.closing {
		return failed(errLost, "")
	}
	q.rows = slices.DeleteFunc(q.rows, func(r *transfer) bool {
		return !r.unfinished() && r.State != RowFailed && r.State != RowCancelled
	})
	q.batch++
	for _, r := range rows {
		q.add(r)
	}
	t.next()
	t.changed()
	return Problem{}
}

// add puts r at the end of the list, to wait for its turn.
func (q *queue) add(r *transfer) {
	q.last++
	r.ID = q.last
	q.rows = append(q.rows, r)
	r.wait(q.batch)
}

// wait lets r start from the beginning, with nothing answered yet.
func (r *transfer) wait(batch int) {
	r.batch, r.name, r.was, r.gap = batch, r.item, nil, ""
	r.State, r.Reason, r.Retry, r.Bytes = RowWaiting, "", false, 0
}

// end gives r one of its last states.
func (r *transfer) end(state string, why error) {
	r.State, r.Speed, r.ask = state, 0, nil
	r.Retry = state == RowFailed || state == RowCancelled
	if why != nil {
		r.Reason = reason(why)
	}
}

// Transfers are up to count rows from first on.
func (t *Tab) Transfers(first, count int) []Row {
	t.mu.Lock()
	defer t.mu.Unlock()
	all := t.queue.rows
	first = min(max(0, first), len(all))
	some := all[first : first+min(max(0, count), len(all)-first)]
	rows := make([]Row, len(some))
	for i, r := range some {
		rows[i] = r.Row
	}
	return rows
}

// Unfinished counts the transfers of all tabs that aren't over.
func (t *Tabs) Unfinished() (n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, tab := range t.open {
		n += tab.State().Transfers.Unfinished
	}
	return n
}

// changed tells the page about the rows; t.mu is held.
func (t *Tab) changed() { t.set(t.tell) }

// tell puts the rows' numbers and the question into s. The question on show stays
// until it is over: another one must not slip under a click meant for it.
func (t *Tab) tell(s *State) {
	q := &t.queue
	s.Transfers, s.Conflict = Totals{Rows: len(q.rows)}, nil
	if q.asking != nil && q.asking.ask == nil {
		q.asking = nil
	}
	sum := &s.Transfers
	for _, r := range q.rows {
		if r.ask != nil && q.asking == nil {
			q.asking = r
		}
		switch {
		case r.unfinished():
			sum.Unfinished++
		case r.State == RowDone:
			sum.Done++
		case r.State == RowFailed:
			sum.Failed++
		}
		if r.Retry {
			sum.Retry++
		}
		if r.unfinished() || r.State == RowDone {
			sum.Bytes += r.Bytes
			sum.Size += r.Size
			sum.Speed += r.Speed
		}
	}
	if q.asking != nil {
		s.Conflict = &q.asking.ask.Conflict
	}
}

// next starts waiting rows while there is a place for them; t.mu is held.
func (t *Tab) next() {
	q := &t.queue
	for _, r := range q.rows {
		if q.busy == maxRunning {
			return
		}
		if r.State != RowWaiting {
			continue
		}
		var ctx context.Context
		ctx, r.cancel = context.WithCancel(context.Background())
		r.State, r.pace = RowRunning, nil
		r.copied.Store(0)
		q.busy++
		server := t.server.side.(remote)
		q.working.Go(func() {
			ask, err := t.copy(ctx, r, server)
			t.ended(r, server, ask, err)
		})
	}
	t.watch()
}

// copy copies r's file, or returns the question that has to be answered first.
func (t *Tab) copy(ctx context.Context, r *transfer, server remote) (*question, error) {
	src, err := r.open(server)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	r.Size = max(0, info.Size())
	t.mu.Unlock()

	var dst place = serverPlace{server, r.to}
	if r.Kind == RowDownload {
		if dst, err = openMacPlace(r.to); err != nil {
			return nil, err
		}
	}
	defer dst.close()
	if r.was == nil {
		now, err := dst.lstat(r.name)
		switch {
		case err == nil && r.name != r.item: // the name for Keep Both
			return nil, errExists
		case err == nil:
			return r.question(ctx, server, dst, now, Stamp{max(0, info.Size()), info.ModTime().Unix()})
		case !gone(err):
			return nil, err
		}
	}
	return nil, writeFile(ctx, src, dst, r.name, r.was, r.gap, r.copied.Store)
}

type openFile interface {
	source
	io.Closer
}

// open opens the source, which must still be a file.
func (r *transfer) open(server remote) (openFile, error) {
	var from side = local{}
	if r.Kind == RowDownload {
		from = server
	}
	info, err := from.lstat(r.from)
	if err != nil {
		return nil, err
	}
	switch kind(info.Mode()) {
	case "link":
		return nil, errIsLink
	case "folder":
		return nil, errFolder
	case "other":
		return nil, errNotAFile
	}
	if r.Kind == RowDownload {
		return server.open(r.from)
	}
	// A pipe or a link that took the name just now must not hold this back or lead away.
	return os.OpenFile(r.from, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}

// question is what to ask about now, which has the name in dst.
func (r *transfer) question(ctx context.Context, server remote, dst place, now seen, then Stamp) (*question, error) {
	keep, err := keepBoth(ctx, dst, r.name)
	if err != nil {
		return nil, err
	}
	is := dst.spelling(r.name)
	q := &question{keep: keep, Conflict: Conflict{
		Case: "other", Now: Stamp{max(0, now.size), time.Unix(0, now.time).Unix()}, Then: then, SameName: is != r.name,
	}}
	q.Name, _ = shown(is)
	q.New, _ = shown(r.name)
	q.Folder, _ = shown(path.Base(r.to))
	q.KeepBoth, _ = shown(keep)
	switch {
	case now.replaceable():
		q.Case, q.was = "file", &now
	case now.kind == "folder":
		q.Case = "file_on_folder"
	case now.kind == "link":
		q.Case = "link"
	}
	if q.was == nil {
		return q, nil
	}
	switch {
	case r.Kind == RowUpload:
		if q.Owner, err = server.others(now.owner); err != nil {
			return nil, err
		}
		q.Link, _ = shown(now.file) // with a chain of links the file that would change
	case now.leads:
		q.Link = "mac"
	}
	if at, as := dst.follow(r.name, now); !at.swaps() {
		q.Gap = partName(as)
	}
	return q, nil
}

// others reports whether owner is another user than the one signed in, as far as
// Portty can tell. SFTP never says who that is. The first file made on this
// connection shows it for certain. Before that the home folder's owner has to do,
// but not root for anybody else: a server that locks users into a folder has root
// own it. So there is no word where neither is known, or where the server sends no
// owners; and until the first file is made it can be wrong where the home folder
// belongs to a third user.
func (r remote) others(owner uint32) (bool, error) {
	if first := r.first.Load(); first != nil {
		return owner != lookAt(*first).owner, nil
	}
	home, err := r.home()
	if err != nil {
		return false, err
	}
	info, err := r.stat(home)
	if errors.Is(err, errLost) {
		return false, err
	}
	if err != nil {
		return false, nil
	}
	me := lookAt(info).owner
	return owner != me && (me != 0 || r.user == "root"), nil
}

// ended is what becomes of r after its copy, and lets the next row begin.
func (t *Tab) ended(r *transfer, server remote, ask *question, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	q := &t.queue
	q.busy--
	r.cancel()
	r.Speed, r.Bytes = 0, r.copied.Load()

	var left leftError
	if errors.As(err, &left) {
		r.Part, _ = shown(left.part)
		r.Whole, r.Unsure = left.whole, left.unsure
		if !left.whole && r.Kind == RowUpload {
			var at place = serverPlace{server, r.to}
			if r.was != nil {
				at, _ = at.follow(r.name, *r.was)
			}
			t.leave(server, leftover{server.at, at.(serverPlace).dir, left.part, r})
		}
	}
	mine := t.state.Link == LinkUp && t.server.side.(remote).client == server.client
	lost := errors.Is(err, errLost)
	switch {
	case left.whole:
		r.end(RowFailed, err)
	case r.State == RowCancelling && (ask != nil || err != nil):
		r.end(RowCancelled, nil)
	case ask != nil && mine:
		t.asked++
		ask.ID = t.asked
		r.ask, r.State = ask, RowAsking
	case (errors.Is(err, errExists) || errors.Is(err, errChanged) || errors.Is(err, errNoSwap)) && mine:
		r.wait(r.batch) // looks again, and asks about what is there by now
	case ask != nil, errors.Is(err, errExists), errors.Is(err, errChanged), errors.Is(err, errNoSwap):
		r.end(RowFailed, errLost)
	case errors.Is(err, errIsLink):
		r.end(RowLink, nil)
	case errors.Is(err, errNotAFile):
		r.end(RowSkipped, nil)
	case err != nil:
		r.end(RowFailed, err)
	default:
		r.Size = r.Bytes
		r.end(RowDone, nil)
		q.receive(r)
	}
	if mine && lost {
		q.drop()
	}
	if !q.closing {
		t.next()
	}
	t.changed()
}

// receive notes that r's target folder has a new file.
func (q *queue) receive(r *transfer) {
	side := Server
	if r.Kind == RowDownload {
		side = Mac
	}
	if q.received == nil {
		q.received, q.receiveAt = map[string]map[string]bool{}, map[string]time.Time{}
	}
	if q.received[side] == nil {
		q.received[side] = map[string]bool{}
	}
	q.received[side][r.to] = true
}

// drop fails the rows that wait for a turn or an answer: the link is gone.
func (q *queue) drop() {
	for _, r := range q.rows {
		if r.State == RowWaiting || r.State == RowAsking {
			r.end(RowFailed, errLost)
		}
	}
}

// leave remembers copies that server may still have, for a later connection to it.
// t.mu is held.
func (t *Tab) leave(server remote, left ...leftover) {
	t.queue.left = append(t.queue.left, left...)
	if t.state.Link == LinkUp && t.server.side.(remote).client != server.client {
		t.sweep() // it is there already
	}
}

// sweep removes what earlier connections to this server left there. It knows only
// names this tab made up itself, and never one of a whole new file. t.mu is held.
func (t *Tab) sweep() {
	q := &t.queue
	left := q.left
	if len(left) == 0 || q.closing {
		return
	}
	q.left = nil
	server := t.server.side.(remote)
	q.working.Go(func() {
		var still []leftover
		for _, l := range left {
			err := errors.New("another server")
			if l.server == server.at {
				err = serverPlace{server, l.dir}.remove(l.part)
			}
			if err != nil && !gone(err) {
				still = append(still, l)
				continue
			}
			t.mu.Lock()
			if part, _ := shown(l.part); l.row.Part == part {
				l.row.Part = ""
			}
			t.mu.Unlock()
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		t.leave(server, still...)
		t.changed()
	})
}

// AnswerConflict answers the question id, once: replace, skip, keep_both, or
// cancel, which ends all that was started together. Anything else does nothing.
func (t *Tab) AnswerConflict(id int, action string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.queue.asking
	if r == nil || r.ask == nil || r.ask.ID != id {
		return
	}
	ask := r.ask
	switch action {
	case "replace":
		if ask.was == nil {
			return
		}
		r.was, r.gap, r.ask, r.State = ask.was, ask.Gap, nil, RowWaiting
	case "keep_both":
		r.name, r.ask, r.State = ask.keep, nil, RowWaiting
	case "skip":
		r.end(RowSkipped, nil)
	case "cancel":
		t.queue.cancel(func(other *transfer) bool { return other.batch == r.batch })
	default:
		return
	}
	t.next()
	t.changed()
}

// CancelTransfers cancels rows, or all without IDs. It never waits for the server.
func (t *Tab) CancelTransfers(ids []int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.queue.cancel(func(r *transfer) bool { return len(ids) == 0 || slices.Contains(ids, r.ID) })
	t.next()
	t.changed()
}

func (q *queue) cancel(which func(*transfer) bool) {
	for _, r := range q.rows {
		if !which(r) {
			continue
		}
		switch r.State {
		case RowWaiting, RowAsking:
			r.end(RowCancelled, nil)
		case RowRunning, RowStalled:
			r.State, r.Speed = RowCancelling, 0
			r.cancel()
		}
	}
}

// RetryTransfers starts failed and cancelled rows again, or all of them without IDs.
func (t *Tab) RetryTransfers(ids []int) {
	t.tabs.mu.Lock() // as in Transfer
	defer t.tabs.mu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	q := &t.queue
	if t.state.Link != LinkUp || q.closing {
		return
	}
	q.batch++
	for _, r := range slices.Clone(q.rows) {
		switch {
		case !r.Retry || len(ids) > 0 && !slices.Contains(ids, r.ID):
		case r.Whole: // it goes on naming its file, until Clear List
			r.Retry = false
			again := &transfer{from: r.from, item: r.item, to: r.to}
			again.Kind, again.Name, again.From, again.Size = r.Kind, r.Name, r.From, r.Size
			q.add(again)
		default:
			r.wait(q.batch)
		}
	}
	t.next()
	t.changed()
}

// ClearTransfers takes the rows that are over off the list.
func (t *Tab) ClearTransfers() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.queue.rows = slices.DeleteFunc(t.queue.rows, func(r *transfer) bool { return !r.unfinished() })
	t.changed()
}

// watch calls tick while something goes on; t.mu is held.
func (t *Tab) watch() {
	if t.queue.watched {
		return
	}
	t.queue.watched = true
	go func() {
		ticks := t.tabs.ticks
		if ticks == nil {
			ticker := time.NewTicker(tickEvery)
			defer ticker.Stop()
			ticks = ticker.C
		}
		for {
			select {
			case now := <-ticks:
				if !t.tick(now) {
					return
				}
			case <-t.ctx.Done():
				return
			}
		}
	}()
}

// tick tells the page how far the rows are, and which folder on show got files. It
// reports whether there is more to come.
func (t *Tab) tick(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	q := &t.queue
	news, more := false, false
	for _, r := range q.rows {
		more = more || r.unfinished()
		if r.State != RowRunning && r.State != RowStalled {
			continue
		}
		before := r.Row
		bytes := r.copied.Load()
		if len(r.pace) == 0 || bytes != r.pace[len(r.pace)-1].bytes {
			r.moved = now
		}
		r.pace = append(r.pace, sample{now, bytes})
		for now.Sub(r.pace[0].at) > speedOver {
			r.pace = r.pace[1:]
		}
		r.Bytes, r.Speed, r.State = bytes, 0, RowRunning
		if past := now.Sub(r.pace[0].at); past > 0 {
			r.Speed = int64(float64(bytes-r.pace[0].bytes) / past.Seconds())
		}
		if now.Sub(r.moved) >= stallAfter {
			r.State = RowStalled
		}
		news = news || r.Row != before
	}
	for side, dirs := range q.received {
		if now.Sub(q.receiveAt[side]) < readAgain {
			continue
		}
		delete(q.received, side)
		p, got := t.mac, &t.state.MacGot
		if side == Server {
			p, got = t.server, &t.state.ServerGot
		}
		if dirs[p.onShow()] {
			*got++
			q.receiveAt[side] = now
			news = true
		}
	}
	if news {
		t.changed()
	}
	q.watched = more || len(q.received) > 0
	return q.watched
}

// onShow is the path of the folder a pane shows.
func (p *pane) onShow() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.kept) == 0 {
		return ""
	}
	return p.kept[0].path
}

// stopTransfers cancels every row of a tab that closes.
func (t *Tab) stopTransfers() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.queue.closing = true
	t.queue.cancel(func(*transfer) bool { return true })
}

// settle waits until the rows have cleared up, but not beyond end.
func (t *Tab) settle(end time.Time) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		t.queue.working.Wait()
	}()
	select {
	case <-done:
	case <-time.After(time.Until(end)):
	}
}
