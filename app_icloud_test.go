package main

// Phase 32 (SYNC-01, SYNC-02): iCloud sync through the app's own bindings. iCloud is
// testutil.Cloud, in memory; the other Mac is an engine with a folder of its own. The bridge to the
// real iCloud refuses in a test binary.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
	app.cloud.store = mac
	app.cloud.firstWait = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := app.startICloud(ctx)
	t.Cleanup(func() { cancel(); <-done })
	return app, told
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
	id, err := theirs.Save(want)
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
	if _, err := theirs.Save(sshconn.Connection{Host: "theirs.example", Auth: sshconn.AuthAuto}); err != nil {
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
	app.SaveConnection(sshconn.Connection{ID: id, Host: "later.example", Auth: sshconn.AuthAuto})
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
