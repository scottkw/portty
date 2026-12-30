package sftptab

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/text/unicode/norm"
)

// maxRunning is how many rows of a tab are copied at once, and maxFiles how many files of a
// folder's row. The files of a row share the requests that a single large one may have under
// way, piecesAhead, so a server gets no more at once than from rows of large files.
//
// shortcut: fixed numbers, make them depend on the link if they prove too few.
const (
	maxRunning = 3
	maxFiles   = 4
)

const (
	tickEvery  = 500 * time.Millisecond // how often progress is told
	speedOver  = 5 * time.Second        // the time a speed is the average of
	stallAfter = 10 * time.Second       // without bytes
	readAgain  = time.Second            // at least between two reads of a folder that receives files
	closeWait  = 2 * time.Second        // for the unfinished copies of what is cancelled for good
)

// The kinds and states of a row.
const (
	RowUpload   = "upload"
	RowDownload = "download"
	RowDelete   = "delete" // on the server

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

	// A delete has everything in Files, FilesDone and Failed, folders and links too.
	Of int `json:"of"` // how many items were selected; Name is "" for several, and From their folder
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
	Retry      int   `json:"retry"`   // failed and cancelled ones that can be tried again
	Stopped    int   `json:"stopped"` // cancelled deletes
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

// Target is the folder that is copied or moved into: Folder, or the folder Item in it.
type Target struct {
	Folder int `json:"folder"`
	Item   int `json:"item"`
	// Only for a move: a path the user wrote, or the folder above.
	Typed string `json:"typed"`
	Up    bool   `json:"up"`
}

// transfer is a row with all it needs.
type transfer struct {
	Row   // Tab.mu guards it, and what the running row changes below
	batch *batch
	// server is the remote.identity of the one that from or to is on.
	server string
	from   string  // the source's full path
	to     string  // the target folder's full path
	all    []piece // the file; a folder with all that is in it
	done   int64   // the bytes of a folder's files that are copied

	turn   *turn     // of the piece that was asked about last
	ask    *question // while it asks
	notes  []note
	cancel context.CancelFunc
	copied atomic.Int64
	pace   []sample // the last speedOver
	moved  time.Time

	// A delete's own.
	real  string                   // the real path of the folder that the selected items, the first pieces, are in
	spare func(way []string) error // why the folder that way leads to must stay
}

// turn is what the answers say about a piece while it is its turn.
type turn struct {
	at   int
	name string // the name it gets
	was  *seen  // what is replaced; nil: the name must be free
	as   string // its name as it is
	gap  string // see writeFile
}

// batch is what was started together.
type batch struct {
	all   map[string]string // the answers with "Apply to all", by kind
	gap   bool              // with that, the warning about a server without the one-step swap was read
	owner bool              // and the line about another user's file
	taken *taken            // Tabs.taken
	since int               // when the batch began, by that: no answer covers what is newer
}

func (t *Tabs) newBatch() *batch {
	return &batch{all: map[string]string{}, taken: &t.taken, since: t.taken.time()}
}

// answer is what "Apply to all" says about q, or nothing. A Replace covers no warning
// that wasn't read with it.
func (b *batch) answer(q *question) string {
	action := b.all[q.kind]
	if action == "replace" && (q.Gap != "" && !b.gap || q.Owner && !b.owner) {
		return ""
	}
	return action
}

// note names a copy that is left, or may be.
type note struct {
	piece         int
	part          string
	whole, unsure bool
}

// view is a folder of the target.
type view struct {
	place
	folder int    // its piece; -1 for the one that a transfer goes into
	dir    string // its full path
	real   name   // and that without links, for Tabs.taken

	mu    sync.Mutex      // for the files that are copied into it at once; no other lock is taken under it
	names map[string]bool // what was in it at the last question
	using map[string]int  // the names that pieces under way may get, by claim
}

// claim keeps a name in v for piece i until release, together with every other name that a disk
// can take for the same one. It reports whether no other piece has it.
func (v *view) claim(i int, name string) bool {
	name = strings.ToLower(strings.ToUpper(norm.NFD.String(name)))
	v.mu.Lock()
	defer v.mu.Unlock()
	if by, taken := v.using[name]; taken {
		return by == i
	}
	if v.using == nil {
		v.using = map[string]int{}
	}
	v.using[name] = i
	return true
}

func (v *view) release(i int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	maps.DeleteFunc(v.using, func(_ string, by int) bool { return by == i })
}

// claiming is a view for keepBoth: a name that another piece is about to get isn't free, and the
// one that is found free is piece's.
type claiming struct {
	place
	in    *view
	piece int
}

func (c claiming) lstat(name string) (seen, error) {
	if !c.in.claim(c.piece, name) {
		return seen{}, nil
	}
	return c.place.lstat(name)
}

// sub is folder i of r, which goes into v: v itself for -1.
func (v *view) sub(r *transfer, i int) (*view, error) {
	way := r.way(i, true)
	if v.folder >= 0 {
		way = way[len(way)-1:] // the folder is in v
	}
	if len(way) == 0 {
		return v, nil
	}
	in, err := v.place.sub(way...)
	if err != nil {
		return nil, err
	}
	deeper := path.Join(way...)
	return &view{place: in, folder: i, dir: path.Join(v.dir, deeper), real: v.real.in(deeper)}, nil
}

type sample struct {
	at    time.Time
	bytes int64
}

// question is a Conflict with the names and facts an answer needs.
type question struct {
	Conflict
	turn *turn  // of the piece it is about
	kind string // what an answer for all covers: file, folder, cant; "" when it can only be answered itself
	was  *seen  // nil: it can't be replaced
	is   string // Name as it is
	at   name   // where it is
	keep string // KeepBoth as it is
}

// leftover is an unfinished copy of this tab that may still be on the server.
type leftover struct {
	server    string // remote.identity
	dir, part string
	row       *transfer // nil for an edit's
}

// queue is a tab's transfers. Tab.mu guards it.
type queue struct {
	rows      []*transfer
	last      int       // the last row's ID
	batch     *batch    // the last one
	busy      int       // rows that hold a place
	asking    *transfer // whose question is on show
	count     *asked    // the open question of a delete
	left      []leftover
	received  map[string]map[string]bool // by side: the folders that got a file since the page heard of it
	receiveAt map[string]time.Time       // when it did
	watched   bool
	closing   bool
	working   sync.WaitGroup // rows that hold a place, and clean-ups
}

// errOther: what a row, or the page, means is on the server that this tab was connected to before.
var errOther = errors.New("this tab leads to another server now")

var errInstalling = errors.New("Portty is about to restart for an update. Start this again afterwards")

// Transfer copies items of a folder on the side from into a folder on the other one.
func (t *Tab) Transfer(from string, folder int, items []int, to Target) Problem {
	kind, other := RowUpload, Server
	if from != Mac {
		kind, other = RowDownload, Mac
	}
	server := t.identity() // before the folders: they are looked up on this one, or a later one
	source, f := t.kept(from, folder)
	dir, err := t.into(other, to)
	if source == nil {
		err = errLost
	}
	if err != nil || f == nil {
		return failed(cmp.Or(err, errGone), "")
	}
	rows := make([]*transfer, len(items))
	for i, id := range items {
		item, ok := f.items[id]
		if !ok {
			return failed(errGone, "")
		}
		rows[i] = source.transfer(kind, server, source.side.join(f.path, item.name), item, dir)
	}
	return t.start(rows)
}

// Upload copies files and folders that another app dropped, with their full paths, into a
// folder on the server. The code bad_drop says that some paths lead to nothing; the others start.
func (t *Tab) Upload(paths []string, to Target) Problem {
	server := t.identity() // as in Transfer
	dir, err := t.into(Server, to)
	if err != nil {
		return failed(err, "")
	}
	var rows []*transfer
	in := map[string][]fs.FileInfo{} // what is in the folders they come from
	for _, full := range paths {
		if full = strings.TrimRight(full, "/"); !filepath.IsAbs(full) || filepath.Clean(full) != full {
			continue
		}
		item := entry{name: filepath.Base(full), kind: "file"}
		info, err := os.Lstat(full)
		if gone(err) {
			continue
		}
		if err == nil { // else the row says why
			item.kind, item.size = kind(info.Mode()), info.Size()
			// Finder writes an accent in its own form, whatever form the disk has.
			if odd(item.name) {
				from := filepath.Dir(full)
				if in[from] == nil {
					in[from], _, _ = local{}.list(from)
				}
				item.name = spelled(item.name, in[from], func(i fs.FileInfo) bool { return os.SameFile(info, i) })
				full = filepath.Join(from, item.name)
			}
		}
		rows = append(rows, t.mac.transfer(RowUpload, server, full, item, dir))
	}
	if len(rows) > 0 {
		if problem := t.start(rows); problem.Code != "" {
			return problem
		}
	}
	if len(rows) < len(paths) {
		return Problem{Code: "bad_drop"}
	}
	return Problem{}
}

// into is the full path of the folder on a side that transfers go into.
func (t *Tab) into(side string, to Target) (string, error) {
	p, f := t.kept(side, to.Folder)
	switch {
	case p == nil:
		return "", errLost
	case f == nil:
		return "", errGone
	case to.Item == 0:
		return f.path, nil
	}
	in := f.items[to.Item]
	if in.kind != "folder" {
		return "", errGone
	}
	return p.side.join(f.path, in.name), nil
}

// transfer is a row for item, which has the full path from on this side, into the folder to.
func (p *pane) transfer(kind, server, from string, item entry, to string) *transfer {
	r := &transfer{server: server, from: from, to: to, all: []piece{{name: item.name, kind: item.kind, in: -1}}}
	r.Kind, r.From, r.Folder = kind, p.short(from), item.kind == "folder"
	if !r.Folder {
		r.Size = item.size
	}
	r.Name, _ = shown(item.name)
	return r
}

// start puts rows on the list as one batch.
func (t *Tab) start(rows []*transfer) Problem {
	// Under this lock Unfinished counts, too: a count and a start can't cross.
	t.tabs.mu.Lock()
	defer t.tabs.mu.Unlock()
	if t.tabs.idle() {
		t.tabs.taken.forget()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.enlist(rows)
}

// enlist is start; both locks are held.
func (t *Tab) enlist(rows []*transfer) Problem {
	if t.tabs.installing {
		return Problem{Code: "installing", Reason: errInstalling.Error()}
	}
	q := &t.queue
	if t.state.Link != LinkUp || q.closing {
		return failed(errLost, "")
	}
	if slices.ContainsFunc(rows, func(r *transfer) bool { return r.server != t.server.side.(remote).identity }) {
		return failed(errOther, "")
	}
	q.rows = slices.DeleteFunc(q.rows, func(r *transfer) bool {
		return !r.unfinished() && !r.Retry && r.Part == "" && (r.Kind != RowDelete || r.State == RowDone)
	})
	q.batch = t.tabs.newBatch()
	for _, r := range rows {
		if r.batch != nil { // a delete's, since its question
			q.batch.since = r.batch.since
		}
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

// wait lets r start with what isn't copied yet, and nothing answered about it.
func (r *transfer) wait(batch *batch) {
	r.batch, r.turn = batch, nil
	for i := range r.all {
		p := &r.all[i]
		if p.busy = false; p.state == markFailed {
			p.state = markOpen
		}
	}
	r.count()
	r.State, r.Reason, r.Retry, r.Bytes = RowWaiting, "", false, r.done
	r.Reading = r.Folder && !r.all[0].read
}

// end gives r one of its last states.
func (r *transfer) end(state string, why error) {
	r.State, r.Speed, r.Reading, r.ask = state, 0, false, nil
	r.Retry = r.Kind != RowDelete && (state == RowFailed || state == RowCancelled || state == RowPartly)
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
func (t *Tabs) Unfinished() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.unfinished()
}

// unfinished is Unfinished; t.mu is held.
func (t *Tabs) unfinished() (n int) {
	for _, tab := range t.open {
		n += tab.State().Transfers.Unfinished
	}
	return n
}

// idle reports whether no transfer goes on or can be tried again, and no delete is asked
// about; t.mu is held.
func (t *Tabs) idle() bool {
	for _, tab := range t.open {
		if s := tab.State(); s.Transfers.Unfinished > 0 || s.Transfers.Retry > 0 || s.Count != nil {
			return false
		}
	}
	return true
}

// BeginInstall refuses new transfers and uploads of edits from now on, unless cancel is false
// and some transfers are unfinished or edits not on their server. With cancel it ends the
// transfers, and gives them 2 seconds to clear up; what a server holds back longer is cleared
// up when the app ends. An upload that runs goes on to its end.
func (t *Tabs) BeginInstall(cancel bool) (unfinished int, edits EditCounts, begun bool) {
	t.load()
	t.lastLooks()
	t.mu.Lock()
	unfinished = t.unfinished()
	t.edits.mu.Lock()
	edits = t.countEdits(nil, "", nil)
	t.edits.mu.Unlock()
	if (unfinished > 0 || edits.any()) && !cancel {
		t.mu.Unlock()
		return unfinished, edits, false
	}
	t.installing = true
	if unfinished > 0 {
		for _, tab := range t.open {
			tab.CancelTransfers(nil)
		}
	}
	t.mu.Unlock()
	for end := time.Now().Add(closeWait); t.Unfinished() > 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	return unfinished, edits, true
}

// EndInstall allows transfers again, and goes on with the uploads that waited: the install
// failed. Without one it does nothing.
func (t *Tabs) EndInstall() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.installing {
		return
	}
	t.installing = false
	for _, tab := range t.open {
		tab.mu.Lock()
		if tab.state.Link == LinkUp {
			tab.uploadWanted()
		}
		tab.mu.Unlock()
	}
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
		case r.State == RowFailed, r.State == RowPartly:
			sum.Failed++
		case r.Kind == RowDelete:
			sum.Stopped++
		}
		if r.Retry {
			sum.Retry++
		}
		switch {
		case r.unfinished(), r.State == RowDone:
			sum.Bytes += r.Bytes
			sum.Size += r.Size
			sum.Speed += r.Speed
		case r.State == RowPartly: // the rest won't come any more
			sum.Bytes += r.Bytes
			sum.Size += r.Bytes
		}
	}
	if q.asking != nil {
		s.Conflict = &q.asking.ask.Conflict
	}
	s.Count = nil
	if q.count != nil {
		count := q.count.Count // the page's copy; this one goes on
		s.Count = &count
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
		r.copied.Store(r.done)
		q.busy++
		server := t.server.side.(remote)
		q.working.Go(func() {
			ask, err := t.copy(ctx, r, server)
			t.ended(r, server, ask, err)
		})
	}
	t.watch()
}

// copy copies what isn't copied yet of r, or returns the question that has to be
// answered first.
func (t *Tab) copy(ctx context.Context, r *transfer, server remote) (*question, error) {
	if r.Kind == RowDelete {
		return nil, t.erase(ctx, r, server)
	}
	var src, dst place = serverPlace{remote: server, dir: path.Dir(r.from)}, serverPlace{remote: server, dir: r.to}
	var err error
	if r.Kind == RowUpload {
		src, err = openMacPlace(path.Dir(r.from))
	} else {
		dst, err = openMacPlace(r.to)
	}
	if err != nil {
		return nil, err
	}
	defer src.close()
	defer dst.close()
	to := &view{place: dst, folder: -1, dir: r.to, real: name{byMac, dst.real()}}
	if r.Kind == RowUpload {
		to.real.by = server.identity
	}
	if r.Folder {
		for {
			if ask, err := t.tree(ctx, r, server, src, to); !errors.Is(err, errRedo) {
				return ask, err
			}
		}
	}
	return t.one(ctx, r, server, 0, src, to, false)
}

// one copies piece i from the folder from into to, or returns the question that has to
// be answered first. look: see folder.
func (t *Tab) one(ctx context.Context, r *transfer, server remote, i int, from place, to *view, look bool) (*question, error) {
	now := r.turn
	if now == nil || now.at != i {
		now = &turn{at: i, name: r.all[i].name}
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var ask *question
		var err error
		if r.all[i].kind == "folder" {
			ask, err = t.folder(ctx, r, server, now, to, look)
		} else {
			ask, err = t.file(ctx, r, server, now, from, to)
		}
		var left leftError
		if errors.As(err, &left) {
			t.left(r, server, now, to, left)
			if left.whole {
				return nil, err
			}
		}
		if errors.Is(err, errAnswered) {
			if r.all[i].state != markOpen {
				return nil, nil
			}
			continue
		}
		if !errors.Is(err, errExists) && !errors.Is(err, errChanged) && !errors.Is(err, errNoSwap) {
			return ask, err
		}
		now = &turn{at: i, name: r.all[i].name} // looks again, and asks about what is there by now
		if errors.Is(err, errChanged) {
			t.mu.Lock()
			r.all[i].busy = true
			t.mu.Unlock()
		}
	}
}

// file copies the piece whose turn it is, a file.
func (t *Tab) file(ctx context.Context, r *transfer, server remote, turn *turn, from place, to *view) (*question, error) {
	p := &r.all[turn.at]
	src, info, err := from.open(p.name)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	if !r.Folder {
		t.mu.Lock()
		r.Size = max(0, info.Size())
		t.mu.Unlock()
	}
	as := turn.name
	if turn.was == nil {
		now, err := to.lstat(turn.name)
		switch {
		case err == nil && turn.name != p.name: // the name for Keep Both
			return nil, errExists
		case err == nil:
			return t.question(ctx, r, server, turn, to, now, Stamp{max(0, info.Size()), info.ModTime().Unix()})
		case !gone(err):
			return nil, err
		}
	} else {
		as = turn.as
	}
	at := to.real.in(as)
	if turn.was != nil && turn.was.file != "" { // where a link leads
		at.full = turn.was.file
	}
	over := r.batch.taken.begin(at)
	var size int64
	err = writeFile(ctx, src, to.place, turn.name, turn.was, turn.gap, func(n int64) {
		r.copied.Add(n - size) // others of the row count, too
		size = n
	})
	if err != nil {
		r.copied.Add(-size)
		var left leftError
		over(errors.As(err, &left) && left.unsure)
		return nil, err
	}
	over(true)
	t.mu.Lock()
	defer t.mu.Unlock()
	p.state, p.size = markCopied, size
	if r.Folder {
		r.done += size
	}
	t.queue.receive(r, to.dir)
	return nil, nil
}

// spelling is name as the folder has it, and whether that is certain. The folder is
// read once and not for each name.
func (v *view) spelling(ctx context.Context, name string) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.names[name] { // or it came since
		v.names = map[string]bool{}
		items, _ := v.items(ctx)
		for _, i := range items {
			v.names[i.Name()] = true
		}
	}
	if v.names[name] {
		return name, true
	}
	return v.place.spelling(name), false
}

