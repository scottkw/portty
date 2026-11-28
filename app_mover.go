package main

// Mover mode (UPD-08): a Portty opened from a mounted DMG copies itself into the Applications
// folder, or opens the same or newer installed copy, and hands the rest (eject, swap, relaunch,
// DMG to the Trash) to the detached installer. It never starts the daemon, the tray, the pollers,
// the command-line links or the sweep: a daemon run from the volume would pin it.

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/scottkw/portty/internal/updater"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/unix"
)

// moverStdoutRunner runs hdiutil for detection: stdout only, refused in a test binary.
var moverStdoutRunner = updater.SafeRunner(updater.StdoutRunner)

// moverRoots are the system Applications folder and the home folder; a var for tests.
var moverRoots = func() (system, home string) {
	home, _ = os.UserHomeDir()
	return "/Applications", home
}

// openAppPathFunc opens an installed Portty (Cancel on the Replace question); a var for tests.
var openAppPathFunc = func(ctx context.Context, app string) error { return openApp(ctx, app) }

// moverStageTimeout bounds the checks and the copy, as Stage's deadline does for an update.
const moverStageTimeout = 5 * time.Minute

// startMover enters mover mode when this GUI runs from a mounted DMG: it closes startupDone so
// nothing waits on a daemon that never starts, runs the mover in the background and reports true.
func (a *App) startMover() bool {
	detect := a.detectMoverFunc
	if detect == nil {
		detect = a.detectMover
	}
	run, ok := detect()
	if !ok {
		return false
	}
	a.moverMode.Store(true)
	if a.startupDone != nil {
		close(a.startupDone)
	}
	go a.runMover(run)
	return true
}

