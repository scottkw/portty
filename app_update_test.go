package main

// UPD-01..UPD-04: the update poller cadence, update:status events, the once-per-version
// notification, the DownloadUpdate binding, the Help menu alerts and the tray item.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/testutil"
	"github.com/scottkw/portty/internal/updater"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var updateDMG = []byte(strings.Repeat("portty-dmg!", 4096))

// updateFake is a fake GitHub serving version (404 when ""), or status when non-zero, with an
// ETag (304 on a match), and the DMG at /dl/.
type updateFake struct {
	*httptest.Server
	mu      sync.Mutex
	version string
	status  int
	noAsset bool // the release has no DMG yet
	checks  int
	assets  int
	onAsset func() // runs inside the asset handler before it answers
}

func (f *updateFake) set(version string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.version, f.status = version, status
}

func (f *updateFake) counts() (checks, assets int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checks, f.assets
}

func (f *updateFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	version, status, onAsset, noAsset := f.version, f.status, f.onAsset, f.noAsset
	if strings.HasPrefix(r.URL.Path, "/dl/") {
		f.assets++
	} else {
		f.checks++
	}
	f.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/dl/") {
		if onAsset != nil {
			onAsset()
		}
		_, _ = w.Write(updateDMG)
		return
	}
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	if version == "" {
		http.NotFound(w, r)
		return
	}
	etag := fmt.Sprintf(`"%s-%v"`, version, noAsset)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	sum := sha256.Sum256(updateDMG)
	name := updater.DMGAssetName(version)
	assets := []map[string]any{{
		"name": name, "size": len(updateDMG), "state": "uploaded", "digest": "sha256:" + hex.EncodeToString(sum[:]),
		"browser_download_url": f.URL + "/dl/" + name,
	}}
	if noAsset {
		assets = nil
	}
	w.Header().Set("ETag", etag)
	_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v" + version, "assets": assets})
}

// updateHarness is an App on release version 1.0.0 whose update service talks to an updateFake,
// with every update seam recorded. Answer is what the dialog seam returns.
type updateHarness struct {
	app *App
	gh  *updateFake

	mu      sync.Mutex
	events  []updater.Status
	names   []string // every emitted event name, update:status or not
	notes   []string
	tray    []string
	dialogs []string // "Title|Message|Buttons|Default|Cancel"
	shows   int
	answer  string
	now     time.Time

	waiting chan time.Duration
	ticks   chan time.Time
	waits   []time.Duration
}

func setVersion(t *testing.T, v string) {
	t.Helper()
	old := Version
	Version = v
	t.Cleanup(func() { Version = old })
}

func newUpdateHarness(t *testing.T) *updateHarness {
	t.Helper()
	setVersion(t, "v1.0.0")
	// os.UserConfigDir and os.UserCacheDir read $HOME on darwin: update_notified and the updates
	// folder land in a temp dir, never in the developer's real Portty files.
	t.Setenv("HOME", t.TempDir())
	gh := &updateFake{}
	gh.Server = httptest.NewServer(http.HandlerFunc(gh.serve))
	t.Cleanup(gh.Close)
	oldAPI, oldAllow := updateAPI, updateAllow
	host := strings.TrimPrefix(gh.URL, "http://")
	updateAPI, updateAllow = gh.URL, func(u *url.URL) bool { return u.Scheme == "http" && u.Host == host }
	t.Cleanup(func() { updateAPI, updateAllow = oldAPI, oldAllow })

	h := &updateHarness{gh: gh, now: time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC),
		waiting: make(chan time.Duration, 1), ticks: make(chan time.Time)}
	h.app = &App{
		emitEventFunc: func(name string, data any) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.names = append(h.names, name)
			if name != "update:status" {
				return
			}
			h.events = append(h.events, data.(updater.Status))
		},
		sendNotificationFunc: func(id, title, body string) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.notes = append(h.notes, id+"|"+title+"|"+body)
		},
		updateAfter: func(d time.Duration) <-chan time.Time { h.waiting <- d; return h.ticks },
		updateNow: func() time.Time {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.now
		},
		messageDialogFunc: func(o runtime.MessageDialogOptions) (string, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.dialogs = append(h.dialogs, strings.Join([]string{o.Title, o.Message, strings.Join(o.Buttons, " "), o.DefaultButton, o.CancelButton}, "|"))
			return h.answer, nil
		},
		setTrayUpdateFunc: func(title string) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.tray = append(h.tray, title)
		},
		showWindowFunc: func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.shows++
		},
	}
	h.app.updates = h.app.newUpdateService()
	h.app.updates.Run = fakeUpdateRun
	return h
}

// fakeUpdateRun answers codesign, spctl, xattr and open like a good notarized DMG.
func fakeUpdateRun(_ context.Context, name string, args ...string) ([]byte, error) {
	switch {
	case strings.HasSuffix(name, "codesign") && len(args) > 0 && args[0] == "-dvv":
		return []byte("Identifier=portty-v9.9.9-darwin-universal\nTeamIdentifier=" + updater.TeamID + "\n"), nil
	case strings.HasSuffix(name, "spctl"):
		return []byte("x.dmg: accepted\nsource=Notarized Developer ID\n"), nil
	}
	return nil, nil
}

func (h *updateHarness) setNow(t time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = t
}

func (h *updateHarness) states(state string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, e := range h.events {
		if e.State == state {
			n++
		}
	}
	return n
}

func (h *updateHarness) notifications() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.notes...)
}