// errAnswered: the question was answered before it was asked.
var errAnswered = errors.New("answered already")

// question is what to ask about now, which has the name of the piece whose turn it is in to. It is
// errAnswered for a folder that lies in a merged one, and after "Apply to all".
func (t *Tab) question(ctx context.Context, r *transfer, server remote, turn *turn, to *view, now seen, then Stamp) (*question, error) {
	p := &r.all[turn.at]
	is, certain := to.spelling(ctx, turn.name)
	q := &question{turn: turn, is: is, at: to.real.in(is), Conflict: Conflict{
		Case: "other", Now: Stamp{max(0, now.size), time.Unix(0, now.time).Unix()}, Then: then, SameName: is != turn.name,
	}}
	q.Name, _ = shown(is)
	q.New, _ = shown(turn.name)
	q.Folder, _ = shown(path.Base(to.dir))
	switch file := p.kind != "folder"; {
	case file && now.replaceable():
		q.Case, q.kind, q.was = "file", "file", &now
	case file && now.kind == "folder":
		q.Case, q.kind = "file_on_folder", "cant"
	case now.kind == "link": // of a file the user has to know that
		if q.Case = "link"; !file {
			q.kind = "cant"
		}
	case !file && now.kind == "folder":
		q.Case, q.kind = "folder", "folder"
	case !file && now.kind == "file":
		q.Case, q.kind = "folder_on_file", "cant"
	default:
		q.kind = "cant"
	}
	var err error
	if q.was != nil {
		switch {
		case r.Kind == RowUpload:
			if q.Owner, err = server.others(now.owner); err != nil {
				return nil, err
			}
			q.Link, _ = shown(now.file) // with a chain of links the file that would change
		case now.leads:
			q.Link = "mac"
		}
		if at, as := to.follow(turn.name, now); !at.swaps() {
			q.Gap = partName(as)
		}
	}

	t.mu.Lock()
	// What this transfer or the user brought meanwhile, or another name for the same, was in no answer yet.
	if !certain || q.Link != "" || r.batch.taken.since(r.batch.since, q.at) || p.busy {
		q.kind = ""
	}
	action := r.batch.answer(q)
	if q.kind == "folder" && p.in >= 0 && r.all[p.in].merge {
		action = "merge"
	}
	if action != "" && action != "keep_both" {
		defer t.mu.Unlock()
		r.take(q, action)
		return nil, errAnswered
	}
	t.mu.Unlock()

	if q.keep, err = keepBoth(ctx, claiming{to.place, to, turn.at}, turn.name); err != nil {
		return nil, err
	}
	q.KeepBoth, _ = shown(q.keep)
	if action != "" {
		t.mu.Lock()
		defer t.mu.Unlock()
		r.take(q, action)
		return nil, errAnswered
	}
	return q, nil
}

