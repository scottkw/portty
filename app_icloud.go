package main

// Phase 32 (SYNC-01, SYNC-02): when the saved connections are compared with iCloud. The sync itself
// is internal/cloudsync. One goroutine does the passes. Launch, the page's reading of the list (it
// does that whenever the window gets the focus), a wake, iCloud's notice and every own change ask for
// one: iCloud's notice alone isn't enough, one of the two real Macs never got it (27-RESULTS.md).

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/scottkw/portty/internal/cloudsync"
)

// firstNotice bounds the wait for iCloud's first download after sync is turned on. macOS can drop
// what is written before it; the next pass would make that good.
const firstNotice = 10 * time.Second

// appStore is the storage with what the app needs beside the sync.
type appStore interface {
	cloudsync.Store
	// Start asks macOS for the storage; notice runs on the main thread when another Mac changed
	// something, with macOS's reason. It is called once. If the storage has said its first word before, for the
	// present account, that is passed on.
	Start(notice func(reason int))
}

// macStore is this Mac's iCloud; icloud_vmpreview.go puts another in its place.
var macStore appStore = iCloudStore{}

// appSync is the app's side of the sync, through iCloud().
type appSync struct {
	once      sync.Once
	engine    *cloudsync.Engine
	store     appStore      // nil means this Mac's iCloud; tests set another
	firstWait time.Duration // 0 means firstNotice
	asked     chan struct{} // a pass is wanted
	noticed   chan struct{} // iCloud gave notice since the last pass
	started   atomic.Bool
	first     atomic.Bool // the next pass waits for the storage's first notice after the turn-on
	turning   sync.Mutex  // held while sync is turned on, and by a pass from its last look at first
}

func (a *App) iCloud() *appSync {
	s := &a.cloud
	s.once.Do(func() {
		if s.store == nil {
			s.store = macStore
		}
		if s.firstWait == 0 {
			s.firstWait = firstNotice
		}
		s.engine = cloudsync.New(s.store, catalog(), configDir())
		s.asked, s.noticed = make(chan struct{}, 1), make(chan struct{}, 1)
	})
	return s
}

// start asks for the storage, once.
func (s *appSync) start() {
	if s.started.Swap(true) {
		return
	}
	s.store.Start(func(reason int) {
		s.engine.Notice(reason)
		if reason != cloudsync.NoticeIdentity { // that says nothing about the first download
			signal1(s.noticed)
		}
		signal1(s.asked)
	})
}

// signal1 marks a channel of size one and never waits.
func signal1(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// askSync wants a pass soon. Any number of calls while one runs lead to one more.
func (a *App) askSync() { signal1(a.iCloud().asked) }

// startICloud does the passes until ctx ends, the first one now. The channel closes at the end.
//
// After each turn-on a pass waits for the storage, because it may still hold the records of the Apple Account
// before. Only a notice since the last pass counts: an earlier one was about that other account.
func (a *App) startICloud(ctx context.Context) <-chan struct{} {
	s := a.iCloud()
	done := make(chan struct{})
	a.askSync()
	go func() {
		defer close(done)
		if s.engine.Active() {
			s.start()
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.asked:
			}
			taken, err := s.engine.FirstAccount()
			if err != nil {
				log.Printf("icloud sync: %v", withoutPath(err))
			}
			if s.first.Swap(false) || taken {
				select {
				case <-ctx.Done():
					return
				case <-s.noticed:
				case <-time.After(s.firstWait):
				}
			}
			s.turning.Lock()
			if !s.first.Load() { // else it was turned on meanwhile, and the pass asked for then waits
				select {
				case <-s.noticed:
				default:
				}
				a.syncPass()
			}
			s.turning.Unlock()
		}
	}()
	return done
}