// start runs the update loop with the fake timer and waits until it asks for its first wait.
// It returns a channel closed when the loop returns.
func (h *updateHarness) start(t *testing.T, ctx context.Context) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		h.app.runUpdateLoop(ctx)
		close(done)
	}()
	h.next(t)
	return done
}

func (h *updateHarness) next(t *testing.T) {
	t.Helper()
	select {
	case d := <-h.waiting:
		h.waits = append(h.waits, d)
	case <-time.After(10 * time.Second):
		t.Fatal("the update loop is not waiting")
	}
}

// tick fires the pending wait and returns once the loop waits again, so that iteration's check
// has finished.
func (h *updateHarness) tick(t *testing.T) {
	t.Helper()
	h.ticks <- time.Time{}
	h.next(t)
}

func notifiedFile(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(notifiedVersionPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func TestUpdatePoller_FirstCheckAfterDelay(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("9.9.9", 0)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h.app.startUpdatePoller(ctx)
	h.next(t)
	if h.waits[0] != 10*time.Second {
		t.Errorf("first wait %v, want 10s", h.waits[0])
	}
	time.Sleep(50 * time.Millisecond)
	if c, _ := h.gh.counts(); c != 0 {
		t.Fatalf("%d requests before the first delay fired", c)
	}
	h.tick(t)
	if c, _ := h.gh.counts(); c != 1 {
		t.Errorf("%d requests after the first delay, want 1", c)
	}
	if n := h.states("available"); n != 1 {
		t.Errorf("%d update:status available events, want 1", n)
	}
	if got, want := strings.Join(h.notifications(), ";"), "portty.update-available|Portty|Version 9.9.9 is available."; got != want {
		t.Errorf("notifications %q, want %q", got, want)
	}
	if got := notifiedFile(t); got != "9.9.9" {
		t.Errorf("update_notified = %q, want 9.9.9", got)
	}
	if fi, err := os.Stat(notifiedVersionPath()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("update_notified mode: %v %v", fi, err)
	}
	if st := h.app.GetUpdateStatus(); st.State != "available" || st.Latest != "9.9.9" || st.Current != "1.0.0" {
		t.Errorf("GetUpdateStatus = %+v", st)
	}
}

func TestUpdatePoller_DailyCadenceAndNoRepeat(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("9.9.9", 0)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h.start(t, ctx)
	t0 := h.now
	h.tick(t) // the launch check
	for _, d := range []time.Duration{time.Hour, 12 * time.Hour, 23*time.Hour + 59*time.Minute} {
		h.setNow(t0.Add(d))
		h.tick(t)
		if c, _ := h.gh.counts(); c != 1 {
			t.Fatalf("%d requests %v after the last check, want 1", c, d)
		}
	}
	h.setNow(t0.Add(24 * time.Hour))
	h.tick(t)
	if c, _ := h.gh.counts(); c != 2 {
		t.Fatalf("%d requests 24h after the last check, want 2", c)
	}
	if n := len(h.notifications()); n != 1 {
		t.Errorf("%d notifications after the 304 check, want 1", n)
	}
	h.gh.set("9.9.10", 0)
	h.setNow(t0.Add(47 * time.Hour))
	h.tick(t)
	if c, _ := h.gh.counts(); c != 2 {
		t.Fatalf("a check ran 23h after the last one")
	}
	h.setNow(t0.Add(48 * time.Hour))
	h.tick(t)
	got := h.notifications()
	if len(got) != 2 || got[1] != "portty.update-available|Portty|Version 9.9.10 is available." {
		t.Errorf("notifications %q", got)
	}
	if notifiedFile(t) != "9.9.10" {
		t.Errorf("update_notified = %q", notifiedFile(t))
	}
	for i, d := range h.waits[1:] {
		if d != time.Hour {
			t.Errorf("wait %d = %v, want the hourly tick", i+1, d)
		}
	}
}

func TestUpdatePoller_FailureRetriedHourlyAndQuiet(t *testing.T) {
	for _, status := range []int{500, 403} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			h := newUpdateHarness(t)
			h.gh.set("", status)
			ctx, cancel := context.WithCancel(context.Background())
			done := h.start(t, ctx)
			h.tick(t)
			h.tick(t) // the very next hourly tick retries
			if c, _ := h.gh.counts(); c != 2 {
				t.Errorf("%d requests, want 2 (failure retried on the next tick)", c)
			}
			if h.states("available") != 0 || len(h.notifications()) != 0 {
				t.Errorf("a failed check produced available or a notification")
			}
			h.gh.set("9.9.9", 0)
			h.tick(t)
			if h.states("available") != 1 {
				t.Errorf("the loop stopped after failures")
			}
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the loop did not stop when ctx ended")
			}
		})
	}
}

func TestUpdatePoller_DevBuildNeverChecks(t *testing.T) {
	for _, v := range []string{"dev", "v1.2.3-beta.1", ""} {
		h := newUpdateHarness(t)
		setVersion(t, v)
		fired := make(chan time.Time)
		close(fired)
		called := make(chan struct{}, 10)
		h.app.updateAfter = func(time.Duration) <-chan time.Time { called <- struct{}{}; return fired }
		ctx, cancel := context.WithCancel(context.Background())
		h.app.startUpdatePoller(ctx)
		time.Sleep(100 * time.Millisecond)
		cancel()
		if c, _ := h.gh.counts(); c != 0 || len(called) != 0 {
			t.Errorf("Version %q: %d requests, %d timers", v, c, len(called))
		}
	}
}