// open counts what of b isn't over yet, up to 2. Tab.mu is held.
func (q *queue) open(b *batch) (n int) {
	for _, r := range q.rows {
		if r.batch != b || !r.unfinished() {
			continue
		}
		if !r.Folder || !r.all[0].read {
			n++
			continue
		}
		for i := range r.all {
			if r.all[i].state == markOpen {
				if n++; n > 1 {
					return n
				}
			}
		}
	}
	return n
}

// others reports whether owner is another user than the one signed in, as far as
// Portty can tell. SFTP never says who that is. A file made on this
// connection shows it for certain. Before that the home folder's owner has to do,
// but not root for anybody else: a server that locks users into a folder has root
// own it. So there is no word where neither is known, or where the server sends no
// owners; and until a file is made it can be wrong where the home folder
// belongs to a third user.
func (r remote) others(owner uint32) (bool, error) {
	if made := r.made.Load(); made != nil {
		return owner != lookAt(made.info).owner, nil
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
	if r.count(); r.Folder {
		r.Bytes = r.done
	}

	var left leftError
	whole := !r.Folder && errors.As(err, &left) && left.whole
	mine := t.state.Link == LinkUp && t.server.side.(remote).client == server.client
	if ask != nil {
		r.turn = ask.turn
		ask.All = ask.kind != "" && q.open(r.batch) > 1
	}
	switch top := &r.all[0]; {
	case whole:
		r.end(RowFailed, err)
	case r.State == RowCancelling && (ask != nil || err != nil):
		r.end(RowCancelled, nil)
	case ask != nil && mine && r.take(ask, r.batch.answer(ask)): // meanwhile, by another row's question
		r.answered()
	case ask != nil && mine:
		t.asked++
		ask.ID = t.asked
		r.ask, r.State = ask, RowAsking
	case ask != nil:
		r.end(RowFailed, errLost)
	case errors.Is(err, errIsLink):
		r.end(RowLink, nil)
	case errors.Is(err, errNotAFile), top.state == markSkipped:
		r.end(RowSkipped, nil)
	case err != nil:
		r.end(RowFailed, err)
	case r.Kind == RowDelete && r.FilesDone == 0 && r.Failed > 0:
		r.end(RowFailed, nil)
		r.Reason = r.cause()
	case top.state == markFailed && r.FilesDone == 0:
		r.end(RowFailed, nil)
		r.Reason = top.why
	case r.Failed > 0:
		r.end(RowPartly, nil)
	default:
		r.Size = r.Bytes
		r.end(RowDone, nil)
	}
	if mine && errors.Is(err, errLost) {
		q.drop()
	}
	if !q.closing {
		t.next()
	}
	t.changed()
}

// left notes the copy that err says is still there, or may be.
func (t *Tab) left(r *transfer, server remote, turn *turn, to *view, err leftError) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !r.Folder {
		r.notes = nil // the row has room for one
	}
	r.notes = append(r.notes, note{turn.at, err.part, err.whole, err.unsure})
	r.nameLeft()
	if err.whole || r.Kind == RowDownload {
		return
	}
	at := to.place
	if turn.was != nil {
		at, _ = at.follow(turn.name, *turn.was)
	}
	t.leave(server, leftover{server.identity, at.(serverPlace).dir, err.part, r})
}

