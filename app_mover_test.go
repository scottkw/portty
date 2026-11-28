package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/updater"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// moverFix is an App in mover mode's reach: temp system and home folders, a fake app on a fake
// volume, fake update tools, and recorders for the dialog, the open, the job and the quit.
type moverFix struct {
	t         *testing.T
	a         *App
	system    string
	home      string
	run       updater.DMGRun
	installed string // the installed copy's full version; its plist holds the core; "unreadable" fails plutil
	fail      string // a tool step that fails: codesign, spctl, installed-version (its --version)
	answer    string // the dialog's answer

	mu      sync.Mutex
	calls   []string
	dialogs []runtime.MessageDialogOptions
	opened  []string
	jobs    []updater.Job
	quit    chan struct{}
}

func moverBundle(t *testing.T, dir string) string {
	t.Helper()
	app := filepath.Join(dir, updater.BundleName)
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", "Portty"), []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	return app
}

func newMoverFix(t *testing.T) *moverFix {
	t.Helper()
	f := &moverFix{t: t, system: t.TempDir(), home: t.TempDir(), quit: make(chan struct{})}
	vol := t.TempDir()
	f.run = updater.DMGRun{Bundle: moverBundle(t, vol), MountPoint: vol, ImagePath: filepath.Join(t.TempDir(), "portty-v9.9.9-darwin-universal.dmg")}
	var once sync.Once
	f.a = &App{
		startupDone: make(chan struct{}),
		messageDialogFunc: func(o runtime.MessageDialogOptions) (string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.dialogs = append(f.dialogs, o)
			if o.Type == runtime.QuestionDialog {
				return f.answer, nil
			}
			return "OK", nil
		},
		ensureDaemonFunc: func(string) error { t.Error("mover mode ensured the daemon"); return nil },
		showWindowFunc:   func() { t.Error("mover mode showed the window") },
		quitFunc:         func() { once.Do(func() { close(f.quit) }) },
		detectMoverFunc:  func() (updater.DMGRun, bool) { return f.run, true },
	}
	f.a.moverStartFunc = func(j updater.Job) error {
		f.mu.Lock()
		f.jobs = append(f.jobs, j)
		f.mu.Unlock()
		f.a.onTerminate() // startInstaller quits the GUI once the installer runs
		return nil
	}
	oldRoots, oldOpen, oldRunner, oldVersion := moverRoots, openAppPathFunc, updateRunner, Version
	moverRoots = func() (string, string) { return f.system, f.home }
	openAppPathFunc = func(_ context.Context, app string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.opened = append(f.opened, app)
		return nil
	}
	updateRunner = f.tools
	Version = "v9.9.9"
	t.Setenv("HOME", t.TempDir()) // update.log goes to a temp config folder
	t.Cleanup(func() { moverRoots, openAppPathFunc, updateRunner, Version = oldRoots, oldOpen, oldRunner, oldVersion })
	return f
}

// install puts a copy of version in the system Applications folder.
func (f *moverFix) install(version string) string {
	f.installed = version
	return moverBundle(f.t, f.system)
}

