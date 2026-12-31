package main

// Phase 32 (SYNC-01, SYNC-02): iCloud sync through the app's own bindings. iCloud is
// testutil.Cloud, in memory; the other Mac is an engine with a folder of its own. The bridge to the
// real iCloud refuses in a test binary.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/cloudsync"
	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/keychain"
	"github.com/scottkw/portty/internal/sftptab"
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
func runSync(t *testing.T, app *App, mac appStore) {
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
	if got := app.DeleteConnection(saveOK(t, app, sshconn.Connection{Host: "gone.example", Auth: sshconn.AuthAuto}), nil); got != "" {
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

// Opening, and the rename at the end of a save: neither error may show the user's folder.
func TestWithoutPath(t *testing.T) {
	home := t.TempDir()
	_, opening := os.Open(filepath.Join(home, "a"))
	renaming := os.Rename(filepath.Join(home, "a"), filepath.Join(home, "b"))
	for _, err := range []error{opening, renaming, fmt.Errorf("save: %w", renaming)} {
		if got := withoutPath(err).Error(); got != "no such file or directory" {
			t.Errorf("%T gives %q", err, got)
		}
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

// Another account while Portty runs, and the user turns sync on for it: nothing is read before the storage has
// said something since, because it may still hold the records of the account before.
func TestAccount_AnotherWaits(t *testing.T) {
	mac := testutil.NewCloud().Mac()
	var mayRead atomic.Bool
	mac.OnRead = func() {
		if !mayRead.Load() {
			t.Error("it read before the storage said anything")
		}
	}
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	app.cloud.firstWait = time.Hour
	runSync(t, app, mac)
	waits := func() {
		t.Helper()
		testutil.WaitFor(t, 5*time.Second, func() bool { return !app.cloud.first.Load() }, "no pass was asked for")
		_, before, _ := mac.Calls()
		mayRead.Store(true)
		mac.Notify(cloudsync.NoticeAccount)
		testutil.WaitFor(t, 5*time.Second, func() bool { _, now, _ := mac.Calls(); return now > before }, "it never read")
		mac.Notify(0) // one more, which nobody waits for
		testutil.WaitFor(t, 5*time.Second, func() bool { return len(app.cloud.asked)+len(app.cloud.noticed) == 0 }, "nobody took the notice")
	}
	turnOn := func() {
		t.Helper()
		mayRead.Store(false)
		if got := app.SetICloudSync(true); got != "" {
			t.Fatal(got)
		}
	}
	turnOff := func() {
		t.Helper()
		if got := app.SetICloudSync(false); got != "" {
			t.Fatal(got)
		}
	}
	turnOn()
	waits()

	mac.SignIn([]byte("two"), cloudsync.NoticeIdentity)
	testutil.WaitFor(t, 5*time.Second, func() bool { return app.ICloudStatus().Case == "account" }, "sync never went off")
	turnOn()
	waits()
	for range 20 { // a pass that is just about to run hasn't waited, so it mustn't
		turnOff()
		app.askSync()
		turnOn()
		waits()
	}
}

// earlyMac is a storage that spoke before it was started, as the bridge passes that on.
type earlyMac struct{ *testutil.CloudMac }

func (m earlyMac) Start(notice func(int)) {
	m.CloudMac.Start(notice)
	notice(0)
}

// The first turn-on of a launch doesn't wait for a word that the storage has already said. A later one does.
func TestAccount_SpokeBefore(t *testing.T) {
	mac := testutil.NewCloud().Mac()
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	app.cloud.firstWait = time.Hour
	runSync(t, app, earlyMac{mac})
	reads := func() int { _, n, _ := mac.Calls(); return n }
	turn := func(on bool) {
		t.Helper()
		if got := app.SetICloudSync(on); got != "" {
			t.Fatal(got)
		}
	}
	turn(true)
	testutil.WaitFor(t, 5*time.Second, func() bool { return reads() > 0 }, "it waited for a second word")
	testutil.WaitFor(t, 5*time.Second, func() bool { return len(app.cloud.asked)+len(app.cloud.noticed) == 0 }, "nobody took the notice")
	turn(false)
	before := reads()
	turn(true)
	testutil.WaitFor(t, 5*time.Second, func() bool { return !app.cloud.first.Load() }, "no pass was asked for")
	if n := reads(); n != before {
		t.Errorf("the second time it read %d times at once", n-before)
	}
	mac.Notify(0)
	testutil.WaitFor(t, 5*time.Second, func() bool { return reads() > before }, "it never read")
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
		return s == ICloudState{Ever: true, Case: "account", Banner: "account"}
	})
	app.DismissICloudNotice()
	until("the end of the banner", func(s ICloudState) bool { return s == ICloudState{Ever: true, Case: "account"} })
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

// arriving is an app with sync on and one connection, which another Mac has too. gone deletes it there
// and waits until this Mac has dealt with that.
func arriving(t *testing.T) (app *App, id, dir string, told *atomic.Int32, gone func()) {
	t.Helper()
	dir = testutil.ScratchSSH(t, "") // the stand-in Keychain
	cloud := testutil.NewCloud()
	there, theirs := otherMac(t, cloud.Mac())
	app, told = syncApp(t, cloud.Mac())
	id = saveOK(t, app, sshconn.Connection{Name: "Office", Host: "secret.example", Auth: sshconn.AuthAuto})
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	meet := func(there *cloudsync.Engine) {
		t.Helper()
		idle(t, app)
		cloud.Deliver()
		pass(t, there)
		cloud.Deliver()
		app.syncPass()
	}
	meet(there)
	if entries, _ := theirs.List(); len(entries) != 1 {
		t.Fatalf("the other Mac has %v", entries)
	}
	t.Cleanup(func() { // whatever happened: no detail of a deleted one is in iCloud
		app.syncPass()
		cloud.Deliver()
		if app.ICloudStatus().Case == "removed" {
			return
		}
		if s, _ := cloud.Server()["c."+id].(string); !strings.Contains(s, "deletedAt") || strings.Contains(s, "secret") {
			t.Errorf("iCloud holds %s", s)
		}
	})
	return app, id, dir, told, func() {
		t.Helper()
		if err := theirs.Delete(id); err != nil {
			t.Fatal(err)
		}
		meet(there)
	}
}

func item(t *testing.T, id, kind, data string) {
	t.Helper()
	if err := keychain.Write(id+":"+kind, "u@h", []byte(data)); err != nil {
		t.Fatal(err)
	}
}

func TestArriving_NoKey(t *testing.T) {
	app, id, _, told, gone := arriving(t)
	keep := saveOK(t, app, sshconn.Connection{Host: "keep.example", Auth: sshconn.AuthAuto})
	savedItems(t, keep)
	item(t, id, "password", "p")
	item(t, id, "passphrase", "pp")
	folders := filepath.Join(configDir(), "sftp-folders.json")
	entry := `{"local":"/tmp","server":"/srv"}`
	if err := os.WriteFile(folders, []byte(`{"id:`+id+`":`+entry+`,"id:`+keep+`":`+entry+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	before := told.Load()
	gone()
	testutil.WaitFor(t, 5*time.Second, func() bool { return told.Load() == before+1 }, "the page wasn't told once")
	if got := app.ListConnections().Saved; len(got) != 1 || got[0].ID != keep {
		t.Errorf("the list is %+v", got)
	}
	if n, other := itemsOf(t, id), itemsOf(t, keep); n != 0 || other != 3 {
		t.Errorf("%d items of the deleted one and %d of the other, want 0 and 3", n, other)
	}
	// What a delete here does for the SFTP tabs.
	if b, err := os.ReadFile(folders); err != nil || strings.Contains(string(b), id) || !strings.Contains(string(b), keep) {
		t.Errorf("the last folders: %s, %v", b, err)
	}
}

func TestArriving_OwnKey(t *testing.T) {
	app, id, _, told, gone := arriving(t)
	savedItems(t, id)
	before := told.Load()
	gone()
	want := sshconn.Entry{Connection: sshconn.Connection{ID: id, Name: "Office", Host: "secret.example", Auth: sshconn.AuthAuto}, State: sshconn.Marked}
	is := func(when string) {
		t.Helper()
		got := app.ListConnections().Saved
		if len(got) != 1 || len(got[0].FieldErrors) != 0 {
			t.Fatalf("%s: %+v", when, got)
		}
		got[0].FieldErrors = nil
		if !reflect.DeepEqual(got[0].Entry, want) {
			t.Errorf("%s: %+v, want %+v", when, got[0].Entry, want)
		}
		if n := itemsOf(t, id); n != 3 {
			t.Errorf("%s: %d items left", when, n)
		}
	}
	is("marked")
	testutil.WaitFor(t, 5*time.Second, func() bool { return told.Load() == before+1 }, "the page wasn't told once")
	if target, _, err := sshconn.SavedTarget(configDir(), id); err != nil || target.Host != "secret.example" {
		t.Errorf("it doesn't work any more: %+v, %v", target, err)
	}
	app.DeletedNoticeSeen([]string{id})
	want.Seen = true
	is("seen")
	saveOK(t, app, sshconn.Connection{ID: id, Name: "Office 2", Host: "secret.example", Auth: sshconn.AuthAuto})
	want.Name = "Office 2"
	is("edited")
	if got := app.SetICloudSync(false); got != "" {
		t.Fatal(got)
	}
	is("sync off")
}

// A locked Keychain can't rule a key out.
func TestArriving_CantTell(t *testing.T) {
	for _, state := range []string{"locked", "unusable"} {
		t.Run(state, func(t *testing.T) {
			app, id, dir, _, gone := arriving(t)
			item(t, id, "password", "p")
			marker := filepath.Join(dir, "keychain-"+state)
			if err := os.WriteFile(marker, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			gone()
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			app.syncPass() // it is the user's choice now, also once the Keychain answers
			got := app.ListConnections().Saved
			if len(got) != 1 || got[0].State != sshconn.Marked || !got[0].Unsure || itemsOf(t, id) != 1 {
				t.Errorf("%+v, %d items", got, itemsOf(t, id))
			}
		})
	}
}

// The only copy of a private key, its file long gone.
func TestArriving_KeyWithoutFile(t *testing.T) {
	app, _, _, _, gone := arriving(t)
	id := app.ListConnections().Saved[0].ID
	saveOK(t, app, sshconn.Connection{ID: id, Host: "secret.example", Auth: sshconn.AuthKey, KeyFile: "~/.ssh/gone"})
	const key = "-----BEGIN OPENSSH PRIVATE KEY-----\nonly copy\n"
	item(t, id, "key", key)
	gone()
	for range 10 {
		app.syncPass()
	}
	if got, err := keychain.Read(id + ":key"); err != nil || string(got) != key {
		t.Errorf("the key is %q, %v", got, err)
	}
	if target, _, err := sshconn.SavedTarget(configDir(), id); err != nil || target.KeyFile == "" {
		t.Errorf("it can't be used: %+v, %v", target, err)
	}
}

// The choice through the binding; what it means for the sync is internal/cloudsync's TestKeep.
func TestKeep(t *testing.T) {
	app, id, _, _, gone := arriving(t)
	savedItems(t, id)
	gone()
	state := func(when, want string) {
		t.Helper()
		if got := app.ListConnections().Saved; len(got) != 1 || got[0].State != want || itemsOf(t, id) != 3 {
			t.Errorf("%s: %+v, %d items; want %s", when, got, itemsOf(t, id), want)
		}
	}
	idle(t, app)
	readOnly(t)
	if got := app.KeepConnection(id); got != "permission denied" {
		t.Errorf("a folder that can't be written: %q", got)
	}
	state("couldn't be stored", sshconn.Marked)
	if err := os.Chmod(configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := app.KeepConnection(id); got != "" {
		t.Fatal(got)
	}
	state("kept", sshconn.Kept)
	app.syncPass()
	state("after a pass", sshconn.Kept)
}

// What a delete here does in iCloud, with sync on, off, and for one that another Mac deleted before.
func TestDeleteConnection_Synced(t *testing.T) {
	testutil.ScratchSSH(t, "") // the stand-in Keychain
	cloud := testutil.NewCloud()
	mac := cloud.Mac()
	app, _ := syncApp(t, mac)
	if app.ICloudStatus().Ever {
		t.Error("sync was never on")
	}
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	ids := map[string]string{}
	for _, name := range []string{"on", "off", "marked", "kept"} {
		ids[name] = saveOK(t, app, sshconn.Connection{Host: name + ".example", Auth: sshconn.AuthAuto})
	}
	settle := func() {
		t.Helper()
		idle(t, app)
		cloud.Deliver()
	}
	settle()
	in := func(name string) string {
		s, _ := cloud.Server()["c."+ids[name]].(string)
		return s
	}
	gone := func(name string) bool {
		return strings.Contains(in(name), "deletedAt") && !strings.Contains(in(name), "example")
	}
	remove := func(name string) {
		t.Helper()
		if got := app.DeleteConnection(ids[name], nil); got != "" {
			t.Fatal(got)
		}
	}
	for name := range ids {
		if !strings.Contains(in(name), name+".example") {
			t.Fatalf("iCloud holds %q of %s", in(name), name)
		}
	}

	remove("on")
	settle()
	if !gone("on") {
		t.Errorf("sync on: iCloud holds %s", in("on"))
	}

	// Another Mac deletes two that have an own key here.
	const theirs = `{"format":1,"updatedAt":"2026-01-01T00:00:00Z","deletedAt":"2026-01-01T00:00:00Z"}`
	for _, name := range []string{"marked", "kept"} {
		item(t, ids[name], "key", "k")
		cloud.Put("c."+ids[name], theirs)
	}
	mac.Download()
	settle()
	if got := app.KeepConnection(ids["kept"]); got != "" {
		t.Fatal(got)
	}
	settle()
	remove("marked")
	remove("kept")
	settle()
	if len(app.ListConnections().Saved) != 1 || itemsOf(t, ids["marked"])+itemsOf(t, ids["kept"]) != 0 {
		t.Errorf("left are %+v", app.ListConnections().Saved)
	}
	if in("marked") != theirs || in("kept") != theirs {
		t.Errorf("iCloud got something new: %s and %s", in("marked"), in("kept"))
	}

	if got := app.SetICloudSync(false); got != "" {
		t.Fatal(got)
	}
	if s := app.ICloudStatus(); s.On || !s.Ever {
		t.Errorf("turned off: %+v", s)
	}
	remove("off")
	settle()
	if gone("off") {
		t.Error("sync off, and the deletion was sent")
	}
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	settle()
	if !gone("off") {
		t.Errorf("sync on again: iCloud holds %s", in("off"))
	}
}

// What a delete here does in iCloud Keychain while sync is on, or was never on.
func TestDeleteConnection_SyncedSignIns(t *testing.T) {
	testutil.ScratchSSH(t, "")
	shared := t.TempDir()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", shared)
	cloud := testutil.NewCloud()
	mac := cloud.Mac()
	app, _ := syncApp(t, mac)
	ids := map[string]string{}
	for _, name := range []string{"never", "on", "no access", "marked", "kept"} {
		ids[name] = saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	}
	try := func(name string, told []string, want string, there bool, own, synced int) {
		t.Helper()
		id := ids[name]
		if got := app.DeleteConnection(id, told); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		if is := slices.ContainsFunc(app.ListConnections().Saved, func(c SavedConnection) bool { return c.ID == id }); is != there {
			t.Errorf("%s: in the list: %v", name, is)
		}
		if n, s := itemsOf(t, id), syncedOf(t, id); n != own || s != synced {
			t.Errorf("%s: %d own items and %d in iCloud Keychain, want %d and %d", name, n, s, own, synced)
		}
	}
	for _, id := range ids {
		savedItems(t, id)
		syncedItems(t, id)
	}
	try("never", nil, "", false, 0, 2)

	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	idle(t, app)
	try("on", nil, "changed", true, 3, 2) // its question was about none
	t.Cleanup(func() { keychain.OnTestChange = nil })
	keychain.OnTestChange = func(synced bool, _ string, data []byte) ([]byte, error) {
		if synced {
			return nil, keychain.ErrLocked
		}
		t.Error("an own one went before iCloud's")
		return data, nil
	}
	try("on", allKinds, "icloud", true, 3, 2)
	keychain.OnTestChange = nil
	try("on", allKinds, "", false, 0, 0)

	t.Setenv("PORTTY_TEST_SYNCED_DIR", "") // a build without iCloud Keychain
	if got := app.DeleteConnection(ids["no access"], nil); got != "" || itemsOf(t, ids["no access"]) != 0 {
		t.Errorf("no access: %q", got)
	}
	t.Setenv("PORTTY_TEST_SYNCED_DIR", shared)

	idle(t, app)
	cloud.Deliver()
	// Another Mac deleted these two. What is in iCloud Keychain was that Mac's to remove.
	for _, name := range []string{"marked", "kept"} {
		cloud.Put("c."+ids[name], `{"format":1,"updatedAt":"2026-01-01T00:00:00Z","deletedAt":"2026-01-01T00:00:00Z"}`)
	}
	mac.Download()
	idle(t, app)
	for _, c := range app.ListConnections().Saved {
		if c.State != sshconn.Marked {
			t.Fatalf("%+v isn't marked", c)
		}
	}
	if got := app.KeepConnection(ids["kept"]); got != "" {
		t.Fatal(got)
	}
	try("marked", allKinds, "", false, 0, 2)
	try("kept", allKinds, "", false, 0, 2)
	idle(t, app)
	if syncedOf(t, ids["marked"])+syncedOf(t, ids["kept"]) != 4 {
		t.Error("a pass removed what is in iCloud Keychain")
	}
}

// Another Mac turned a switch on, and its item reaches this Mac after the connection was deleted here: it goes too,
// one kind after another, and nothing but the notes is asked for.
func TestDeleteConnection_ItemsArriveLater(t *testing.T) {
	testutil.ScratchSSH(t, "")
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	cloud := testutil.NewCloud()
	mac := cloud.Mac()
	app, _ := syncApp(t, mac)
	id := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	stays := saveOK(t, app, sshconn.Connection{Host: "s", Auth: sshconn.AuthAuto})
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	idle(t, app)
	if got := app.DeleteConnection(id, nil); got != "" { // its question knew of none
		t.Fatal(got)
	}
	idle(t, app)
	for _, kind := range []string{"password", "key"} {
		for _, id := range []string{id, stays} {
			if err := keychain.WriteSynced(id+":"+kind, "u@h\n\nW1", []byte("late")); err != nil {
				t.Fatal(err)
			}
		}
		again, _ := startSyncApp(t, mac)
		idle(t, again)
		if n := syncedOf(t, id); n != 0 {
			t.Errorf("%d items stay in iCloud Keychain after a late %s", n, kind)
		}
	}
	if n := syncedOf(t, stays); n != 2 {
		t.Errorf("the other connection has %d, want 2", n)
	}
}

// Deleted while sync was off: iCloud's stay for the other Macs until this one sends the deletion.
func TestDeleteConnection_SyncOffThenOn(t *testing.T) {
	for _, account := range []string{"account", "another"} { // the first is the one from before
		t.Run(account, func(t *testing.T) {
			testutil.ScratchSSH(t, "")
			t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
			cloud := testutil.NewCloud()
			mac := cloud.Mac()
			app, _ := syncApp(t, mac)
			id := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
			stays := saveOK(t, app, sshconn.Connection{Host: "s", Auth: sshconn.AuthAuto})
			savedItems(t, id, stays)
			syncedItems(t, id, stays)
			turn := func(on bool) {
				t.Helper()
				if got := app.SetICloudSync(on); got != "" {
					t.Fatal(got)
				}
				idle(t, app)
				cloud.Deliver()
			}
			turn(true)
			turn(false)
			if got := app.DeleteConnection(id, nil); got != "" {
				t.Fatal(got)
			}
			idle(t, app)
			if n, s := itemsOf(t, id), syncedOf(t, id); n != 0 || s != 2 {
				t.Errorf("sync off: %d own items and %d in iCloud Keychain, want 0 and 2", n, s)
			}

			mac.SignIn([]byte(account))
			keychain.OnTestChange = func(synced bool, _ string, data []byte) ([]byte, error) {
				if s, _ := cloud.Server()["c."+id].(string); synced && data == nil && !strings.Contains(s, "deletedAt") && !mac.Unsent()["c."+id] {
					t.Error("they go before the deletion")
				}
				return data, nil
			}
			t.Cleanup(func() { keychain.OnTestChange = nil })
			turn(true)
			want := map[string]int{"account": 0, "another": 2}[account]
			if s := syncedOf(t, id); s != want {
				t.Errorf("on again: %d in iCloud Keychain, want %d", s, want)
			}
			if itemsOf(t, stays) != 3 || syncedOf(t, stays) != 2 {
				t.Error("the other connection's went too")
			}
		})
	}
}

// T-32-38: what another Mac did, a deletion or the removal of the copy, takes nothing from iCloud Keychain.
func TestArriving_LeavesICloudAlone(t *testing.T) {
	for name, x := range map[string]struct {
		own     []string // kinds with an own copy here
		locked  bool
		kept    bool
		removed bool // the copy in iCloud, as well
	}{
		"nothing own":        {},
		"no key":             {own: []string{"password", "passphrase"}},
		"an own key":         {own: allKinds},
		"kept":               {own: allKinds, kept: true},
		"can't tell":         {own: []string{"password"}, locked: true},
		"a marker, no key":   {removed: true},
		"a marker and a key": {own: allKinds, removed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
			app, id, dir, _, gone := arriving(t)
			syncedItems(t, id)
			for _, kind := range x.own {
				item(t, id, kind, "x")
			}
			t.Cleanup(func() { keychain.OnTestChange = nil })
			keychain.OnTestChange = func(synced bool, account string, data []byte) ([]byte, error) {
				if synced {
					t.Errorf("iCloud Keychain is changed: %s", account)
				}
				return data, nil
			}
			if x.locked {
				unlock := lockKeychain(t, dir)
				gone()
				unlock()
			} else {
				gone()
			}
			if x.kept {
				if got := app.KeepConnection(id); got != "" {
					t.Fatal(got)
				}
			}
			if x.removed {
				var on string
				values, _, _ := app.cloud.store.Read()
				for key := range values {
					if strings.HasPrefix(key, "on.") {
						on += `"` + strings.TrimPrefix(key, "on.") + `",`
					}
				}
				marker := `{"date":"2026-01-01T00:00:00Z","ids":[` + strings.TrimSuffix(on, ",") + `]}`
				if err := app.cloud.store.Write(map[string]string{"rm." + strings.Repeat("0", 32): marker}, nil); err != nil {
					t.Fatal(err)
				}
				app.syncPass()
				if app.ICloudStatus().On {
					t.Error("the marker turned nothing off")
				}
			}
			for range 2 {
				app.syncPass()
			}
			if n := syncedOf(t, id); n != 2 {
				t.Errorf("%d items in iCloud Keychain, want 2", n)
			}
		})
	}
}

// openTabs is an app with sync on, a server, and an SSH tab and an SFTP tab to it whose password is
// saved. Both have lost their link. theirs is the other Mac's list, and arrive brings its change here.
type openTabs struct {
	app    *App
	page   *sftpPage
	sftp   string // the tab
	ssh    *viewer
	conn   sshconn.Connection
	theirs *sshconn.Catalog
	arrive func()
}

func tabsOpen(t *testing.T, srv *testutil.SSHD, known string) *openTabs {
	t.Helper()
	dir := testutil.ScratchSSH(t, "")
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(known), 0o600); err != nil {
		t.Fatal(err)
	}
	home, old := t.TempDir(), sftpHome
	sftpHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { sftpHome = old })
	app := testApp(t)
	// A reconnect waits for the service: this test's, not the one that HOME would name.
	t.Setenv("PORTTY_TEST_DAEMON_SOCKET", fmt.Sprintf("/tmp/aht%d_%d.sock", os.Getpid(), testSockSeq.Load()))
	o := &openTabs{app: app, page: newSFTPPage(t, app, "first")}
	t.Cleanup(app.closeSFTP)
	cloud := testutil.NewCloud()
	there, theirs := otherMac(t, cloud.Mac())
	o.theirs = theirs
	runSync(t, app, cloud.Mac())
	if got := app.SetICloudSync(true); got != "" {
		t.Fatal(got)
	}
	o.conn = sshconn.Connection{Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), User: "tester", Auth: sshconn.AuthPassword}
	o.conn.ID = saveOK(t, app, o.conn)
	o.arrive = func() {
		t.Helper()
		idle(t, app)
		cloud.Deliver()
		pass(t, there)
		cloud.Deliver()
		app.syncPass()
	}
	o.arrive()

	o.sftp = o.page.open(o.conn.ID)
	o.page.list(o.sftp)
	if got := app.AnswerSFTPSave(o.sftp, o.page.question(o.sftp).ID, "save"); got != "saved" {
		t.Fatal(got)
	}
	res := app.CreateSSHSession(daemon.SSHSessionRequest{ConnectionID: o.conn.ID, Name: "box", Cols: 200, Rows: 24})
	if res.SessionID == "" {
		t.Fatalf("CreateSSHSession = %+v", res)
	}
	t.Cleanup(func() { _ = app.client.KillSession(res.SessionID) })
	o.ssh = joinViewer(t, app, res.SessionID)
	o.ssh.expect("signing in with the saved password")
	o.ssh.expect("ready")
	srv.Reset()
	o.page.until(o.sftp, sftptab.LinkLost)
	o.ssh.expect("Press Return to reconnect")
	return o
}

func TestOpenTab_EditedElsewhere(t *testing.T) {
	serve := testutil.SFTPServer(t.TempDir())
	first := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "first", Greeting: "ready\r\n", SFTP: serve})
	second := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "second", Greeting: "at the second\r\n", SFTP: serve})
	o := tabsOpen(t, first, first.KnownHostsLine(first.HostKey)+second.KnownHostsLine(second.HostKey))
	edited := o.conn
	edited.Port = strconv.Itoa(second.Port)
	if _, err := o.theirs.Save(edited, nil); err != nil {
		t.Fatal(err)
	}
	o.arrive()
	o.page.mu.Lock()
	o.page.typed = "second"
	o.page.mu.Unlock()

	_, asked, _ := o.page.told(o.sftp)
	o.app.ReconnectSFTP(o.sftp)
	o.page.until(o.sftp, sftptab.LinkUp)
	if s, now, _ := o.page.told(o.sftp); s.Port != second.Port || now != asked+1 {
		t.Errorf("SFTP: port %d, asked %d times; want %d and once", s.Port, now-asked, second.Port)
	}
	o.ssh.typeKeys("\r")
	o.ssh.expect("Portty: this connection's details changed since the sign-in was saved, so the saved one isn't used.")
	o.ssh.expect("password:")
	o.ssh.typeKeys("second\r")
	o.ssh.expect("at the second")
	if n := second.AuthAttempts(); n != 2 { // what was typed, once in each tab
		t.Errorf("the second server got %d passwords, want 2: the saved one is for the first", n)
	}
	if n := first.Accepted(); n != 2 {
		t.Errorf("the first server was asked again: %d connections", n)
	}
}