func TestDownloadUpdate_BindingRunsDownload(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := h.app.DownloadUpdate()
	if st.State != "revealed" || st.Latest != "9.9.9" || st.Error != "" {
		t.Errorf("DownloadUpdate = %+v", st)
	}
	for _, s := range []string{"downloading", "verifying", "revealed"} {
		if h.states(s) == 0 {
			t.Errorf("no update:status %s event", s)
		}
	}
	if _, assets := h.gh.counts(); assets != 1 {
		t.Errorf("%d asset requests, want 1", assets)
	}

	if st := (&App{}).DownloadUpdate(); st.State != "idle" {
		t.Errorf("nil updates: DownloadUpdate = %+v", st)
	}
}

func (h *updateHarness) dialogList() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.dialogs...)
}

func (h *updateHarness) showCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.shows
}

func (h *updateHarness) trayList() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.tray...)
}

// oneDialog checks that exactly one alert was shown and returns it.
func (h *updateHarness) oneDialog(t *testing.T) string {
	t.Helper()
	d := h.dialogList()
	if len(d) != 1 {
		t.Fatalf("dialogs %q, want one", d)
	}
	return d[0]
}

const availableAlert = "Version 9.9.9 is available.|You have version 1.0.0.|Update Later|Update|Later"

func TestManualUpdateCheck_UpToDate(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("1.0.0", 0)
	h.app.checkForUpdatesManually()
	if got, want := h.oneDialog(t), "Portty is up to date.|Version 1.0.0 is the newest version.|OK|OK|"; got != want {
		t.Errorf("alert %q, want %q", got, want)
	}
}

func TestManualUpdateCheck_AvailableLater(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("9.9.9", 0)
	h.answer = "Later"
	h.app.checkForUpdatesManually()
	if got := h.oneDialog(t); got != availableAlert {
		t.Errorf("alert %q, want %q", got, availableAlert)
	}
	if _, assets := h.gh.counts(); assets != 0 || h.showCount() != 0 {
		t.Errorf("Later: %d asset requests, %d window shows", assets, h.showCount())
	}
	if n := len(h.notifications()); n != 0 {
		t.Errorf("a manual check sent %d notifications", n)
	}
	if notifiedFile(t) != "9.9.9" {
		t.Errorf("update_notified = %q, want 9.9.9", notifiedFile(t))
	}
}

func TestManualUpdateCheck_AvailableUpdate(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("9.9.9", 0)
	h.answer = "Update"
	h.app.checkForUpdatesManually()
	if got := h.oneDialog(t); got != availableAlert {
		t.Errorf("alert %q", got)
	}
	if h.showCount() != 1 {
		t.Errorf("%d window shows, want 1", h.showCount())
	}
	if st := h.app.GetUpdateStatus(); st.State != "revealed" {
		t.Errorf("after Update: %+v", st)
	}
}

func TestManualUpdateCheck_Error(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int // 0: the server is closed
		text   string
	}{
		{"closed", 0, "Portty couldn't reach GitHub. Check your internet connection and try again."},
		{"403", 403, "GitHub is limiting update checks from this network. Try again in an hour."},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newUpdateHarness(t)
			if c.status == 0 {
				h.gh.Close()
			} else {
				h.gh.set("", c.status)
			}
			h.app.checkForUpdatesManually()
			if got, want := h.oneDialog(t), "Couldn't check for updates.|"+c.text+"|OK|OK|"; got != want {
				t.Errorf("alert %q, want %q", got, want)
			}
			if st := h.app.GetUpdateStatus(); st.State == "available" {
				t.Errorf("state %+v", st)
			}
		})
	}
}

func TestManualUpdateCheck_DevBuild(t *testing.T) {
	h := newUpdateHarness(t)
	setVersion(t, "dev")
	h.gh.set("9.9.9", 0)
	h.app.checkForUpdatesManually()
	want := "This build doesn't check for updates.|Only release builds of Portty check GitHub for new versions.|OK|OK|"
	if got := h.oneDialog(t); got != want {
		t.Errorf("alert %q, want %q", got, want)
	}
	if c, _ := h.gh.counts(); c != 0 {
		t.Errorf("%d requests from a dev build", c)
	}
}

// blockDownload makes h available and starts a download that waits in the asset handler until
// the returned func is called; that func waits for the download to finish.
func (h *updateHarness) blockDownload(t *testing.T) func() {
	t.Helper()
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	entered, release, done := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	h.gh.mu.Lock()
	h.gh.onAsset = func() { entered <- struct{}{}; <-release }
	h.gh.mu.Unlock()
	go func() { h.app.DownloadUpdate(); close(done) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the download never reached the asset")
	}
	var once sync.Once
	finish := func() { once.Do(func() { close(release); <-done }) }
	t.Cleanup(finish)
	return finish
}

