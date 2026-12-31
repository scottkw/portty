package main

// Phase 32 (SYNC-01, SYNC-02): iCloud sync through the app's own bindings. iCloud is
// testutil.Cloud, in memory; the other Mac is an engine with a folder of its own. The bridge to the
// real iCloud refuses in a test binary.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/cloudsync"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
	"github.com/scottkw/portty/internal/wakewatch"
)

// syncApp is an App with the iCloud of mac, running as after startup, and the number of times its
// page was told to read the connections again.
func syncApp(t *testing.T, mac *testutil.CloudMac) (app *App, told *atomic.Int32) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	return startSyncApp(t, mac)
}

// startSyncApp is a launch of Portty in the home folder that is set.
func startSyncApp(t *testing.T, mac *testutil.CloudMac) (*App, *atomic.Int32) {
	t.Helper()
	told := &atomic.Int32{}
	app := &App{emitEventFunc: func(name string, _ any) {
		if name == "connections:changed" {
			told.Add(1)
		}
	}}
	runSync(t, app, mac)
	return app, told
}

// runSync does what startup does for the sync, with the iCloud of mac.
func runSync(t *testing.T, app *App, mac *testutil.CloudMac) {
	t.Helper()
	app.cloud.store = mac
	if app.cloud.firstWait == 0 {
		app.cloud.firstWait = time.Millisecond
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := app.startICloud(ctx)
	t.Cleanup(func() { cancel(); <-done })
}

// otherMac is a second Mac with sync on.
func otherMac(t *testing.T, mac *testutil.CloudMac) (*cloudsync.Engine, *sshconn.Catalog) {
	t.Helper()
	dir := t.TempDir()
	list := sshconn.OpenCatalog(dir)
	e := cloudsync.New(mac, list, dir)
	if err := e.TurnOn(); err != nil {
		t.Fatal(err)
	}
	return e, list
}

func pass(t *testing.T, e *cloudsync.Engine) cloudsync.Outcome {
	t.Helper()
	o := e.Pass()
	if o.Err != nil {
		t.Fatal(o.Err)
	}
	return o
}

func TestSync_OneConnectionArrives(t *testing.T) {
	cloud := testutil.NewCloud()
	there, theirs := otherMac(t, cloud.Mac())
	want := sshconn.Connection{Name: "Büro", Host: "box.example", Port: "2222", User: "me", Auth: sshconn.AuthKey, KeyFile: "~/.ssh/id", Offer: sshconn.OfferKey}
	id, err := theirs.Save(want, nil)
	if err != nil {
		t.Fatal(err)
	}
	want.ID = id
	pass(t, there)
	cloud.Deliver()

	mine := cloud.Mac()
	app, told := syncApp(t, mine)
	if got := app.SetICloudSync(true); got != "" {
		t.Fatalf("turning it on: %s", got)
	}
	cloud.Deliver()
	testutil.WaitFor(t, 5*time.Second, func() bool { return len(app.ListConnections().Saved) == 1 }, "it never came")
	if got := app.ListConnections().Saved[0]; got.Connection != want || len(got.FieldErrors) != 0 {
		t.Errorf("arrived as %+v %v, want %+v", got.Connection, got.FieldErrors, want)
	}
	testutil.WaitFor(t, 5*time.Second, func() bool { return told.Load() == 1 }, "the page wasn't told")

	// And the other way: what is saved here is there after its next pass.
	back := saveOK(t, app, sshconn.Connection{Host: "back.example", Auth: sshconn.AuthAuto})
	testutil.WaitFor(t, 5*time.Second, func() bool {
		cloud.Deliver()
		pass(t, there)
		entries, _ := theirs.List()
		for _, e := range entries {
			if e.ID == back {
				return true
			}
		}
		return false
	}, "what was saved here never came there")
	if n := told.Load(); n != 1 {
		t.Errorf("the page was told %d times, want once: a pass that only sends says nothing", n)
	}
}

// Off means off: nothing is started, read or written, whatever happens in the app.
func TestSync_OffSendsNothing(t *testing.T) {
	testutil.ScratchSSH(t, "") // the stand-in Keychain
	wake := make(chan wakewatch.Reason)
	cloud := testutil.NewCloud()
	there, theirs := otherMac(t, cloud.Mac())
	if _, err := theirs.Save(sshconn.Connection{Host: "theirs.example", Auth: sshconn.AuthAuto}, nil); err != nil {
		t.Fatal(err)
	}
	pass(t, there)
	cloud.Deliver()

	mine := cloud.Mac()
	cloud.Deliver()
	app, told := syncApp(t, mine)
	app.wakeWatchFunc = func(context.Context) <-chan wakewatch.Reason { return wake }
	app.startWakeWatcher(context.Background())
	id := saveOK(t, app, sshconn.Connection{Host: "mine.example", Auth: sshconn.AuthAuto})
	if got := app.DeleteConnection(saveOK(t, app, sshconn.Connection{Host: "gone.example", Auth: sshconn.AuthAuto})); got != "" {
		t.Fatal(got)
	}
	app.ListConnections() // the page does this at launch and when the window gets the focus
	wake <- wakewatch.Woke
	close(wake)
	before, err := os.ReadFile(savedFile())
	if err != nil {
		t.Fatal(err)
	}
	app.syncPass() // whatever was asked for before has run after this
	starts, reads, writes := mine.Calls()
	if starts != 0 || reads != 0 || writes != 0 {
		t.Errorf("with sync off: %d starts, %d reads, %d writes", starts, reads, writes)
	}
	if after, _ := os.ReadFile(savedFile()); string(after) != string(before) || told.Load() != 0 {
		t.Errorf("the list changed, or the page was told %d times", told.Load())
	}
	if app.ICloudStatus().On {
		t.Error("sync is on by itself")
	}

	// Turned on and off again: from then on nothing either.
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	testutil.WaitFor(t, 5*time.Second, func() bool { return len(app.ListConnections().Saved) == 2 }, "sync on: nothing came")
	if got := app.SetICloudSync(false); got != "" {
		t.Fatal(got)
	}
	_, reads, writes = mine.Calls()
	app.SaveConnection(sshconn.Connection{ID: id, Host: "later.example", Auth: sshconn.AuthAuto}, nil)
	app.syncPass()
	if _, r, w := mine.Calls(); r != reads || w != writes {
		t.Errorf("turned off: %d more reads, %d more writes", r-reads, w-writes)
	}
	if n := len(app.ListConnections().Saved); n != 2 {
		t.Errorf("turning it off left %d connections, want 2", n)
	}
}

func TestSetICloudSync(t *testing.T) {
	app, _ := syncApp(t, testutil.NewCloud().Mac())
	if app.ICloudStatus().On {
		t.Error("on by itself")
	}
	if got := app.SetICloudSync(true); got != "" || !app.ICloudStatus().On {
		t.Errorf("on: %q, %+v", got, app.ICloudStatus())
	}
	readOnly(t)
	const want = "Couldn't change iCloud sync: permission denied."
	if got := app.SetICloudSync(false); got != want || !app.ICloudStatus().On {
		t.Errorf("a folder that can't be written: %q, on %v; want %q and still on", got, app.ICloudStatus().On, want)
	}
	if err := os.Chmod(configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := app.SetICloudSync(false); got != "" || app.ICloudStatus().On {
		t.Errorf("off: %q, %+v", got, app.ICloudStatus())
	}
	readOnly(t)
	if got := app.SetICloudSync(true); got != want || app.ICloudStatus().On {
		t.Errorf("a folder that can't be written: %q, on %v; want %q and still off", got, app.ICloudStatus().On, want)
	}
}

// idle waits until no pass is wanted and none runs, but for one that is just about to begin.
func idle(t *testing.T, app *App) {
	t.Helper()
	testutil.WaitFor(t, 5*time.Second, func() bool { return len(app.cloud.asked) == 0 }, "a pass is still wanted")
	app.syncPass() // it waits for one that runs
}

// has reports whether the list on disk has a connection to host. ListConnections would ask for a pass.
func has(host string) bool {
	entries, _ := catalog().List()
	return slices.ContainsFunc(entries, func(e sshconn.Entry) bool { return e.Host == host })
}

// One of the two real Macs never got iCloud's notice (27-RESULTS.md).
func TestSync_NoNotice(t *testing.T) {
	cloud := testutil.NewCloud()
	there, theirs := otherMac(t, cloud.Mac())
	arrives := func(app *App, host string) {
		t.Helper()
		idle(t, app)
		if _, err := theirs.Save(sshconn.Connection{Host: host, Auth: sshconn.AuthAuto}, nil); err != nil {
			t.Fatal(err)
		}
		pass(t, there)
		cloud.Deliver()
	}
	mine := cloud.Mac()
	mine.Quiet = true
	app, _ := syncApp(t, mine)
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}

	arrives(app, "focus.example")
	app.ListConnections() // what the page does then
	testutil.WaitFor(t, 5*time.Second, func() bool { return has("focus.example") }, "not after the focus")

	wake := make(chan wakewatch.Reason)
	app.wakeWatchFunc = func(context.Context) <-chan wakewatch.Reason { return wake }
	app.startWakeWatcher(context.Background())
	arrives(app, "wake.example")
	wake <- wakewatch.Woke
	close(wake)
	testutil.WaitFor(t, 5*time.Second, func() bool { return has("wake.example") }, "not after a wake")

	arrives(app, "launch.example")
	startSyncApp(t, mine)
	testutil.WaitFor(t, 5*time.Second, func() bool { return has("launch.example") }, "not after a launch")
}

func TestSync_OnePassAtATime(t *testing.T) {
	var hold atomic.Bool
	writing, release := make(chan struct{}, 9), make(chan struct{})
	cloud := testutil.NewCloud()
	mac := cloud.Mac()
	mac.OnWrite = func() {
		if hold.Load() {
			writing <- struct{}{}
			<-release
		}
	}
	app, _ := syncApp(t, mac)
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	hold.Store(true)
	saveOK(t, app, sshconn.Connection{Host: "first.example", Auth: sshconn.AuthAuto})
	<-writing // a pass has merged and is about to write
	hold.Store(false)
	_, before, _ := mac.Calls()
	saveOK(t, app, sshconn.Connection{Host: "meanwhile.example", Auth: sshconn.AuthAuto})
	var asked sync.WaitGroup
	for range 19 {
		asked.Go(app.askSync)
	}
	asked.Wait()
	close(release)
	inCloud := func() (n int) {
		mac.Upload()
		for _, value := range cloud.Server() {
			if s, _ := value.(string); strings.Contains(s, "meanwhile.example") {
				n++
			}
		}
		return n
	}
	testutil.WaitFor(t, 5*time.Second, func() bool { return inCloud() == 1 }, "what was saved during the pass was missed")
	if _, reads, _ := mac.Calls(); reads-before > 1 || len(app.cloud.asked) != 0 {
		t.Errorf("%d more passes, and wanted again: %d; want one more at most", reads-before, len(app.cloud.asked))
	}
}

// The app that a test forgets to give a storage must not find the real one.
func TestICloud_RealStoreIsTheDefault(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	if got := reflect.TypeOf(app.iCloud().store); got != reflect.TypeOf(iCloudStore{}) {
		t.Errorf("the default storage is %v", got)
	}
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	app.syncPass()
	if b, err := os.ReadFile(filepath.Join(configDir(), "icloud-sync.json")); err != nil || strings.Contains(string(b), "account") {
		t.Errorf("without an iCloud identity: %s, %v", b, err)
	}
}

// Turned on without an iCloud identity: the list goes to the first account that appears, once the
// storage of that account has said something.
func TestAccount_FirstWaits(t *testing.T) {
	cloud := testutil.NewCloud()
	mac := cloud.Mac()
	mac.SignIn(nil)
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	app.cloud.firstWait = time.Hour
	runSync(t, app, mac)
	saveOK(t, app, sshconn.Connection{Host: "mine.example", Auth: sshconn.AuthAuto})
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	if s := app.ICloudStatus(); !s.On || s.Case != "noAccount" || !s.NoAccount {
		t.Errorf("the status is %+v", s)
	}
	mac.Notify(0) // the wait after turning on ends
	testutil.WaitFor(t, 5*time.Second, func() bool { return !app.cloud.first.Load() && len(app.cloud.noticed) == 0 }, "the wait after turning on never ended")

	mac.SignIn([]byte("first"), cloudsync.NoticeIdentity)
	testutil.WaitFor(t, 5*time.Second, func() bool { return !app.ICloudStatus().NoAccount }, "the account wasn't taken")
	if _, reads, _ := mac.Calls(); reads != 0 {
		t.Errorf("%d reads before the storage said anything", reads)
	}
	mac.Notify(cloudsync.NoticeAccount)
	testutil.WaitFor(t, 5*time.Second, func() bool { _, _, writes := mac.Calls(); return writes == 1 }, "the list never went there")
	testutil.WaitFor(t, 5*time.Second, func() bool { return app.ICloudStatus().Case == "on" }, "the status never changed")
}

// Another account while Portty runs: off, the page is told, and the banner stays until it is seen.
func TestAccount_ChangedTellsThePage(t *testing.T) {
	mac := testutil.NewCloud().Mac()
	t.Setenv("HOME", t.TempDir())
	var app *App
	seen := make(chan ICloudState, 99)
	app = &App{emitEventFunc: func(name string, _ any) {
		if name == "icloud:changed" {
			seen <- app.ICloudStatus() // as the page does
		}
	}}
	runSync(t, app, mac)
	until := func(what string, right func(ICloudState) bool) {
		t.Helper()
		for {
			select {
			case s := <-seen:
				if right(s) {
					return
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("the page never heard of %s; it is %+v", what, app.ICloudStatus())
			}
		}
	}
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	idle(t, app)
	mac.SignIn([]byte("two"), cloudsync.NoticeAccount, cloudsync.NoticeIdentity)
	until("the other account", func(s ICloudState) bool {
		return s == ICloudState{Case: "account", Banner: "account"}
	})
	app.DismissICloudNotice()
	until("the end of the banner", func(s ICloudState) bool { return s == ICloudState{Case: "account"} })
}

func TestICloudStatus_Date(t *testing.T) {
	cloud := testutil.NewCloud()
	cloud.Put("c."+strings.Repeat("a", 32), `{"format":1,"host":"theirs.example"}`)
	mac := cloud.Mac()
	mac.Download()
	app, _ := syncApp(t, mac)
	if s := app.ICloudStatus(); s.On || s.Case != "off" || !s.Copy {
		t.Errorf("off: %+v", s)
	}
	before := time.Now().Truncate(time.Second)
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	testutil.WaitFor(t, 5*time.Second, func() bool { return app.ICloudStatus().Case == "arrived" }, "nothing arrived")
	if at, err := time.Parse(time.RFC3339, app.ICloudStatus().Date); err != nil || at.Before(before) || at.After(time.Now()) {
		t.Errorf("it arrived at %v, %v", at, err)
	}
}

// Remove from iCloud through the bindings: what the question says, what is left, the other Mac, and
// the marker after a restart.
func TestRemove_Bindings(t *testing.T) {
	cloud := testutil.NewCloud()
	there, theirs := otherMac(t, cloud.Mac())
	for _, host := range []string{"one.example", "two.example"} {
		if _, err := theirs.Save(sshconn.Connection{Host: host, Auth: sshconn.AuthAuto}, nil); err != nil {
			t.Fatal(err)
		}
	}
	pass(t, there)
	cloud.Deliver()
	mac := cloud.Mac()
	mac.Download()
	app, told := syncApp(t, mac)
	saveOK(t, app, sshconn.Connection{Host: "mine.example", Auth: sshconn.AuthAuto})
	idle(t, app)

	if n := app.ICloudOnlyCount(); n != 2 {
		t.Errorf("the question says %d, want 2", n)
	}
	mac.SignIn(nil)
	const want = "iCloud isn't available right now" // NO_ICLOUD in syncCopy.ts
	if n, got := app.ICloudOnlyCount(), app.RemoveICloudCopy(); n != -1 || got != want {
		t.Errorf("without an identity: %d, %q; want -1 and %q", n, got, want)
	}
	mac.SignIn([]byte("account"))
	if got := app.RemoveICloudCopy(); got != "" {
		t.Fatal(got)
	}
	if s := app.ICloudStatus(); s.On || s.Case != "removed" || s.Date == "" || s.Banner != "" || s.Copy {
		t.Errorf("the status is %+v", s)
	}
	if n := len(app.ListConnections().Saved); n != 1 || told.Load() != 0 {
		t.Errorf("the list has %d connections, and the page was told %d times", n, told.Load())
	}
	idle(t, app)

	// The marker never got to the server. A new start brings it there.
	mac.Drop()
	starts, _, _ := mac.Calls()
	again, _ := startSyncApp(t, mac)
	testutil.WaitFor(t, 5*time.Second, func() bool { return len(mac.Unsent()) == 1 }, "the marker wasn't written again")
	if n, _, _ := mac.Calls(); n != starts+1 {
		t.Errorf("the storage was started %d times more, want once", n-starts)
	}
	cloud.Deliver()
	pass(t, there)
	if s := there.Status(); s.On || s.Banner != cloudsync.OffRemoved {
		t.Errorf("the other Mac: %+v", s)
	}
	if entries, _ := theirs.List(); len(entries) != 2 {
		t.Errorf("the other Mac has %d connections", len(entries))
	}
	if again.ICloudStatus().On {
		t.Error("sync is on again")
	}
}