// nameLeft puts the first copy that is left on the row. Tab.mu is held.
func (r *transfer) nameLeft() {
	r.Part, r.Whole, r.Unsure, r.PartOf = "", false, false, ""
	if len(r.notes) > 0 {
		n := r.notes[0]
		r.Part, _ = shown(n.part)
		r.Whole, r.Unsure = n.whole, n.unsure
		if r.Folder {
			r.PartOf, _ = shown(r.all[n.piece].name)
		}
	}
}

// receive notes that a target folder of r has something new.
func (q *queue) receive(r *transfer, dir string) {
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
	q.received[side][dir] = true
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
			if l.server == server.identity {
				err = serverPlace{remote: server, dir: l.dir}.remove(l.part)
			}
			if err != nil && !gone(err) {
				still = append(still, l)
				continue
			}
			if l.row == nil {
				continue
			}
			t.mu.Lock()
			l.row.notes = slices.DeleteFunc(l.row.notes, func(n note) bool { return n.part == l.part })
			l.row.nameLeft()
			t.mu.Unlock()
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		t.leave(server, still...)
		t.changed()
	})
}

// AnswerConflict answers the question id, once: replace, skip, keep_both, or
// merge, or cancel, which ends all that was started together. Anything else does nothing.
// all is "Apply to all": later questions of the same kind in what was started together
// get the same answer.
func (t *Tab) AnswerConflict(id int, action string, all bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.queue.asking
	if r == nil || r.ask == nil || r.ask.ID != id {
		return
	}
	if action == "cancel" {
		t.queue.cancel(func(other *transfer) bool { return other.batch == r.batch })
		t.next()
		t.changed()
		return
	}
	ask := r.ask
	if !r.take(ask, action) {
		return
	}
	r.answered()
	if b := r.batch; all && ask.All {
		b.all[ask.kind] = action
		b.gap = b.gap || action == "replace" && ask.Gap != ""
		b.owner = b.owner || action == "replace" && ask.Owner
		for _, other := range t.queue.rows {
			if other.batch == b && other.ask != nil && other.take(other.ask, b.answer(other.ask)) {
				other.answered()
			}
		}
	}
	t.next()
	t.changed()
}