// detectMover reports whether the running bundle is on a read-only disk-image volume. Any error
// is logged and means a normal start.
func (a *App) detectMover() (updater.DMGRun, bool) {
	bundle, err := runningBundleFunc()
	if err != nil {
		log.Printf("mover: off: %v", err)
		return updater.DMGRun{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	run, ok, err := updater.DetectDMGRun(ctx, updateRunner, moverStdoutRunner, bundle, statfsOrigin)
	if err != nil {
		updateLogf("mover: detection failed, starting normally: %v", err) // DetectDMGRun's errors name no bundle path
		return updater.DMGRun{}, false
	}
	return run, ok
}

// statfsOrigin is the mount-from name of path's file system: for a Gatekeeper-translocated app,
// where it really is.
func statfsOrigin(path string) (string, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", err
	}
	return unix.ByteSliceToString(st.Mntfromname[:]), nil
}

// showEarlierResult takes the result an earlier install left and, for a failed or rolled-back
// one, tells it in an alert, before runMover stages anything or its installer overwrites the
// file (quick 261126-dfn). Mover mode never runs consumeInstallResult, and a result about this
// same version still counts: the user is retrying this DMG. A keepDaemon result is put back, so
// the installed copy's next start still keeps the daemon that holds the sessions (WR-04), and its
// keepDaemon is returned for runMover's job, so the installer's own result keeps it too. The
// result put back is returned as putBack (nil when none), for runMover to take again when the
// copy it installs must not inherit it.
func (a *App) showEarlierResult() (keepDaemon bool, putBack *updater.Result) {
	res, ok, err := updater.TakeResult(installResultPath())
	if err != nil {
		updateLogf("mover: earlier result ignored: %v", err)
		return false, nil
	}
	if !ok {
		return false, nil
	}
	updateLogf("mover: earlier result %s %s to %s %s", res.Outcome, res.OldVersion, res.NewVersion, res.Reason) // never res.DMG, a path
	if res.KeepDaemon {
		if updater.WriteResult(installResultPath(), res) != nil {
			updateLogf("mover: earlier result not put back")
		} else {
			putBack = &res
		}
	}
	body, ok := updater.ResultText(res)
	if _, verr := updater.ParseVersion(res.NewVersion); !ok || verr != nil {
		return res.KeepDaemon, putBack
	}
	a.setDockVisible(true) // Pitfall 10, as in runMover
	a.alert(body, "")
	return res.KeepDaemon, putBack
}

// takeStaleKeep takes back a keepDaemon result showEarlierResult put back, before a move job
// installs version: that result was for the older installed copy's next start, and the copy the
// installer starts would read it first, keep the older daemon, never pass the health check and
// roll back. It is taken only when the kept daemon can be no newer than version: a rollback keeps
// the daemon of its old or new version, never one above its new version. A possibly newer kept
// daemon stays kept, so no restart of it is ever offered (WR-04). It reports whether it took it.
// Both versions are ranked by ComparePre, as the mover ranks an installed copy of the same core.
func takeStaleKeep(putBack *updater.Result, version string) bool {
	if putBack == nil {
		return false
	}
	if c, err := updater.ComparePre(version, putBack.NewVersion); err != nil || c < 0 {
		return false
	}
	if _, ok, err := updater.TakeResult(installResultPath()); err != nil || !ok {
		return false
	}
	updateLogf("mover: earlier keepDaemon result taken back: version %s installs over it", version)
	return true
}

// runMover moves the DMG's Portty into place (P4: a second GUI may be running from an installed
// copy). No copy: stage beside /Applications/Portty.app (or ~/Applications) without asking. An
// older copy: ask first, then stage beside it; Cancel opens it and quits, leaving the DMG alone.
// A same or newer copy: open it (never a downgrade). The staged copy passes the update's checks
// before its quarantine is cleared. Any failure shows why, reveals the app on the volume and quits.
// An earlier result's keepDaemon rides in the job, so the installer's result keeps it (WR-04); its
// put-back file stays for every path that leaves the installed copy in place, and is taken back
// just before a move job starts (takeStaleKeep), put back again if the installer never starts.
func (a *App) runMover(r updater.DMGRun) {
	keep, putBack := a.showEarlierResult()
	version := strings.TrimPrefix(Version, "v")
	system, home := moverRoots()
	ctx, cancel := context.WithTimeout(context.Background(), moverStageTimeout)
	defer cancel()
	staged := ""
	fail := func(err error) {
		if staged != "" {
			_ = os.RemoveAll(filepath.Dir(staged))
		}
		updateLogf("mover: %v", err)
		a.setDockVisible(true) // an agent app's alert is not brought forward otherwise (Pitfall 10)
		a.alert("Portty couldn't move itself to the Applications folder.",
			updater.InstallFailureReason(err)+" Drag Portty to the Applications folder to install it.")
		_ = updater.Reveal(ctx, updateRunner, r.Bundle)
		a.onTerminate()
	}
	start := a.moverStartFunc
	if start == nil {
		start = a.startInstaller
	}
	job := updater.Job{V: updater.JobVersion, Kind: updater.KindMove, OldPID: os.Getpid(), NewVersion: version,
		ImagePath: r.ImagePath, MountPoint: r.MountPoint, KeepDaemon: keep}

	target := updater.ExistingCopy(system, home)
	if target != "" {
		old, err := updater.InstalledVersion(ctx, updateRunner, target)
		if err == nil {
			c, cerr := updater.Compare(updater.Core(version), old)
			if cerr == nil && c == 0 {
				// An rc, its later rcs and its final share one plist version (all release.yml can
				// stamp), so the installed binary's --version ranks them. Unreadable, it stays the
				// same version and is opened: never a downgrade.
				if full, ferr := updater.InstalledBuildVersion(ctx, updateRunner, target); ferr == nil {
					old = full
					c, cerr = updater.ComparePre(version, full)
				} else {
					updateLogf("mover: installed build version: %v", ferr)
				}
			}
			if cerr == nil && c <= 0 {
				job.Kind, job.Target, job.OldVersion = updater.KindOpenInstalled, target, old
				if err := start(job); err != nil {
					fail(err)
				}
				return
			}
		}
		title := "Replace the Portty in Applications?"
		if err == nil {
			title = "Replace Portty " + old + " in Applications?"
		} else {
			// shortcut: an unreadable installed version is recorded as 0.0.0 once the user agreed
			// to replace it, so the job passes the installer's never-downgrade rule.
			old = "0.0.0"
		}
		a.setDockVisible(true) // Pitfall 10, as above
		choice := a.dialog(runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: title,
			Message: "This copy is version " + version + ".", Buttons: []string{"Replace", "Cancel"},
			DefaultButton: "Replace", CancelButton: "Cancel"})
		if choice != "Replace" {
			if err := openAppPathFunc(ctx, target); err != nil {
				log.Printf("mover: installed copy not opened: %v", err)
			}
			a.onTerminate()
			return
		}
		job.OldVersion = old
	} else {
		var err error
		if target, err = updater.MoveTarget(system, home, func(d string) bool { return unix.Access(d, unix.W_OK) == nil }); err != nil {
			fail(fmt.Errorf("%w: target", updater.ErrNoWrite)) // the error names a path; the log must not
			return
		}
	}
	job.Target = target

	if err := updater.Preflight(target); err != nil {
		fail(err)
		return
	}
	var err error
	if staged, err = updater.StageFrom(ctx, updateRunner, r.Bundle, target, version); err != nil {
		fail(err)
		return
	}
	job.Staged = staged
	taken := takeStaleKeep(putBack, version)
	if err := start(job); err != nil {
		if taken && updater.WriteResult(installResultPath(), *putBack) != nil {
			updateLogf("mover: earlier result not put back")
		}
		fail(err)
	}
}