// holdAt makes h available and runs a Download whose install is held at state: "downloading" in
// the asset handler, "installing" in the first hdiutil attach, "relaunching" in StartInstaller.
// The returned func releases the hold and waits for the Download to finish; a held installer then
// fails, which falls back to the reveal flow.
func (h *updateHarness) holdAt(t *testing.T, state string) func() {
	t.Helper()
	if state == "downloading" {
		return h.blockDownload(t)
	}
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	entered, release, done := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	hold := func() { entered <- struct{}{}; <-release }
	h.app.updates.Bundle = filepath.Join(t.TempDir(), "Portty.app")
	h.app.updates.StartInstaller = func(updater.Job) error {
		if state == "relaunching" {
			hold()
		}
		return errors.New("installer held")
	}
	h.app.updates.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch {
		case strings.HasSuffix(name, "hdiutil") && args[0] == "attach":
			if err := os.Mkdir(filepath.Join(args[len(args)-2], updater.BundleName), 0o700); err != nil {
				return nil, err
			}
			if state == "installing" {
				hold()
			}
		case strings.HasSuffix(name, "hdiutil") && args[0] == "detach":
			return nil, os.RemoveAll(args[len(args)-1])
		case strings.HasSuffix(name, "ditto"):
			return nil, os.MkdirAll(args[len(args)-1], 0o700)
		// The staged app's checks (18-02): its own identifier, version, minimum macOS and smoke run.
		case strings.HasSuffix(name, "codesign") && args[0] == "-dvv" && strings.HasSuffix(args[len(args)-1], ".app"):
			return []byte("Identifier=" + updater.AppIdentifier + "\nTeamIdentifier=" + updater.TeamID + "\n"), nil
		case strings.HasSuffix(name, "plutil") && args[1] == "CFBundleShortVersionString":
			return []byte("9.9.9\n"), nil
		case strings.HasSuffix(name, "plutil") && args[1] == "LSMinimumSystemVersion":
			return []byte("14.0\n"), nil
		case strings.HasSuffix(name, "sw_vers"):
			return []byte("27.2\n"), nil
		case strings.HasSuffix(name, "/"+updater.BundleExecutable):
			return []byte("v9.9.9\n"), nil
		}
		return fakeUpdateRun(ctx, name, args...)
	}
	go func() { h.app.DownloadUpdate(); close(done) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatalf("the install never reached %s", state)
	}
	if got := h.app.GetUpdateStatus().State; got != state {
		t.Fatalf("held status %q, want %q", got, state)
	}
	var once sync.Once
	finish := func() { once.Do(func() { close(release); <-done }) }
	t.Cleanup(finish)
	return finish
}

func TestManualUpdateCheck_WhileUpdating(t *testing.T) {
	for _, state := range []string{"downloading", "installing", "relaunching"} {
		t.Run(state, func(t *testing.T) {
			h := newUpdateHarness(t)
			finish := h.holdAt(t, state)
			h.app.checkForUpdatesManually()
			want := "Portty is updating to version 9.9.9.|It will restart by itself when the update is installed.|OK|OK|"
			if got := h.oneDialog(t); got != want {
				t.Errorf("alert %q, want %q", got, want)
			}
			finish()
		})
	}
}

func TestManualUpdateCheck_WhileVerifying(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	entered, release, done := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	h.app.updates.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if strings.HasSuffix(name, "codesign") {
			entered <- struct{}{}
			<-release
		}
		return fakeUpdateRun(ctx, name, args...)
	}
	go func() { h.app.DownloadUpdate(); close(done) }()
	<-entered
	h.app.checkForUpdatesManually()
	want := "Portty is updating to version 9.9.9.|It will restart by itself when the update is installed.|OK|OK|"
	if got := h.oneDialog(t); got != want {
		t.Errorf("alert %q, want %q", got, want)
	}
	close(release)
	<-done
}

func TestTrayUpdate_FollowsStatus(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := h.trayList(); len(got) != 1 || got[0] != "Update Available…" {
		t.Fatalf("tray after available %q (checking must not touch it)", got)
	}
	h.gh.set("1.0.0", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := h.trayList(); len(got) != 2 || got[1] != "" {
		t.Errorf("tray after current %q", got)
	}
}

// A failed or rolled-back install ends revealed with an Error: the tray stops offering that version
// (the banner shows the failure), while the other states keep the item.
func TestTrayUpdate_HiddenAfterFailedInstall(t *testing.T) {
	for _, c := range []struct {
		name string
		st   updater.Status
		want string
	}{
		{"revealed with error", updater.Status{State: "revealed", Latest: "9.9.9", Error: "Portty couldn't install the update, so the download is shown in Finder."}, ""},
		{"revealed", updater.Status{State: "revealed", Latest: "9.9.9"}, "Update Available…"},
		{"available", updater.Status{State: "available", Latest: "9.9.9"}, "Update Available…"},
		{"available with download error", updater.Status{State: "available", Latest: "9.9.9", Error: "Portty couldn't download version 9.9.9. Try again later."}, "Update Available…"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newUpdateHarness(t)
			h.app.onUpdateStatus(c.st)
			if got := h.trayList(); len(got) != 1 || got[0] != c.want {
				t.Errorf("tray %q, want [%q]", got, c.want)
			}
		})
	}
}