// take makes action the answer to ask, for the piece it is about and no other. It
// reports whether that can be answered so. Tab.mu is held.
func (r *transfer) take(ask *question, action string) bool {
	turn := ask.turn
	p := &r.all[turn.at]
	switch {
	case action == "replace" && ask.was != nil:
		turn.was, turn.as, turn.gap = ask.was, ask.is, ask.Gap
	case action == "merge" && ask.Case == "folder":
		p.state, p.there, p.as, p.merge = markCopied, true, ask.is, true
		r.batch.taken.begin(ask.at)(true)
	case action == "keep_both":
		turn.name = ask.keep
	case action == "skip":
		r.skip(turn.at)
	default:
		return false
	}
	return true
}

// answered lets r go on. Tab.mu is held.
func (r *transfer) answered() {
	if r.ask = nil; r.all[0].state == markSkipped {
		r.end(RowSkipped, nil)
	} else {
		r.State = RowWaiting
	}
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
	next := t.tabs.newBatch()
	q.batch = next
	for _, r := range slices.Clone(q.rows) {
		switch {
		case !r.Retry || len(ids) > 0 && !slices.Contains(ids, r.ID):
		case t.tabs.installing:
			r.end(RowFailed, errInstalling)
		case r.server != t.server.side.(remote).identity: // its paths mean something else here
			r.end(RowFailed, errOther)
			r.Retry = false
		case r.Whole && !r.Folder: // it goes on naming its file, until Clear List
			r.Retry = false
			again := &transfer{server: r.server, from: r.from, to: r.to, all: []piece{{name: r.all[0].name, kind: r.all[0].kind, in: -1}}}
			again.Kind, again.Name, again.From, again.Size = r.Kind, r.Name, r.From, r.Size
			q.add(again)
		default:
			next.since = min(next.since, r.batch.since) // it still knows what it made before
			r.wait(next)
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
		r.count()
		if len(r.pace) == 0 || bytes != r.pace[len(r.pace)-1].bytes || r.Files != before.Files || r.FilesDone != before.FilesDone {
			r.moved = now
		}
		r.pace = append(r.pace, sample{now, bytes})
		for now.Sub(r.pace[0].at) > speedOver {
			r.pace = r.pace[1:]
		}
		r.Bytes, r.Speed, r.State = bytes, 0, RowRunning
		if past := now.Sub(r.pace[0].at); past > 0 {
			r.Speed = max(0, int64(float64(bytes-r.pace[0].bytes)/past.Seconds())) // a file that fails takes its bytes back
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
	if c := q.count; c != nil && !c.Done {
		more = true
		if len(c.r.all)-c.Of != c.Items {
			c.look()
			news = true
		}
	}
	if o, at := t.opening, t.state.Opening; o != nil && at != nil {
		more = true
		if got := o.got.Load(); got != at.Got {
			t.state.Opening = &Opening{Name: at.Name, Got: got, Size: max(at.Size, got)}
			news = true
		}
	}
	if t.tabs.tick(t) {
		more = true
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
	t.queue.stopCount()
}

// waitUntil waits until wait returns, but not beyond end.
func waitUntil(end time.Time, wait func()) {
	done := make(chan struct{})
	go func() { defer close(done); wait() }()
	select {
	case <-done:
	case <-time.After(time.Until(end)):
	}
}
