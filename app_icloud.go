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
	// something. It is called once.
	Start(notice func())
}

// appSync is the app's side of the sync, through iCloud().
type appSync struct {
	once      sync.Once
	engine    *cloudsync.Engine
	store     appStore      // nil means this Mac's iCloud; tests set another
	firstWait time.Duration // 0 means firstNotice
	asked     chan struct{} // a pass is wanted
	noticed   chan struct{} // iCloud gave notice
	started   atomic.Bool
	first     atomic.Bool // the next pass waits for the first notice
}

func (a *App) iCloud() *appSync {
	s := &a.cloud
	s.once.Do(func() {
		if s.store == nil {
			s.store = iCloudStore{}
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
	s.store.Start(func() {
		signal1(s.noticed)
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
func (a *App) startICloud(ctx context.Context) <-chan struct{} {
	s := a.iCloud()
	done := make(chan struct{})
	a.askSync()
	go func() {
		defer close(done)
		if s.engine.On() {
			s.start()
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.asked:
			}
			if s.first.Swap(false) {
				select {
				case <-ctx.Done():
					return
				case <-s.noticed:
				case <-time.After(s.firstWait):
				}
			}
			a.syncPass()
		}
	}()
	return done
}

// syncPass does one pass and tells the page if the list is another one now.
func (a *App) syncPass() {
	o := a.iCloud().engine.Pass()
	if o.Err != nil {
		log.Printf("icloud sync: %v", withoutPath(o.Err))
	}
	if len(o.Changed)+len(o.Deleted) > 0 {
		a.emitEvent("connections:changed", nil)
	}
}

func withoutPath(err error) error {
	var file *fs.PathError
	if errors.As(err, &file) {
		return file.Err
	}
	return err
}

// ICloudState is what Settings shows of the sync.
type ICloudState struct {
	On bool `json:"on"`
}

// ICloudStatus never throws and asks iCloud nothing.
func (a *App) ICloudStatus() ICloudState { return ICloudState{On: a.iCloud().engine.On()} }

// SetICloudSync turns the sync on or off; "" or the sentence to show, and then it is as before.
func (a *App) SetICloudSync(on bool) string {
	s := a.iCloud()
	turn := s.engine.TurnOff
	if on {
		turn = s.engine.TurnOn
		if !s.started.Load() {
			s.first.Store(true) // before anything can ask for a pass
		}
	}
	if err := turn(); err != nil {
		return "Couldn't change iCloud sync: " + withoutPath(err).Error() + "."
	}
	if on {
		s.start()
		a.askSync()
	}
	a.emitEvent("icloud:changed", nil)
	return ""
}