func TestTrayUpdate_OfferUpdate(t *testing.T) {
	t.Run("available", func(t *testing.T) {
		h := newUpdateHarness(t)
		h.gh.set("9.9.9", 0)
		if _, err := h.app.updates.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		h.answer = "Later"
		h.app.offerUpdate()
		if h.showCount() != 1 {
			t.Errorf("%d window shows, want 1", h.showCount())
		}
		if got := h.oneDialog(t); got != availableAlert {
			t.Errorf("alert %q", got)
		}
	})
	t.Run("downloading", func(t *testing.T) {
		h := newUpdateHarness(t)
		finish := h.blockDownload(t)
		h.app.offerUpdate()
		if h.showCount() != 1 || len(h.dialogList()) != 0 {
			t.Errorf("%d shows, dialogs %q; want one show, no alert", h.showCount(), h.dialogList())
		}
		finish()
	})
	for _, state := range []string{"installing", "relaunching"} {
		t.Run(state, func(t *testing.T) {
			h := newUpdateHarness(t)
			finish := h.holdAt(t, state)
			h.app.offerUpdate()
			if h.showCount() != 1 || len(h.dialogList()) != 0 {
				t.Errorf("%d shows, dialogs %q; want one show, no alert", h.showCount(), h.dialogList())
			}
			if _, assets := h.gh.counts(); assets != 1 {
				t.Errorf("%d asset requests, want 1 (no second download)", assets)
			}
			finish()
		})
	}
	t.Run("revealed", func(t *testing.T) { // IN-04: Update shows the kept DMG again
		h := newUpdateHarness(t)
		h.gh.set("9.9.9", 0)
		if _, err := h.app.updates.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		if st := h.app.DownloadUpdate(); st.State != "revealed" {
			t.Fatalf("DownloadUpdate = %+v", st)
		}
		h.answer = "Update"
		h.app.offerUpdate()
		if got := h.oneDialog(t); got != availableAlert {
			t.Errorf("alert %q", got)
		}
		if _, assets := h.gh.counts(); assets != 1 || h.app.GetUpdateStatus().State != "revealed" {
			t.Errorf("%d asset requests (want 1), status %+v", assets, h.app.GetUpdateStatus())
		}
	})
	t.Run("current", func(t *testing.T) {
		h := newUpdateHarness(t)
		h.gh.set("1.0.0", 0)
		if _, err := h.app.updates.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		h.app.offerUpdate()
		if h.showCount() != 0 || len(h.dialogList()) != 0 {
			t.Errorf("current: %d shows, dialogs %q", h.showCount(), h.dialogList())
		}
	})
}

// WR-03: the harness never touches the real user's update_notified or updates folder.
func TestUpdateHarness_IsolatesUserFiles(t *testing.T) {
	realHome := os.Getenv("HOME")
	h := newUpdateHarness(t)
	for _, p := range []string{notifiedVersionPath(), h.app.updates.Dir} {
		if lib := filepath.Join(realHome, "Library") + string(os.PathSeparator); realHome != "" && strings.HasPrefix(p, lib) {
			t.Errorf("%s is in the real %s", p, lib)
		}
	}
}

const notReadyText = "Version 9.9.9 isn't ready to download yet. Try again later."

// WR-04: a newer release without its DMG yet is an incomplete check: the poller retries it on the
// next hourly tick, quietly, and offers the update once the DMG is there.
func TestUpdatePoller_NotReadyRetriedHourly(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.mu.Lock()
	h.gh.version, h.gh.noAsset = "9.9.9", true
	h.gh.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h.start(t, ctx)
	h.tick(t)
	h.tick(t)
	if c, _ := h.gh.counts(); c != 2 {
		t.Errorf("%d requests, want 2 (retried on the next tick)", c)
	}
	if h.states("available") != 0 || len(h.notifications()) != 0 || len(h.dialogList()) != 0 {
		t.Errorf("a not-ready release produced available, a notification or an alert")
	}
	h.gh.mu.Lock()
	h.gh.noAsset = false
	h.gh.mu.Unlock()
	h.tick(t)
	if h.states("available") != 1 || len(h.notifications()) != 1 {
		t.Errorf("the DMG arrived but no update was offered")
	}
}

// WR-04: the manual check says the newer version isn't ready, never "up to date".
func TestManualUpdateCheck_NotReady(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.mu.Lock()
	h.gh.version, h.gh.noAsset = "9.9.9", true
	h.gh.mu.Unlock()
	h.app.checkForUpdatesManually()
	if got, want := h.oneDialog(t), "Couldn't check for updates.|"+notReadyText+"|OK|OK|"; got != want {
		t.Errorf("alert %q, want %q", got, want)
	}
}

// IN-01: a check completed while the clock was ahead; once the clock is set back, the next tick
// checks instead of waiting for the wall clock to pass the old future time.
func TestUpdatePoller_ClockSetBack(t *testing.T) {
	h := newUpdateHarness(t)
	h.gh.set("1.0.0", 0)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h.start(t, ctx)
	t0 := h.now
	h.tick(t) // the launch check, at t0
	h.setNow(t0.Add(-30 * 24 * time.Hour))
	h.tick(t)
	if c, _ := h.gh.counts(); c != 2 {
		t.Fatalf("%d requests after the clock went back, want 2", c)
	}
	h.setNow(t0.Add(-30*24*time.Hour + time.Hour))
	h.tick(t)
	if c, _ := h.gh.counts(); c != 2 {
		t.Errorf("%d requests an hour later, want 2 (the daily cadence resumes)", c)
	}
}

// eventCount is how many times the event name was emitted.
func (h *updateHarness) eventCount(name string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, got := range h.names {
		if got == name {
			n++
		}
	}
	return n
}

// A click on the update notification brings Portty forward and asks for the banner; it must not
// start the update (CONTEXT decision 2026-11-22).
func TestNotificationClick_ShowsWindowAndBanner(t *testing.T) {
	h := newUpdateHarness(t)
	h.app.handleNotificationClick("portty.update-available")
	if n := h.showCount(); n != 1 {
		t.Errorf("shows = %d, want 1", n)
	}
	if n := h.eventCount("update:show"); n != 1 {
		t.Errorf("update:show emitted %d times, want 1", n)
	}
	if _, assets := h.gh.counts(); assets != 0 {
		t.Errorf("%d asset downloads after a click, want 0", assets)
	}
	if n := h.states("downloading"); n != 0 {
		t.Errorf("%d downloading status events after a click, want 0", n)
	}
}

