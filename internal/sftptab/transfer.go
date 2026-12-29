package sftptab

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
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
	Case     string `json:"case"`     // file, file_on_folder, link, other: what the new file meets
	Name     string `json:"name"`     // the existing item's own spelling
	New      string `json:"new"`      // the new item's
	Folder   string `json:"folder"`   // its own name
	KeepBoth string `json:"keepBoth"` // the name the new item would get
	Now      Stamp  `json:"now"`
	Then     Stamp  `json:"then"`     // the new one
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
	return failed(errors.New("transfers aren't built yet"), "")
}

// Transfers are up to count rows from first on.
func (t *Tab) Transfers(first, count int) []Row {
	return nil
}

// Unfinished counts the transfers of all tabs that aren't over.
func (t *Tabs) Unfinished() (n int) {
	return 0
}

// changed tells the page about the rows; t.mu is held.
func (t *Tab) changed() { t.set(t.tell) }

// tell puts the rows' numbers and the question into s. The question on show stays
// until it is over: another one must not slip under a click meant for it.
func (t *Tab) tell(s *State) {
}

type openFile interface {
	source
	io.Closer
}

// drop fails the rows that wait for a turn or an answer: the link is gone.
func (q *queue) drop() {
}

// sweep removes what earlier connections to this server left there. It knows only
// names this tab made up itself, and never one of a whole new file. t.mu is held.
func (t *Tab) sweep() {
}

// AnswerConflict answers the question id, once: replace, skip, keep_both, or
// cancel, which ends all that was started together. Anything else does nothing.
func (t *Tab) AnswerConflict(id int, action string) {
}

// CancelTransfers cancels rows, or all without IDs. It never waits for the server.
func (t *Tab) CancelTransfers(ids []int) {
}

// RetryTransfers starts failed and cancelled rows again, or all of them without IDs.
func (t *Tab) RetryTransfers(ids []int) {
}

// ClearTransfers takes the rows that are over off the list.
func (t *Tab) ClearTransfers() {
}

// tick tells the page how far the rows are, and which folder on show got files. It
// reports whether there is more to come.
func (t *Tab) tick(now time.Time) bool {
	return false
}

// stopTransfers cancels every row of a tab that closes.
func (t *Tab) stopTransfers() {
}

// settle waits until the rows have cleared up, but not beyond end.
func (t *Tab) settle(end time.Time) {
}