func TestOpenTab_DeletedElsewhere(t *testing.T) {
	for _, own := range []bool{true, false} {
		t.Run(fmt.Sprintf("own key %v", own), func(t *testing.T) {
			srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "first", Greeting: "ready\r\n", SFTP: testutil.SFTPServer(t.TempDir())})
			o := tabsOpen(t, srv, srv.KnownHostsLine(srv.HostKey))
			if own {
				item(t, o.conn.ID, "key", "k")
			}
			if err := o.theirs.Delete(o.conn.ID); err != nil {
				t.Fatal(err)
			}
			o.arrive()
			o.app.ReconnectSFTP(o.sftp)
			o.ssh.typeKeys("\r")
			if own {
				o.page.until(o.sftp, sftptab.LinkUp)
				testutil.WaitFor(t, 15*time.Second, func() bool { return strings.Count(o.ssh.output(), "ready") == 2 }, "it never reconnected")
				if n := itemsOf(t, o.conn.ID); n != 2 {
					t.Errorf("%d items left, want 2", n)
				}
				return
			}
			o.page.until(o.sftp, sftptab.LinkGone)
			o.ssh.expect("Portty: this connection was deleted, so this tab can't reconnect.")
			if n := srv.Accepted(); n != 2 {
				t.Errorf("%d connections, want no more than the first two", n)
			}
			if n := itemsOf(t, o.conn.ID); n != 0 {
				t.Errorf("%d items left", n)
			}
		})
	}
}