func TestNotificationClick_IgnoresOtherIDs(t *testing.T) {
	h := newUpdateHarness(t)
	h.app.handleNotificationClick("portty.quit-gui-only")
	h.app.handleNotificationClick("")
	h.app.handleNotificationClick("portty.edit")
	if n := h.showCount(); n != 0 {
		t.Errorf("shows = %d, want 0", n)
	}
	if n := h.eventCount("update:show"); n != 0 {
		t.Errorf("update:show emitted %d times, want 0", n)
	}
}

const (
	transfersAlert = "Install Portty 9.9.9 now?|2 SFTP transfers aren't finished. Installing restarts Portty and cancels them. " +
		"Files already copied stay.|Not Now Cancel Transfers and Install|Not Now|Not Now"
	cancelAndInstall = "Cancel Transfers and Install"
)

// SFTP-09: an install that would end a transfer asks first.
func TestUpdate_TransfersAsk(t *testing.T) {
	_, home := sftpApp(t)
	h := newUpdateHarness(t)
	t.Cleanup(h.app.closeSFTP)
	tab, release := downloads(t, h.app, home, 2)
	record := h.app.messageDialogFunc
	h.app.messageDialogFunc = func(o runtime.MessageDialogOptions) (string, error) {
		if h.showCount() == 0 {
			t.Error("asked while the window was hidden")
		}
		answer, err := record(o)
		if answer == cancelAndInstall {
			release() // the server answers again, so the copies can be cleared up
		}
		return answer, err
	}
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.app.updates.Bundle = filepath.Join(t.TempDir(), "Portty.app")
	h.app.updates.StartInstaller = func(updater.Job) error { t.Error("installed after Not Now"); return errors.New("no") }
	for _, answer := range []string{"Not Now", ""} { // "": the alert couldn't be shown
		h.answer = answer
		if st := h.app.DownloadUpdate(); st.State != "available" || st.Error != "" {
			t.Errorf("%q: %+v", answer, st)
		}
		if n := h.app.UnfinishedSFTPTransfers(tab); n != 2 || len(unfinishedCopies(t, home)) != 2 {
			t.Errorf("%q: %d unfinished", answer, n)
		}
	}
	if tray := h.trayList(); tray[len(tray)-1] != "Update Available…" {
		t.Errorf("tray %q", tray)
	}

	h.answer = cancelAndInstall
	finish := h.holdAt(t, "relaunching")
	if s := h.app.SFTPState(tab); s.Transfers.Unfinished != 0 || s.Transfers.Retry != 2 {
		t.Errorf("installs with %+v", s.Transfers)
	}
	if left := unfinishedCopies(t, home); len(left) != 0 {
		t.Errorf("left %q", left)
	}
	finish()
	if got, want := strings.Join(h.dialogList(), "\n"), strings.Repeat(transfersAlert+"\n", 2)+transfersAlert; got != want {
		t.Errorf("alerts\n%s\nwant\n%s", got, want)
	}
}

// SFTP-09: once the install has begun no transfer starts, until it has failed. That a
// start and the count can't cross is TestTransfers_Install.
func TestUpdate_NoNewTransfers(t *testing.T) {
	_, home := sftpApp(t)
	h := newUpdateHarness(t)
	t.Cleanup(h.app.closeSFTP)
	if err := os.WriteFile(filepath.Join(home, "file"), []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	there := t.TempDir()
	testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: testutil.SFTPServer(there)})
	tab := h.app.OpenSFTPTab("", "box").ID
	testutil.WaitFor(t, 20*time.Second, func() bool { return h.app.SFTPState(tab).Link == sftptab.LinkUp }, "never up")
	mac, server := h.app.OpenSFTPFolder(tab, "mac", sftptab.Where{}).Folder, h.app.OpenSFTPFolder(tab, "server", sftptab.Where{}).Folder
	start := func() sftptab.Problem {
		return h.app.StartSFTPTransfers(tab, "mac", mac.ID, []int{mac.Items[0].ID}, sftptab.Target{Folder: server.ID})
	}
	for _, state := range []string{"installing", "relaunching"} {
		finish := h.holdAt(t, state)
		want := sftptab.Problem{Code: "installing", Reason: "Portty is about to restart for an update. Start this again afterwards"}
		if p := start(); p != want {
			t.Errorf("%s: %+v", state, p)
		}
		finish()
		if st := h.app.GetUpdateStatus(); updater.Busy(st.State) {
			t.Fatalf("%+v", st)
		}
		if err := os.RemoveAll(h.app.updates.Dir); err != nil { // else the next one only shows it again
			t.Fatal(err)
		}
	}
	if d := h.dialogList(); len(d) != 0 {
		t.Errorf("asked %q with nothing unfinished", d)
	}
	if p := start(); p.Code != "" {
		t.Errorf("after the failed install: %+v", p)
	}
	testutil.WaitFor(t, 20*time.Second, func() bool { return h.app.SFTPState(tab).Transfers.Done == 1 }, "not copied")
}