func (f *moverFix) tools(_ context.Context, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	f.mu.Unlock()
	last := ""
	if len(args) > 0 {
		last = args[len(args)-1]
	}
	installed := filepath.Join(f.system, updater.BundleName) + "/"
	switch base := filepath.Base(name); {
	case base == "codesign" && slices.Contains(args, "-dvv"):
		return []byte("Identifier=" + updater.AppIdentifier + "\nTeamIdentifier=" + updater.TeamID + "\n"), nil
	case base == "codesign":
		if f.fail == "codesign" {
			return nil, errors.New("exit status 1")
		}
		return nil, nil
	case base == "spctl":
		if f.fail == "spctl" {
			return nil, errors.New("exit status 1")
		}
		return []byte(last + ": accepted\nsource=Notarized Developer ID\n"), nil
	case base == "xattr":
		return nil, nil
	case base == "ditto":
		return nil, os.CopyFS(last, os.DirFS(args[len(args)-2]))
	case base == "plutil" && slices.Contains(args, "CFBundleShortVersionString"):
		if strings.HasPrefix(last, installed) {
			if f.installed == "unreadable" {
				return nil, errors.New("exit status 1")
			}
			return []byte(updater.Core(f.installed) + "\n"), nil
		}
		return []byte("9.9.9\n"), nil
	case base == "plutil":
		return []byte("14.0\n"), nil
	case base == "sw_vers":
		return []byte("27.2\n"), nil
	case name == installed+updater.BundleExecutable && slices.Contains(args, "--version"):
		if f.fail == "installed-version" {
			return nil, errors.New("exit status 1")
		}
		return []byte("v" + f.installed + "\n"), nil
	case strings.HasSuffix(name, "/"+updater.BundleExecutable) && slices.Contains(args, "--version"):
		return []byte(Version + "\n"), nil // the staged copy is this build
	case base == "open" && slices.Contains(args, "-R"):
		return nil, nil
	}
	return nil, errors.New("unexpected tool " + name)
}

func (f *moverFix) waitQuit() {
	f.t.Helper()
	select {
	case <-f.quit:
	case <-time.After(10 * time.Second):
		f.t.Fatal("mover mode did not quit")
	}
}

func (f *moverFix) runMover() {
	f.t.Helper()
	f.a.runMover(f.run)
	f.waitQuit()
}

func (f *moverFix) questions() []runtime.MessageDialogOptions {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(f.dialogs), func(o runtime.MessageDialogOptions) bool { return o.Type != runtime.QuestionDialog })
}

func TestMoverStartup_DMGRunSkipsDaemonTrayAndWindow(t *testing.T) {
	f := newMoverFix(t)
	f.a.startup(context.Background())
	if !f.a.moverMode.Load() {
		t.Fatal("moverMode not set")
	}
	select {
	case <-f.a.startupDone:
	default:
		t.Error("startupDone not closed in mover mode")
	}
	if f.a.trayInit {
		t.Error("the tray was started in mover mode")
	}
	f.waitQuit()
	f.a.domReady(context.Background()) // must return without showing the window
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.jobs) != 1 || f.jobs[0].Kind != updater.KindMove {
		t.Errorf("jobs = %+v, want one move job from runMover", f.jobs)
	}
}

// A Finder-launched GUI has no visible stderr: a failed detection must reach update.log.
func TestDetectMover_FailureLogsToUpdateLog(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	old := runningBundleFunc
	t.Cleanup(func() { runningBundleFunc = old })
	runningBundleFunc = func() (string, error) { return "/Volumes/Portty/Portty.app", nil }
	// hdiutil is refused in a test binary (SafeRunner), so detection fails.
	if _, ok := (&App{}).detectMover(); ok {
		t.Fatal("detectMover reported a DMG run")
	}
	b, err := os.ReadFile(filepath.Join(configDir(), "update.log"))
	if err != nil || !strings.Contains(string(b), "mover: detection failed, starting normally: hdiutil info:") {
		t.Fatalf("update.log = %q, %v", b, err)
	}
}

func TestMoverStartup_NoRunKeepsNormalPath(t *testing.T) {
	f := newMoverFix(t)
	f.a.detectMoverFunc = func() (updater.DMGRun, bool) { return updater.DMGRun{}, false }
	if f.a.startMover() {
		t.Fatal("startMover took a normal launch")
	}
	if f.a.moverMode.Load() {
		t.Error("moverMode set on a normal launch")
	}
	select {
	case <-f.a.startupDone:
		t.Fatal("startupDone closed before the daemon was ensured")
	default:
	}
	ensured := 0
	f.a.ensureDaemonFunc = func(string) error { ensured++; return nil }
	f.a.startDaemon("/tmp/portty-mover-test.sock") // the rest of startup reaches the ensure seam (Pitfall 8)
	if ensured != 1 {
		t.Errorf("ensure seam called %d times, want 1", ensured)
	}
}