// syncPass does one pass and tells the page if the list is another one now. With sync on it also tells
// it to ask for the status again.
func (a *App) syncPass() {
	engine := a.iCloud().engine
	on := engine.On()
	o := engine.Pass()
	if o.Err != nil {
		log.Printf("icloud sync: %v", withoutPath(o.Err))
	}
	for _, id := range o.Deleted {
		a.sftpTabs().Forget("id:" + id) // as after a delete here
	}
	if len(o.Changed)+len(o.Deleted)+len(o.Marked) > 0 {
		a.emitEvent("connections:changed", nil)
	}
	if on {
		a.emitEvent("icloud:changed", nil)
	}
}

// withoutPath is err without the files' names: they have the user's folder in them.
func withoutPath(err error) error {
	var file *fs.PathError
	var rename *os.LinkError
	switch {
	case errors.As(err, &file):
		return file.Err
	case errors.As(err, &rename):
		return rename.Err
	}
	return err
}

// ICloudState is what Settings shows of the sync (cloudsync.Status). syncCopy.ts has the words.
type ICloudState struct {
	On        bool   `json:"on"`
	Ever      bool   `json:"ever"`
	Case      string `json:"case"`
	Count     int    `json:"count"`
	Date      string `json:"date"` // RFC 3339, or ""
	Copy      bool   `json:"copy"`
	NoAccount bool   `json:"noAccount"`
	Banner    string `json:"banner"`
}

// ICloudStatus never throws. With sync off it asks iCloud only whether there is a copy.
func (a *App) ICloudStatus() ICloudState {
	s := a.iCloud().engine.Status()
	date := ""
	if !s.At.IsZero() {
		date = s.At.Format(time.RFC3339)
	}
	return ICloudState{On: s.On, Ever: s.Ever, Case: string(s.Case), Count: s.Count, Date: date, Copy: s.Copy, NoAccount: s.NoAccount, Banner: s.Banner}
}

// DismissICloudNotice takes the banner away for good.
func (a *App) DismissICloudNotice() {
	if err := a.iCloud().engine.DismissNotice(); err != nil {
		log.Printf("icloud sync: %v", withoutPath(err))
	}
	a.emitEvent("icloud:changed", nil)
}

// SetICloudSync turns the sync on or off; "" or the sentence to show, and then it is as before.
func (a *App) SetICloudSync(on bool) string {
	s := a.iCloud()
	var err error
	if on {
		s.turning.Lock()
		if err = s.engine.TurnOn(); err == nil {
			s.first.Store(true)
		}
		s.turning.Unlock()
	} else {
		err = s.engine.TurnOff()
	}
	if err != nil {
		return "Couldn't change iCloud sync: " + withoutPath(err).Error() + "."
	}
	if on {
		s.start()
		a.askSync()
	}
	a.emitEvent("icloud:changed", nil)
	return ""
}

// KeepConnection keeps a connection that another Mac deleted on this Mac, for good and without sync.
// It returns "", or why that couldn't be stored.
func (a *App) KeepConnection(id string) string {
	if err := catalog().Keep(id); err != nil {
		return withoutPath(err).Error()
	}
	return ""
}

// DeletedNoticeSeen stores that the user has closed the question about these marked connections.
func (a *App) DeletedNoticeSeen(ids []string) {
	if err := catalog().MarkSeen(ids); err != nil {
		log.Printf("connections: %v", withoutPath(err))
	}
}

// ICloudOnlyCount is for the question before a removal: the connections in iCloud that this Mac doesn't
// have, or -1 when iCloud can't be asked.
func (a *App) ICloudOnlyCount() int {
	n, err := a.iCloud().engine.OnlyInICloud()
	if err != nil {
		return -1
	}
	return n
}

// RemoveICloudCopy takes the connections out of iCloud and turns sync off, here and then on the other
// Macs. It returns "", or why it couldn't: then nothing was changed.
func (a *App) RemoveICloudCopy() string {
	if err := a.iCloud().engine.RemoveCopy(); err != nil {
		log.Printf("icloud sync: removing the copy: %v", withoutPath(err))
		return withoutPath(err).Error()
	}
	a.emitEvent("icloud:changed", nil)
	return ""
}