// answers lets the page answer edits:keep, after doing what keep does.
func (h *updateHarness) answers(keep func()) {
	emit := h.app.emitEventFunc
	h.app.emitEventFunc = func(name string, data any) {
		emit(name, data)
		if name == "edits:keep" {
			go func() { keep(); h.app.SFTPEditsKept(data.(int)) }()
		}
	}
}

const (
	editAlert = "Install Portty 9.9.9 now?|1 file has an edit that isn't on the server. It's kept on this Mac, and you can upload it after the restart." +
		"|Not Now Install and Restart|Not Now|Not Now"
	installAndRestart = "Install and Restart"
)

func TestUpdate_EditsAsk(t *testing.T) {
	sftpApp(t)
	h := newUpdateHarness(t)
	t.Cleanup(h.app.closeSFTP)
	h.answers(func() {})
	_, dir, ids, deaf := editing(t, h.app, "a.conf", "etc/b.conf")
	installs := 0
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	finish := h.holdAt(t, "installing") // nothing is changed, so nothing is asked
	finish()
	if d := h.dialogList(); len(d) != 0 {
		t.Errorf("asked %q", d)
	}
	h.app.updates.StartInstaller = func(updater.Job) error { installs++; return errors.New("no") }

	try := func(answer string) string {
		t.Helper()
		if err := os.RemoveAll(h.app.updates.Dir); err != nil { // else it only shows the download again
			t.Fatal(err)
		}
		was := len(h.dialogList())
		h.answer = answer
		h.app.DownloadUpdate()
		if d := h.dialogList(); len(d) == was+1 {
			return d[was]
		}
		t.Fatalf("not one alert more: %q", h.dialogList()[was:])
		return ""
	}
	if p := h.app.DraftSFTPEdit(ids["a.conf"], "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	for _, answer := range []string{"Not Now", ""} { // "": the alert couldn't be shown
		if got := try(answer); got != editAlert || installs != 0 {
			t.Errorf("%q: %s, %d installs", answer, got, installs)
		}
	}
	// A refused install refuses nothing else.
	if p := h.app.SaveSFTPEdit(ids["a.conf"], "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	editIs(t, h.app, ids["a.conf"], "not uploaded", inState(sftptab.EditOpen))
	if p := h.app.DraftSFTPEdit(ids["a.conf"], "mine again\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	if got := try(installAndRestart); got != editAlert || installs != 1 {
		t.Errorf("%s, %d installs", got, installs)
	}

	intoItself(t, h.app, dir, "etc/b.conf", ids, deaf)
	const both = "2 files have edits that aren't on the server. They're kept on this Mac, and you can upload them after the restart.\n\n" +
		"Portty is writing into “b.conf” right now. If you go on, that file stays cut short until you upload again."
	if got := try("Not Now"); got != "Install Portty 9.9.9 now?|"+both+"|Not Now Install and Restart|Not Now|Not Now" {
		t.Errorf("%s", got)
	}
	_, release := downloads(t, h.app, func() string { home, _ := sftpHome(); return home }(), 2)
	defer release()
	_, rest, _ := strings.Cut(transfersAlert, "copied stay.")
	if got, want := try("Not Now"), strings.TrimSuffix(transfersAlert, rest)+"\n\n"+both+rest; got != want {
		t.Errorf("%s\nwant\n%s", got, want)
	}
}

func TestEditLines(t *testing.T) {
	for want, c := range map[string]sftptab.EditCounts{
		"": {},
		"1 file has an edit that isn't on the server. It's kept on this Mac, and you can upload it after the restart.":       {Unsent: 1, Cut: []string{"a"}},
		"3 files have edits that aren't on the server. They're kept on this Mac, and you can upload them after the restart.": {Unsent: 3},
		"1 edit can't be kept on this Mac: the disk is full. It is lost if you go on.":                                       {Unsafe: 1, Reason: "the disk is full"},
		"2 edits can't be kept on this Mac: the disk is full. They are lost if you go on.":                                   {Unsafe: 2, Reason: "the disk is full"},
		"Portty is writing into “a” right now. If you go on, that file stays cut short until you upload again.":              {Writing: []string{"a"}},
		"1 file is open in another app. After the restart, later saves there stay on this Mac.":                              {InApps: 1, App: "Nova"},
		"4 files are open in other apps. After the restart, later saves there stay on this Mac.":                             {InApps: 4},
	} {
		if got := strings.Join(editLines(c), "|"); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// A file that is open in a Mac app is a reason to ask, by itself and beside edits and transfers.
func TestUpdate_AppsAsk(t *testing.T) {
	sftpApp(t)
	h := newUpdateHarness(t)
	t.Cleanup(h.app.closeSFTP)
	h.app.appActiveFunc = func() bool { return true }
	h.answers(func() {})
	tab, dir, _, _ := editing(t, h.app, "a.conf")
	macDefault(t, inventedApp(t, t.TempDir(), "Macs", "com.example.macs", kinds("Editor", "public.text")))
	folder := h.app.OpenSFTPFolder(tab, "server", sftptab.Where{Typed: dir}).Folder
	o := h.app.OpenSFTPFile(tab, folder.ID, folder.Items[0].ID, "app")
	if o.Edit == nil {
		t.Fatalf("%+v", o)
	}
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.app.updates.Bundle = filepath.Join(t.TempDir(), "Portty.app")
	installs := 0
	h.app.updates.StartInstaller = func(updater.Job) error { installs++; return errors.New("no") }
	asks := func(when, answer, want string) {
		t.Helper()
		if err := os.RemoveAll(h.app.updates.Dir); err != nil {
			t.Fatal(err)
		}
		was := len(h.dialogList())
		h.answer = answer
		h.app.DownloadUpdate()
		if d := h.dialogList()[was:]; len(d) != 1 || d[0] != "Install Portty 9.9.9 now?|"+want {
			t.Errorf("%s: %q, want %q", when, d, want)
		}
	}
	const (
		open    = "1 file is open in another app. After the restart, later saves there stay on this Mac."
		edit    = "1 file has an edit that isn't on the server. It's kept on this Mac, and you can upload it after the restart."
		buttons = "|Not Now Install and Restart|Not Now|Not Now"
	)
	asks("alone", "Not Now", open+buttons)
	if err := os.Chmod(filepath.Join(dir, "a.conf"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(editsDir(), o.Edit.ID, "copy", "a.conf"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	editIs(t, h.app, o.Edit.ID, "it didn't fail", inState(sftptab.EditFailed))
	asks("with an edit", "Not Now", edit+"\n\n"+open+buttons)
	if installs != 0 {
		t.Errorf("%d installs", installs)
	}
	_, release := downloads(t, h.app, func() string { home, _ := sftpHome(); return home }(), 2)
	defer release()
	text, rest, _ := strings.Cut(strings.TrimPrefix(transfersAlert, "Install Portty 9.9.9 now?|"), "|")
	asks("with transfers too", "Not Now", text+"\n\n"+edit+"\n\n"+open+"|"+rest)
}

// The page has up to a second of typing that nobody else has. It gets the time to put it on the disk, and no more.
func TestUpdate_KeepsTextFirst(t *testing.T) {
	sftpApp(t)
	h := newUpdateHarness(t)
	t.Cleanup(h.app.closeSFTP)
	_, _, ids, _ := editing(t, h.app, "a.conf")
	var id atomic.Value
	id.Store("")
	h.answers(func() {
		if id := id.Load().(string); id != "" {
			h.app.DraftSFTPEdit(id, "typed just now\n")
			return
		}
		h.app.SFTPEditsKept(0) // an answer to another question
		<-t.Context().Done()   // and none to this one
	})
	h.gh.set("9.9.9", 0)
	if _, err := h.app.updates.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.app.updates.Bundle = filepath.Join(t.TempDir(), "Portty.app")
	var asked time.Time
	record := h.app.messageDialogFunc
	h.app.messageDialogFunc = func(o runtime.MessageDialogOptions) (string, error) { asked = time.Now(); return record(o) }
	h.answer = "Not Now"
	id.Store(ids["a.conf"])
	h.app.DownloadUpdate()
	if d := h.dialogList(); len(d) != 1 || d[0] != editAlert {
		t.Errorf("%q", d)
	}
	id.Store("")
	began := time.Now()
	h.app.DownloadUpdate()
	if took := asked.Sub(began); len(h.dialogList()) != 2 || took < 900*time.Millisecond || took > 2*time.Second {
		t.Errorf("asked after %v: %q", took, h.dialogList())
	}

	// Without an editor there is nothing to wait for.
	h.app.CloseSFTPEdit(ids["a.conf"], true)
	n := h.eventCount("edits:keep")
	h.app.DownloadUpdate()
	if len(h.dialogList()) != 3 || h.eventCount("edits:keep") != n || n != 2 {
		t.Errorf("%d and %d, %q", n, h.eventCount("edits:keep"), h.dialogList())
	}
}

func TestUpdate_NoUploadAfterwards(t *testing.T) {
	sftpApp(t)
	h := newUpdateHarness(t)
	t.Cleanup(h.app.closeSFTP)
	h.answers(func() {})
	tab, dir, ids, _ := editing(t, h.app, "a.conf")
	h.holdAt(t, "relaunching")
	if p := h.app.SaveSFTPEdit(ids["a.conf"], "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	e := editIs(t, h.app, ids["a.conf"], "no word of it", inState(sftptab.EditFailed))
	if e.Reason != "Portty is about to restart for an update" || h.app.SFTPEditCounts(tab, "", nil).Unsent != 1 {
		t.Errorf("%+v", e)
	}
	h.app.closeSFTP() // the restart
	next := &App{}
	t.Cleanup(next.closeSFTP)
	if all := next.SFTPEdits(); len(all) != 1 || all[0].State != sftptab.EditKept {
		t.Errorf("%+v", all)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "a.conf")); err != nil || string(got) != "one\n" {
		t.Errorf("%q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(editsDir(), ids["a.conf"], "text")); err != nil || string(got) != "mine\n" {
		t.Errorf("%q, %v", got, err)
	}
}

func TestUpdate_FailedGoesOn(t *testing.T) {
	sftpApp(t)
	h := newUpdateHarness(t)
	t.Cleanup(h.app.closeSFTP)
	h.answers(func() {})
	_, dir, ids, _ := editing(t, h.app, "a.conf")
	finish := h.holdAt(t, "installing")
	if p := h.app.SaveSFTPEdit(ids["a.conf"], "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	editIs(t, h.app, ids["a.conf"], "no word of it", inState(sftptab.EditFailed))
	finish()
	editIs(t, h.app, ids["a.conf"], "it doesn't go on", inState(sftptab.EditOpen))
	if got, err := os.ReadFile(filepath.Join(dir, "a.conf")); err != nil || string(got) != "mine\n" {
		t.Errorf("%q, %v", got, err)
	}
}