func TestRunMover_NoCopyMovesWithoutAsking(t *testing.T) {
	f := newMoverFix(t)
	f.runMover()
	if q := f.questions(); len(q) != 0 {
		t.Errorf("asked %+v with no installed copy", q)
	}
	if len(f.jobs) != 1 {
		t.Fatalf("jobs = %+v", f.jobs)
	}
	j := f.jobs[0]
	want := filepath.Join(f.system, updater.BundleName)
	if j.Kind != updater.KindMove || j.Target != want || j.OldVersion != "" || j.NewVersion != "9.9.9" || j.OldPID != os.Getpid() ||
		j.ImagePath != f.run.ImagePath || j.MountPoint != f.run.MountPoint || j.DMG != "" {
		t.Errorf("job = %+v", j)
	}
	if filepath.Dir(filepath.Dir(j.Staged)) != f.system || !strings.HasPrefix(filepath.Base(filepath.Dir(j.Staged)), updater.StagingPrefix) || !updater.IsDir(j.Staged) {
		t.Errorf("staged = %q, want a copy in a staging folder beside the target", j.Staged)
	}
}

func TestRunMover_UnwritableSystemUsesHomeApplications(t *testing.T) {
	f := newMoverFix(t)
	if err := os.Chmod(f.system, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.system, 0o755) })
	f.runMover()
	if want := filepath.Join(f.home, "Applications", updater.BundleName); len(f.jobs) != 1 || f.jobs[0].Target != want {
		t.Errorf("jobs = %+v, want target %q", f.jobs, want)
	}
}

func TestRunMover_OlderCopyAsks(t *testing.T) {
	t.Run("replace", func(t *testing.T) {
		f := newMoverFix(t)
		existing := f.install("1.0.0")
		f.answer = "Replace"
		f.runMover()
		q := f.questions()
		if len(q) != 1 || q[0].Title != "Replace Portty 1.0.0 in Applications?" || q[0].Message != "This copy is version 9.9.9." ||
			!slices.Equal(q[0].Buttons, []string{"Replace", "Cancel"}) || q[0].DefaultButton != "Replace" || q[0].CancelButton != "Cancel" {
			t.Fatalf("questions = %+v", q)
		}
		if len(f.jobs) != 1 || f.jobs[0].Kind != updater.KindMove || f.jobs[0].Target != existing || f.jobs[0].OldVersion != "1.0.0" {
			t.Errorf("jobs = %+v", f.jobs)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		f := newMoverFix(t)
		existing := f.install("1.0.0")
		f.answer = "Cancel"
		f.runMover()
		if len(f.jobs) != 0 {
			t.Errorf("jobs = %+v after Cancel", f.jobs)
		}
		if !slices.Equal(f.opened, []string{existing}) {
			t.Errorf("opened = %q, want the installed copy", f.opened)
		}
		staging, _ := filepath.Glob(filepath.Join(f.system, updater.StagingPrefix+"*"))
		if len(staging) != 0 {
			t.Errorf("staging left after Cancel: %v", staging)
		}
	})
}

// A pre-release build (rc.1: Version v2.0.0-rc.1, Info.plist 2.0.0, as release.yml stamps it)
// moves itself like a release: its staged copy passes the checks and the job carries the full
// version for the installer's health check. Ranked by its numeric core, it never replaces the
// final of the same version (debug rc1-mover-not-triggered).
func TestRunMover_PreRelease(t *testing.T) {
	t.Run("replaces an older release", func(t *testing.T) {
		f := newMoverFix(t)
		Version = "v9.9.9-rc.1"
		existing := f.install("1.0.0")
		f.answer = "Replace"
		f.runMover()
		if q := f.questions(); len(q) != 1 || q[0].Message != "This copy is version 9.9.9-rc.1." {
			t.Fatalf("questions = %+v", q)
		}
		if len(f.dialogs) != 1 {
			t.Fatalf("dialogs = %+v, want only the question (no failure alert)", f.dialogs)
		}
		if len(f.jobs) != 1 || f.jobs[0].Kind != updater.KindMove || f.jobs[0].Target != existing ||
			f.jobs[0].NewVersion != "9.9.9-rc.1" || f.jobs[0].OldVersion != "1.0.0" || f.jobs[0].Staged == "" {
			t.Errorf("jobs = %+v", f.jobs)
		}
	})
	for _, v := range []string{"9.9.9", "10.0.0"} {
		t.Run("opens installed "+v, func(t *testing.T) {
			f := newMoverFix(t)
			Version = "v9.9.9-rc.1"
			existing := f.install(v)
			f.runMover()
			if q := f.questions(); len(q) != 0 {
				t.Errorf("asked %+v", q)
			}
			if len(f.jobs) != 1 || f.jobs[0].Kind != updater.KindOpenInstalled || f.jobs[0].Target != existing || f.jobs[0].OldVersion != v {
				t.Errorf("jobs = %+v", f.jobs)
			}
		})
	}
	// An earlier rc's keepDaemon rollback is ranked by its core too: left on disk, the installed
	// copy would keep the older daemon and roll back again on every retry.
	for _, c := range []struct {
		dmg, earlier string
		taken        bool
	}{
		{"v9.9.9", "9.9.9-rc.1", true},
		{"v9.9.9-rc.2", "9.9.9-rc.1", true},
		{"v9.9.9-rc.2", "1.0.0", true},
		{"v9.9.9-rc.2", "10.0.0-rc.1", false}, // the kept daemon may be newer
	} {
		t.Run("stale keepDaemon "+c.dmg+" after "+c.earlier, func(t *testing.T) {
			f := newMoverFix(t)
			Version = c.dmg
			f.install("1.0.0")
			f.answer = "Replace"
			if err := updater.WriteResult(installResultPath(), updater.Result{V: 1, Outcome: updater.OutcomeRolledBack,
				OldVersion: "1.0.0", NewVersion: c.earlier, Reason: "health", KeepDaemon: true}); err != nil {
				t.Fatal(err)
			}
			f.runMover()
			if len(f.jobs) != 1 || f.jobs[0].Kind != updater.KindMove {
				t.Fatalf("jobs = %+v", f.jobs)
			}
			if _, kept, err := updater.TakeResult(installResultPath()); err != nil || kept == c.taken {
				t.Errorf("result still on disk = %v, %v; want taken back %v", kept, err, c.taken)
			}
		})
	}
}

// An installed copy of the same core (office Mac: rc.4 installed, rc.5 DMG opened) is ranked by its
// own --version, pre-release ordering: rc.4 < rc.5 < final. Unreadable, it is opened, never replaced.
func TestRunMover_SameCoreRanksByBuildVersion(t *testing.T) {
	for _, c := range []struct {
		running, installed, fail string
		replace                  bool
		old                      string
	}{
		{"v9.9.9-rc.5", "9.9.9-rc.4", "", true, "9.9.9-rc.4"},
		{"v9.9.9-rc.10", "9.9.9-rc.9", "", true, "9.9.9-rc.9"},
		{"v9.9.9", "9.9.9-rc.5", "", true, "9.9.9-rc.5"},
		{"v9.9.9-rc.5", "9.9.9", "", false, "9.9.9"},
		{"v9.9.9-rc.5", "9.9.9-rc.5", "", false, "9.9.9-rc.5"},
		{"v9.9.9-rc.5", "9.9.9-rc.4", "installed-version", false, "9.9.9"},
	} {
		t.Run(c.running+" over "+c.installed+" "+c.fail, func(t *testing.T) {
			f := newMoverFix(t)
			Version = c.running
			existing := f.install(c.installed)
			f.fail = c.fail
			f.answer = "Replace"
			f.runMover()
			q := f.questions()
			if len(f.jobs) != 1 || f.jobs[0].Target != existing || f.jobs[0].OldVersion != c.old {
				t.Fatalf("jobs = %+v", f.jobs)
			}
			if c.replace {
				if len(q) != 1 || q[0].Title != "Replace Portty "+c.old+" in Applications?" || f.jobs[0].Kind != updater.KindMove || f.jobs[0].Staged == "" {
					t.Errorf("questions = %+v, job = %+v; want Replace and a move", q, f.jobs[0])
				}
			} else if len(q) != 0 || f.jobs[0].Kind != updater.KindOpenInstalled || f.jobs[0].Staged != "" {
				t.Errorf("questions = %+v, job = %+v; want the installed copy opened", q, f.jobs[0])
			}
		})
	}
}

func TestRunMover_SameOrNewerOpensInstalled(t *testing.T) {
	for _, v := range []string{"9.9.9", "10.0.0"} {
		t.Run(v, func(t *testing.T) {
			f := newMoverFix(t)
			existing := f.install(v)
			f.runMover()
			if q := f.questions(); len(q) != 0 {
				t.Errorf("asked %+v", q)
			}
			if len(f.jobs) != 1 {
				t.Fatalf("jobs = %+v", f.jobs)
			}
			j := f.jobs[0]
			if j.Kind != updater.KindOpenInstalled || j.Target != existing || j.Staged != "" || j.OldVersion != v || j.NewVersion != "9.9.9" || j.ImagePath != f.run.ImagePath {
				t.Errorf("job = %+v", j)
			}
		})
	}
}

func TestRunMover_UnreadableVersionAsks(t *testing.T) {
	f := newMoverFix(t)
	f.install("unreadable")
	f.answer = "Cancel"
	f.runMover()
	if q := f.questions(); len(q) != 1 || q[0].Title != "Replace the Portty in Applications?" {
		t.Errorf("questions = %+v", q)
	}
}

func TestRunMover_StagingFailureAlerts(t *testing.T) {
	f := newMoverFix(t)
	f.fail = "spctl" // after the copy, so the staging folder must be removed
	f.runMover()
	if len(f.jobs) != 0 {
		t.Errorf("jobs = %+v after a failed check", f.jobs)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var alert *runtime.MessageDialogOptions
	for i := range f.dialogs {
		if f.dialogs[i].Type == runtime.InfoDialog {
			alert = &f.dialogs[i]
		}
	}
	if alert == nil || alert.Title != "Portty couldn't move itself to the Applications folder." ||
		alert.Message != "The new version didn't pass the safety check, so it wasn't installed. Drag Portty to the Applications folder to install it." {
		t.Fatalf("dialogs = %+v", f.dialogs)
	}
	if !slices.Contains(f.calls, "/usr/bin/open -R "+f.run.Bundle) {
		t.Errorf("calls = %q, want a Reveal of the volume's app", f.calls)
	}
	staging, _ := filepath.Glob(filepath.Join(f.system, updater.StagingPrefix+"*"))
	if len(staging) != 0 {
		t.Errorf("staging left after a failure: %v", staging)
	}
}

// WR-03: an installer that never started must not write a path into update.log, while the
// alert still finds the cause's sentence through the wrapped error.
func TestRunMover_InstallerStartFailureLogsNoPath(t *testing.T) {
	for _, tc := range []struct {
		name, alert string
		bundle      error
		copyErr     error
	}{
		{name: "bundle", bundle: &os.PathError{Op: "lstat", Path: "/home-fake/Applications/Portty.app", Err: os.ErrNotExist},
			alert: "Portty couldn't install the update."},
		{name: "copy-check", copyErr: fmt.Errorf("%w: app-codesign", updater.ErrSafety),
			alert: "The new version didn't pass the safety check, so it wasn't installed."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMoverFix(t)
			f.a.moverStartFunc = nil // the real startInstaller, with failing seams
			running := bcFakeBundle(t)
			bcSwap(t,
				func() (string, error) { return running, tc.bundle },
				func(context.Context, string, string) (string, error) {
					return "copy-check", tc.copyErr
				},
				func(string, string) (*os.Process, error) {
					t.Error("spawned an installer")
					return nil, errors.New("no")
				})
			f.runMover()
			b, err := os.ReadFile(bcLogPath())
			if err != nil || !strings.Contains(string(b), "mover: installer not started: "+tc.name) || strings.Contains(string(b), "/") {
				t.Errorf("update.log = %q, %v; want the step and no path", b, err)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if n := len(f.dialogs); n == 0 || !strings.HasPrefix(f.dialogs[n-1].Message, tc.alert) {
				t.Errorf("dialogs = %+v, want the alert to start with %q", f.dialogs, tc.alert)
			}
		})
	}
}

// Quick 261126-dfn: a failed or rolled-back install this DMG's app left behind is shown once,
// before anything is copied or a job is written, even about this same version (the user is
// retrying this DMG). The log names no path. A keepDaemon result rides in the job (WR-04); its
// put-back file is taken again once a move job of a version at or above it starts (quick
// 261126-fw6, TestRunMover_StaleKeepDaemon covers the paths that keep it).
func TestRunMover_ShowsEarlierResultOnce(t *testing.T) {
	dmg := filepath.Join(os.TempDir(), "portty-v9.9.9-darwin-universal.dmg")
	for _, c := range []struct {
		name  string
		r     updater.Result
		title string // "" when nothing is shown
		kept  bool   // the result file is put back
	}{
		{"failed first install, same version", updater.Result{Outcome: updater.OutcomeFailed, NewVersion: "9.9.9", Reason: "reverify"},
			"Portty couldn't install version 9.9.9.", false},
		{"rolled back with keepDaemon", updater.Result{Outcome: updater.OutcomeRolledBack, OldVersion: "1.0.0", NewVersion: "9.9.9", Reason: "health", KeepDaemon: true, DMG: dmg},
			"The update to Portty 9.9.9 didn't take. Portty 1.0.0 is still installed.", false},
		{"updated", updater.Result{Outcome: updater.OutcomeUpdated, OldVersion: "1.0.0", NewVersion: "9.9.9"}, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newMoverFix(t)
			c.r.V = 1
			if err := updater.WriteResult(installResultPath(), c.r); err != nil {
				t.Fatal(err)
			}
			show := f.a.messageDialogFunc
			f.a.messageDialogFunc = func(o runtime.MessageDialogOptions) (string, error) {
				f.mu.Lock()
				early := len(f.jobs) == 0 && !slices.ContainsFunc(f.calls, func(s string) bool { return strings.Contains(s, "ditto") })
				f.mu.Unlock()
				if !early {
					t.Errorf("dialog %q came after the copy or the job", o.Title)
				}
				return show(o)
			}
			f.runMover()
			f.mu.Lock()
			dialogs, jobs := slices.Clone(f.dialogs), slices.Clone(f.jobs)
			f.mu.Unlock()
			if c.title == "" && len(dialogs) != 0 {
				t.Errorf("dialogs = %+v, want none", dialogs)
			}
			if c.title != "" && (len(dialogs) != 1 || dialogs[0].Type != runtime.InfoDialog || dialogs[0].Title != c.title) {
				t.Errorf("dialogs = %+v, want one alert %q", dialogs, c.title)
			}
			if len(jobs) != 1 {
				t.Fatalf("jobs = %d, want the move to go on", len(jobs))
			}
			if jobs[0].KeepDaemon != c.r.KeepDaemon {
				t.Errorf("job keepDaemon = %v, want %v: the installer's own result must not drop it", jobs[0].KeepDaemon, c.r.KeepDaemon)
			}
			r, ok, err := updater.TakeResult(installResultPath())
			if err != nil || ok != c.kept || (ok && r != c.r) {
				t.Errorf("result file after = %+v, %v, %v; want kept %v", r, ok, err, c.kept)
			}
			b, _ := os.ReadFile(bcLogPath())
			if !strings.Contains(string(b), "mover: earlier result "+c.r.Outcome) || strings.Contains(string(b), "/") {
				t.Errorf("update.log = %q; want the earlier result and no path", b)
			}
		})
	}
}

// Quick 261126-fw6: a keepDaemon result an earlier rollback left (its relaunch failed, so no GUI
// took it) is for the older installed copy's next start. A move job that installs a version at or
// above the rollback's new version takes it back before the installer starts: the new copy would
// read it first, keep the older daemon, never pass the health check and roll back. The job still
// carries keepDaemon for a relaunch of the older copy. Every path that leaves the installed copy in
// place, a possibly newer kept daemon (WR-04: never offer its restart) and an installer that never
// starts all keep the file.
func TestRunMover_StaleKeepDaemon(t *testing.T) {
	for _, c := range []struct {
		name      string
		installed string // "" for no installed copy
		answer    string
		earlier   string // the rolled-back result's new version
		startErr  error
		wantKind  string // "" when no job runs
		wantFile  bool   // the keepDaemon result is still on disk afterwards
	}{
		{"replace older copy: taken back", "1.0.0", "Replace", "9.9.9", nil, updater.KindMove, false},
		{"replace older copy after an older failed update: taken back", "1.0.0", "Replace", "2.0.0", nil, updater.KindMove, false},
		{"first install: taken back", "", "", "9.9.9", nil, updater.KindMove, false},
		{"kept daemon may be newer than this DMG: kept", "1.0.0", "Replace", "10.0.0", nil, updater.KindMove, true},
		{"Cancel opens the installed copy: kept", "1.0.0", "Cancel", "9.9.9", nil, "", true},
		{"same version installed opens it: kept", "9.9.9", "", "9.9.9", nil, updater.KindOpenInstalled, true},
		{"installer never starts: put back", "1.0.0", "Replace", "9.9.9", errors.New("spawn"), updater.KindMove, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newMoverFix(t)
			if c.installed != "" {
				f.install(c.installed)
			}
			f.answer = c.answer
			earlier := updater.Result{V: 1, Outcome: updater.OutcomeFailed, OldVersion: "1.0.0", NewVersion: c.earlier,
				Reason: "health", KeepDaemon: true}
			if err := updater.WriteResult(installResultPath(), earlier); err != nil {
				t.Fatal(err)
			}
			var onDisk []bool // whether the result file was on disk as each job started
			f.a.moverStartFunc = func(j updater.Job) error {
				_, err := os.Lstat(installResultPath())
				f.mu.Lock()
				f.jobs = append(f.jobs, j)
				onDisk = append(onDisk, err == nil)
				f.mu.Unlock()
				if c.startErr != nil {
					return c.startErr
				}
				f.a.onTerminate()
				return nil
			}
			f.runMover()
			f.mu.Lock()
			jobs, disk := slices.Clone(f.jobs), slices.Clone(onDisk)
			f.mu.Unlock()
			if c.wantKind == "" {
				if len(jobs) != 0 {
					t.Fatalf("jobs = %+v, want none", jobs)
				}
			} else {
				if len(jobs) != 1 || jobs[0].Kind != c.wantKind {
					t.Fatalf("jobs = %+v, want one %s", jobs, c.wantKind)
				}
				if !jobs[0].KeepDaemon {
					t.Error("job keepDaemon = false: a relaunch of the older copy must still keep the daemon")
				}
				if wantDisk := c.wantKind == updater.KindOpenInstalled || c.wantFile && c.startErr == nil; disk[0] != wantDisk {
					t.Errorf("result file on disk at job start = %v, want %v", disk[0], wantDisk)
				}
			}
			r, ok, err := updater.TakeResult(installResultPath())
			if err != nil || ok != c.wantFile || (ok && r != earlier) {
				t.Errorf("result file after = %+v, %v, %v; want kept %v", r, ok, err, c.wantFile)
			}
		})
	}
}
