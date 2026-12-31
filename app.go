package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/tailnet"
	"github.com/scottkw/portty/internal/updater"
	"github.com/scottkw/portty/internal/wakewatch"
	"github.com/scottkw/portty/internal/webserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// SessionInfo is the JSON-serialisable representation of a session returned by ListSessions.
type SessionInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	State      string `json:"state"`
	Status     string `json:"status"`
	CreatedAt  string `json:"createdAt"`
	Hostname   string `json:"hostname"`
	WebEnabled bool   `json:"webEnabled"`
	// Phase 131 — Hub card fields (CARD-04, CARD-05, CARD-06, GRID-02).
	// Omitting any of these silently drops them to zero in the Wails RPC
	// response (silent false-drop is a UAT-class bug).
	ViewerCount int    `json:"viewerCount"`
	ExitCode    *int   `json:"exitCode,omitempty"`
	Duration    *int   `json:"duration,omitempty"`
	WorkDir     string `json:"workDir"`
	// SSH is set for an SSH session; nil is a shell session.
	SSH *daemon.SSHInfo `json:"ssh,omitempty"`
}

// RemoteSession is a session on a remote tailnet peer.
type RemoteSession struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	URL    string `json:"url"`
}

// RemotePeerSessions groups sessions by peer hostname.
// Reachable discriminates unreachable peers (Reachable=false) from reachable
// peers with zero shareable sessions (Reachable=true, len(Sessions)==0), enabling
// honest per-peer states in the Remote Sessions panel (RB-04).
type RemotePeerSessions struct {
	Hostname  string          `json:"hostname"`
	DNSName   string          `json:"dnsName"` // what ConnectPeerSession should be given (WR-05)
	Reachable bool            `json:"reachable"`
	Sessions  []RemoteSession `json:"sessions"`
	// Desktop is true when the peer's always-available desktop is on (21-07): the
	// sidebar shows the Desktop header from it without another request.
	Desktop bool `json:"desktop"`
}

// App holds all application state and exposes the Wails-bound methods.
// App is a thin Wails-binding shell — all session state lives in the daemon process.
// All session operations are delegated through DaemonClient over the Unix socket.
type App struct {
	ctx              context.Context
	client           *daemon.DaemonClient  // only daemon communication field; set in NewApp, before Wails starts any goroutine (nil only in tests)
	trayInit         bool                  // true once initTray has been called
	lastTrayQuartile atomic.Int32          // Phase 98 PRG-03 — last applied tray progress quartile [0..4]; -1 = unset. Atomic because written by Wails RPC goroutine (SetTrayProgress) and read by startTrayPoller goroutine via trayIconBytesForState (CR-01).
	lapseTried       atomic.Int64          // highest desktop LapseSeq this GUI tried to claim; refreshTrayState runs on the poller and on RPC goroutines, so atomic
	daemonErr        atomic.Pointer[error] // non-nil when EnsureDaemon failed; atomic: Retry writes it while init reads it (IN-08)
	quitting         atomic.Bool           // set first by QuitAll and shutdown: beforeClose allows exit and the poller never respawns (WR-04)
	cliInstalling    atomic.Bool           // one Install Command-Line Tool… run at a time (11-REVIEW IN-01)
	sftp             sftptab.Tabs          // the open SFTP tabs (app_sftp.go), through sftpTabs(); they live and end with the app
	sftpOnce         sync.Once
	sftpAskMu        sync.Mutex
	sftpAsks         map[string]*sftpAsk // the questions to save, by SFTP tab
	editsKeptMu      sync.Mutex
	editsKeptN       int           // the number of the last edits:keep
	editsKept        chan struct{} // closed by the page's answer to it; nil when nobody waits
	cloud            appSync       // the connections in iCloud (app_icloud.go), through iCloud()
	// setClipboardFunc is the text clipboard seam; nil means runtime.ClipboardSetText.
	setClipboardFunc func(ctx context.Context, text string) error
	// updates is the update state machine (app_update.go); set in NewApp.
	updates *updater.Service
	// updateAfter and updateNow are the update loop's timer and clock seams; nil means time.After and time.Now.
	updateAfter func(time.Duration) <-chan time.Time
	updateNow   func() time.Time
	// messageDialogFunc is the native alert seam; nil means runtime.MessageDialog on a.ctx.
	messageDialogFunc func(runtime.MessageDialogOptions) (string, error)
	// setTrayUpdateFunc is the tray "Update Available…" item seam; nil means the cgo setter once the tray exists.
	setTrayUpdateFunc func(title string)

	// saveFileDialogFunc allows unit tests to mock runtime.SaveFileDialog.
	// Defaults to runtime.SaveFileDialog. Phase 97 SER-01 / PROJECT.md
	// "Function injection" pattern, parallel to serviceControlFunc and
	// statusFunc.
	saveFileDialogFunc func(ctx context.Context, opts runtime.SaveDialogOptions) (string, error)
	// openFileDialogFunc is the same seam for runtime.OpenFileDialog (the key file panel).
	openFileDialogFunc func(ctx context.Context, opts runtime.OpenDialogOptions) (string, error)

	// refreshTrayStateFunc allows unit tests to mock refreshTrayState().
	// Defaults to nil (production path calls a.refreshTrayState() directly).
	// Phase 98 PRG-03 / PROJECT.md "Function injection" pattern.
	refreshTrayStateFunc func()

	// sendNotificationFunc is the one native notification path (the quit-to-tray
	// notice and the update-available notice). Defaults to sendNotification;
	// tests swap it so no real OS notification fires.
	sendNotificationFunc func(identifier, title, body string)

	// emitEventFunc allows unit tests to capture Wails events. nil in
	// production (emitEvent calls runtime.EventsEmit). Mirrors the
	// sendNotificationFunc injection pattern.
	emitEventFunc func(name string, data any)

	// tailscaleCheckFunc is the Tailscale health check seam; nil means
	// webserver.CheckHealth. lastHealth is the last emitted result (nil until
	// the first check); the poller and GetTailscaleStatus share it under healthMu.
	tailscaleCheckFunc func(context.Context) webserver.TailscaleHealth
	healthMu           sync.Mutex
	lastHealth         *webserver.TailscaleHealth

	// wakeWatchFunc is the wake/network detector seam; nil means wakewatch.Watch.
	wakeWatchFunc func(context.Context) <-chan wakewatch.Reason

	// openAppFunc and openURLFunc are the OpenTailscale seams; nil means
	// `/usr/bin/open -a <name>` (openAppCmd) and runtime.BrowserOpenURL.
	openAppFunc func(name string) error
	openURLFunc func(url string)

	// applyAppearanceFunc is the native Appearance seam; nil means
	// setNativeAppearance (NSApp.appearance).
	applyAppearanceFunc func(mode string)
	// appearanceMu makes each persist-and-apply (or read-and-apply) atomic, so
	// concurrent binding calls apply natively in the order they persisted.
	appearanceMu sync.Mutex

	// Click-to-share (Phase 22, app_desktop_share.go): the GUI's liveness stream, the view it feeds
	// and the tray count read by trayIconBytesForState. The *Func fields are test seams; nil means
	// the daemon client and the cgo setter.
	shareLoopOnce    sync.Once
	shareMu          sync.Mutex
	shareView        desktopShareView
	trayViewers      atomic.Int32 // connected viewers, guests and own devices; 0 clears the sharing icon
	streamShareFunc  func(ctx context.Context, fn func(daemon.DesktopShareLine)) error
	stopShareFunc    func() error
	setTrayShareFunc func(active bool, title string)
	shareNotes       notifyCoalescer  // join and leave bursts, one banner per kind
	shareNowFunc     func() time.Time // clock for shareNotes; nil means time.Now
	appActiveFunc    func() bool      // is Portty the active app with a visible window; nil means the cgo probe

	// startupDone is closed once startup has the daemon up (or failed) and has
	// applied the stored Appearance. Wails runs OnStartup on a goroutine that
	// races domReady and the bindings, so they wait on it (WR-07).
	startupDone chan struct{}

	// ensureDaemonFunc and showWindowFunc are startup seams; nil means
	// daemon.EnsureDaemon and runtime.WindowShow plus the Dock icon.
	ensureDaemonFunc func(socketPath string) error
	showWindowFunc   func()

	// daemonMu serializes every EnsureDaemon after startup (RetryDaemon and
	// the poller's respawn) and guards the respawn streak. The poller respawns
	// because a daemon that dies on the viewing Mac otherwise stays dead and
	// its remote tabs retry it forever (R6). a.client is never replaced: the
	// new daemon binds the same socket and the client dials per request (WR-05).
	daemonMu        sync.Mutex
	respawnAttempts int       // attempts in the current streak
	lastRespawn     time.Time // when the last attempt ran

	// HARD-04: the first poller tick after launch saw a healthy daemon as
	// unreachable and spent an attempt from the streak. Until the poller has
	// seen the daemon healthy, a failed check within respawnLaunchGrace of a
	// successful startup is ignored. The grace is bounded so R6 still
	// recovers a daemon that dies early; a failed startup leaves launchedAt
	// zero and gets none. seenHealthy and launchWaitLogged are guarded by
	// daemonMu; launchedAt is written before startupDone closes and read after.
	seenHealthy      bool
	launchWaitLogged bool
	launchedAt       time.Time

	// seenSessions is every id the exit watcher has listed and not yet
	// reported via session:exit. Owned by the exit watcher goroutine.
	seenSessions map[string]bool

	// DEBT-08: a daemon from another build with live sessions is kept until
	// the user agrees to restart it. restartPrompt is the session count the
	// dialog shows (0: no prompt; -1: unknown); restartDeclined ("Not Now")
	// stops further prompts this launch; restartApproved is the count one
	// "Restart Now" EnsureDaemon agreed to end (0: none; WR-01). Guarded by
	// restartMu (taken after daemonMu).
	restartMu       sync.Mutex
	restartPrompt   int
	restartDeclined bool
	restartApproved int
	// restartMoveFailed: the open question follows a failed session handoff,
	// so the dialog says the sessions couldn't be moved (UPGR-03).
	restartMoveFailed bool

	// ensureCancel cancels the running EnsureDaemon's ctx, so Quit All never
	// waits behind it (08-06 IN-07). Guarded by ensureMu.
	ensureMu     sync.Mutex
	ensureCancel context.CancelFunc

	// quitFunc is the Wails quit seam; nil means runtime.Quit(a.ctx).
	quitFunc func()

	// updateNeeded is the version of a daemon below MinDaemonAPI ("" when
	// compatible), for the Update needed banner (UPGR-04). Guarded by restartMu.
	updateNeeded string

	// keepDaemonOnce is set by consumeInstallResult after a rollback: the next ensure keeps the
	// running daemon and asks nothing. That daemon may be the newer release's, which an older
	// release cannot take sessions from (the downgrade-handoff wall, handoff.go), and restarting
	// it would end them (UPD-05, UPD-07).
	keepDaemonOnce atomic.Bool

	// moverMode is set when this GUI runs from a mounted DMG (UPD-08): it only moves itself into
	// place and quits, never starting the daemon, tray, pollers or window (app_mover.go).
	moverMode atomic.Bool
	// detectMoverFunc is the mover detection seam; nil means a.detectMover.
	detectMoverFunc func() (updater.DMGRun, bool)
	// moverStartFunc hands a mover job to the installer and quits the GUI; nil means a.startInstaller.
	moverStartFunc func(updater.Job) error

	// repairKind is the string GetDaemonRepair reports for a daemon that is not
	// under launchd ("" when none): set by the ensure's OnFallback and by an
	// unusable EnsureAgent, cleared once launchd runs the daemon. Always a string.
	repairKind atomic.Value

	// diskImageLaunch is set by startDaemon when the GUI runs from a disk image or an
	// App Translocation path: the repair is then to move it to Applications.
	diskImageLaunch atomic.Bool

	// Re-home retry (see rehomeIfUnmanaged), guarded by rehomeMu.
	rehomeMu       sync.Mutex
	rehomeArmed    bool
	rehomeAttempts int
	rehomeNext     time.Time
}

// defaultTailscaleCheck seeds App.tailscaleCheckFunc; nil means
// webserver.CheckHealth. Only the VM-only vmpreview build sets it.
var defaultTailscaleCheck func(context.Context) webserver.TailscaleHealth

// NewApp creates a new App without starting any subsystems.
func NewApp() *App {
	a := &App{
		tailscaleCheckFunc:   defaultTailscaleCheck,
		saveFileDialogFunc:   runtime.SaveFileDialog,
		openFileDialogFunc:   runtime.OpenFileDialog,
		sendNotificationFunc: sendNotification,
		startupDone:          make(chan struct{}),
		// The client only dials on use. Creating it here, before wails.Run,
		// gives every Wails goroutine a happens-before edge on it.
		client: daemon.NewDaemonClient(daemon.DefaultSocketPath()),
	}
	a.lastTrayQuartile.Store(-1) // Phase 98 PRG-03 — ensure first SetTrayProgress call always updates
	a.updates = a.newUpdateService()
	return a
}

// startupWait bounds domReady's wait for startup. domReady runs on the Wails
// message loop, so a wedged daemon must not block it forever (review WR-05).
var startupWait = 5 * time.Second

// startupBindingWait bounds how long GetDaemonError and RetryDaemon wait for
// startup. It covers the common EnsureDaemon worst case, not every one: a daemon
// that hangs on several 30 s client calls can overrun it, and then Retry
// recovers. Bindings run on their own goroutines, so this wait never stalls
// the message loop (review WR-07, IN-15).
var startupBindingWait = 90 * time.Second

var errStartupTimeout = errors.New("daemon startup timed out")

// awaitStartup blocks until startup closes startupDone, giving the caller a
// happens-before edge on daemonErr. It returns false if startupBindingWait
// passes first. Call it only from binding goroutines, never from domReady.
func (a *App) awaitStartup() bool {
	if a.startupDone == nil {
		return true
	}
	select {
	case <-a.startupDone:
		return true
	case <-time.After(startupBindingWait):
		return false
	}
}

// domReady is called by Wails for each finished load of the page (WebKit's
// didFinishNavigation): at launch, and after a reload.
// Shows the window unless the persisted start-minimized preference is set.
// Falls back to showing the window when the daemon is unreachable (safe default).
func (a *App) domReady(ctx context.Context) {
	if a.moverMode.Load() { // mover mode never shows the window
		return
	}
	// A new page knows none of the old one's SFTP tabs. Not awaited: they can take
	// seconds to end, and this is the message loop.
	go a.closeSFTP()
	startMinimized := false
	ready := true
	if a.startupDone != nil {
		// The stored Appearance should land before the first visible paint.
		select {
		case <-a.startupDone:
		case <-time.After(startupWait):
			ready = false // daemon slow or wedged: show the window without another RPC
		}
	}
	if ready && a.client != nil {
		if val, err := a.client.GetStartMinimized(); err == nil {
			startMinimized = val
		}
	}
	if !startMinimized {
		if a.showWindowFunc != nil {
			a.showWindowFunc()
			return
		}
		runtime.WindowShow(ctx)
		a.setDockVisible(true)
	}
}

// startup is called when Wails initialises the app.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	appCtx = ctx    // expose to menu callbacks (openGitHubCallback)
	appInstance = a // expose to menu callbacks (checkForUpdatesCallback)

	// Frontend.Run creates the window before starting OnStartup, so it exists here.
	// It is still hidden (StartHidden), and the serial main queue runs this before the later WindowShow.
	applySidebarMaterial()
	// A covered window still reads visible to the web view; the Desktop tab needs to know (21-08).
	startWindowOcclusionObserver()

	// UPGR-05: Wails' signal.Start (run before OnStartup) routes SIGTERM to the
	// quit modal, and its one-shot listener swallows every later SIGTERM. Undo
	// it for SIGTERM (SIGINT stays with Wails for dev Ctrl-C): quit the GUI only.
	signal.Reset(syscall.SIGTERM)
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	go func() {
		<-term
		a.onTerminate()
	}()
	// A logout, restart or shutdown must never be cancelled by the quit modal.
	installTerminateHook()

	// A launch from a mounted DMG moves itself into place before anything that would pin the
	// volume (a daemon, the tray, the pollers) starts (UPD-08).
	if a.startMover() {
		return
	}

	// Before the daemon is ensured: a rollback's result decides how the first ensure runs.
	a.consumeInstallResult()

	// Start system tray icon immediately — it must be visible regardless of
	// daemon state. The poller will set the error icon if daemon is unreachable.
	a.initTray()
	a.trayInit = true

	// a.client was set in NewApp and is never reassigned, so the pollers read
	// it lock-free and RetryDaemon only has to bring the daemon up. While it is
	// down, calls fail and pollers retry.
	if vmFaultHook != nil {
		vmFaultHook("before-daemon")
	}
	a.startDaemon(daemon.DefaultSocketPath())
	if vmFaultHook != nil {
		vmFaultHook("after-daemon")
	}

	// Clean what an interrupted install left behind (UPD-06), off the startup path.
	go sweepUpdateLeftovers(ctx, time.Now())

	// One app-wide exit watcher closes tabs for every exited session (TERM-05).
	a.startExitWatcher(ctx)

	// Start tray state poller (updates icon, tooltip, session list every 5s).
	a.startTrayPoller(ctx)

	// Hold the click-to-share events stream: the daemon sees this GUI is alive, and the tray follows the share.
	a.startDesktopShareEvents(ctx)

	// Start Tailscale health check background poller.
	a.startHealthPoller(ctx)

	// Start update checker background poller.
	a.startUpdatePoller(ctx)

	// Tell guest views when this Mac wakes or changes networks.
	a.startWakeWatcher(ctx)

	// Compare the saved connections with iCloud now and whenever something may have changed.
	a.startICloud(ctx)
}

// startDaemon brings the daemon up for startup and closes startupDone on every
// return path, so domReady and the bindings never wait out their bounds.
func (a *App) startDaemon(socketPath string) {
	if a.startupDone != nil {
		defer close(a.startupDone)
	}
	a.prepareAgent()
	if err := a.ensure()(socketPath); err != nil {
		a.daemonErr.Store(&err)
		// Notify frontend — window is already rendered when OnStartup runs (goroutine).
		a.emitEvent("daemon:error", err.Error())
	} else {
		a.launchedAt = time.Now()
		a.afterEnsure(socketPath)
		a.applyStoredAppearance()
	}
}

// afterEnsure reads the daemon's /health once after a successful start. A
// daemon under launchd needs no repair. One that is not (a fallback, or a
// takeover left by an upgrade) gets a re-home kickstart, retried by the tray
// tick. The legacy kardianos agent is cleaned up either way; a false result is
// retried at the next GUI start, and nothing here fails startup.
func (a *App) afterEnsure(socketPath string) {
	h, err := daemonHealthOf(socketPath)
	if err != nil {
		return
	}
	if h.Launchd {
		a.repairKind.Store("")
	} else {
		a.rehomeAttempt(time.Now())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	switch done, err := legacyCleanupFunc(ctx, h.PID); {
	case err != nil:
		log.Printf("daemon: legacy agent cleanup: %v", err)
	case !done:
		log.Printf("daemon: legacy agent cleanup deferred to the next start")
	}
}

// requestRehome kickstarts the agent's job when it is loaded and enabled, so a
// daemon that is not under launchd hands its sessions to the job (19-02). It
// reports whether a later retry can help: not for a disabled or unloaded agent
// (the repair is the user's or the next start's), yes for a launchctl error.
func (a *App) requestRehome() (retry bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	loaded, disabled, _, err := agentLoadedFunc(ctx)
	switch {
	case err != nil:
		log.Printf("daemon: re-home: %v", err)
		return true
	case disabled:
		a.repairKind.Store(repairLoginItems)
		return false
	case !loaded:
		return false
	}
	if err := kickstartFunc(ctx); err != nil {
		log.Printf("daemon: re-home: %v", err)
		return true
	}
	log.Printf("daemon: re-home requested")
	return true
}

// rehomeAttempt makes one re-home attempt and schedules the next, or stops the
// retry for this GUI run.
func (a *App) rehomeAttempt(now time.Time) {
	retry := a.requestRehome()
	a.rehomeMu.Lock()
	defer a.rehomeMu.Unlock()
	a.rehomeAttempts++
	a.rehomeArmed = retry && a.rehomeAttempts < rehomeMaxAttempts
	if !a.rehomeArmed {
		return
	}
	gap := rehomeEvery
	if a.rehomeAttempts <= len(rehomeBackoff) {
		gap = rehomeBackoff[a.rehomeAttempts-1]
	}
	a.rehomeNext = now.Add(gap)
}

// rehomeIfUnmanaged is the tray tick's re-home retry. It reads health only
// when an attempt is due, and stops for this GUI run once the daemon reports
// launchd. A daemon that does not answer is the respawn's to bring back.
func (a *App) rehomeIfUnmanaged(now time.Time) {
	a.rehomeMu.Lock()
	due := a.rehomeArmed && !now.Before(a.rehomeNext)
	a.rehomeMu.Unlock()
	if !due || a.quitting.Load() {
		return
	}
	h, err := daemonHealthOf(daemon.DefaultSocketPath())
	if err != nil {
		return
	}
	if h.Launchd {
		a.rehomeMu.Lock()
		a.rehomeArmed = false
		a.rehomeMu.Unlock()
		a.repairKind.Store("")
		return
	}
	a.rehomeAttempt(now)
}

// Seams for the launchd-first start; tests swap them so no real launchctl runs.
var (
	ensureAgentFunc    = daemon.EnsureAgent
	kickstartFunc      = daemon.Kickstart
	agentLoadedFunc    = daemon.AgentLoaded
	legacyCleanupFunc  = daemon.LegacyCleanup
	executablePathFunc = os.Executable
	// openSystemURL opens one System Settings URL; it refuses under a test binary.
	openSystemURL = func(url string) error {
		if testing.Testing() {
			return errors.New("refusing to open System Settings from a test binary")
		}
		return exec.Command("/usr/bin/open", url).Run()
	}
)

// openURLLoginItems is System Settings > General > Login Items (macOS 13+).
const openURLLoginItems = "x-apple.systempreferences:com.apple.LoginItems-Settings.extension"

// Repair kinds GetDaemonRepair reports; 19-13 shows them in Settings.
const (
	repairLoginItems         = "login_items"
	repairOpenApp            = "open_app"
	repairMoveToApplications = "move_to_applications"

	reasonDiskImage = "running from a disk image"
)

// repairKindFor maps a typed agent error from the ensure to a repair kind.
// Anything unexpected still reads as needing repair, never as silent.
func repairKindFor(err error) string {
	switch {
	case errors.Is(err, daemon.ErrAgentUnsafePath):
		return repairMoveToApplications
	case errors.Is(err, daemon.ErrAgentMissing):
		return repairOpenApp
	default: // disabled, refused, launchctl failures
		return repairLoginItems
	}
}

// installedExecutable resolves the running executable and reports whether it
// is the installed Portty.app (/Applications or ~/Applications), the only
// bundle allowed to write the production LaunchAgent. The reason names the
// failed rule, never a path.
func installedExecutable() (exe string, ok bool, reason string) {
	exe, err := executablePathFunc()
	if err != nil {
		return "", false, "executable path unknown"
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	if strings.HasPrefix(exe, "/Volumes/") || strings.Contains(exe, "/AppTranslocation/") {
		return exe, false, reasonDiskImage
	}
	const rel = "Applications/Portty.app/Contents/MacOS/Portty"
	if exe == "/"+rel {
		return exe, true, ""
	}
	if home, err := os.UserHomeDir(); err == nil {
		if r, err := filepath.EvalSymlinks(home); err == nil {
			home = r
		}
		if exe == filepath.Join(home, rel) {
			return exe, true, ""
		}
	}
	return exe, false, "not the installed Portty.app in Applications"
}

// prepareAgent installs or refreshes the LaunchAgent before the ensure, for an
// installed bundle only. An unusable agent is not fatal: the ensure falls back
// to the detached spawn. It is still recorded as a repair, because a daemon
// that is already running makes the ensure start nothing and fall back to nothing.
func (a *App) prepareAgent() {
	exe, ok, reason := installedExecutable()
	a.diskImageLaunch.Store(reason == reasonDiskImage)
	if !ok {
		log.Printf("daemon: launchd agent not written: %s", reason)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	state, err := ensureAgentFunc(ctx, exe)
	if err != nil {
		log.Printf("daemon: launchd agent: %v", err)
		a.repairKind.Store(repairKindFor(err))
		return
	}
	log.Printf("daemon: launchd agent: ready (state %d)", state)
}

// GetDaemonRepair says what the desktop must do to put the daemon back under
// launchd: "login_items", "move_to_applications", "open_app", or "" for
// nothing. It never blocks terminals; Settings shows it as needs repair.
func (a *App) GetDaemonRepair() string {
	if a.diskImageLaunch.Load() {
		return repairMoveToApplications
	}
	if k, _ := a.repairKind.Load().(string); k != "" {
		return k
	}
	a.rehomeMu.Lock()
	defer a.rehomeMu.Unlock()
	if a.rehomeArmed {
		return "rehome_pending"
	}
	return ""
}

// OpenLoginItems opens System Settings at Login Items. The URL is fixed.
func (a *App) OpenLoginItems() error {
	return openSystemURL(openURLLoginItems)
}

// ensure returns the EnsureDaemon seam, or daemon.EnsureDaemon with the GUI's
// restart consent when unset, under a ctx Quit All cancels (IN-07).
func (a *App) ensure() func(socketPath string) error {
	if a.ensureDaemonFunc != nil {
		return a.ensureDaemonFunc
	}
	return func(socketPath string) error {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		a.ensureMu.Lock()
		a.ensureCancel = cancel
		if a.quitting.Load() { // Quit All already ran: never start a restart
			cancel()
		}
		a.ensureMu.Unlock()
		defer func() {
			a.ensureMu.Lock()
			a.ensureCancel = nil
			a.ensureMu.Unlock()
		}()
		// IN-06: Restart Now answers a question asked after a handoff failed, so
		// it restarts without freezing every session for another attempt.
		a.restartMu.Lock()
		approved := a.restartApproved != 0
		a.restartMu.Unlock()
		opts := daemon.EnsureOptions{Restart: a.restartConsent, NoHandoff: approved}
		if a.keepDaemonOnce.Swap(false) { // just rolled back: keep whichever daemon holds the sessions
			opts = daemon.EnsureOptions{Restart: func(daemon.RestartQuestion) bool { return false }, NoHandoff: true}
		}
		// A start that falls back is surfaced as a repair; a start that goes through
		// launchd clears one. A daemon that was already up started nothing, so it
		// changes no repair state here (startDaemon reads its /health instead).
		_, healthErr := daemonHealthOf(socketPath)
		wasDown := healthErr != nil
		fellBack := false
		opts.OnFallback = func(reason error) {
			fellBack = true
			a.repairKind.Store(repairKindFor(reason))
			log.Printf("daemon: started without launchd: %v", reason)
		}
		if err := ensureDaemon(ctx, socketPath, opts); err != nil {
			return err
		}
		if wasDown && !fellBack {
			a.repairKind.Store("")
		}
		if err := ctx.Err(); err != nil { // Quit All: no more calls to a daemon that may be hung (V-05b)
			return err
		}
		a.checkDaemonAPI(socketPath)
		return nil
	}
}

// checkDaemonAPI raises the Update needed banner when the daemon an ensure
// left running (one kept with Not Now included) is below MinDaemonAPI
// (UPGR-04). An unreadable health changes nothing.
func (a *App) checkDaemonAPI(socketPath string) {
	h, err := daemonHealthOf(socketPath)
	if err != nil {
		return
	}
	ver := ""
	if daemon.DaemonAPI(h) < daemon.MinDaemonAPI {
		ver = cmp.Or(h.Version, "unknown")
	}
	a.restartMu.Lock()
	a.updateNeeded = ver
	a.restartMu.Unlock()
	if ver != "" {
		a.emitEvent("daemon:update-needed", ver)
	}
}

// GetDaemonUpdateNeeded returns the version of a daemon too old for this app,
// or "" (UPGR-04). It waits for startup, like GetDaemonError, because startup's
// daemon:update-needed can fire before React subscribes.
func (a *App) GetDaemonUpdateNeeded() string {
	if !a.awaitStartup() {
		return ""
	}
	a.restartMu.Lock()
	defer a.restartMu.Unlock()
	return a.updateNeeded
}

// cancelEnsure cancels the running EnsureDaemon, if any.
func (a *App) cancelEnsure() {
	a.ensureMu.Lock()
	if a.ensureCancel != nil {
		a.ensureCancel()
	}
	a.ensureMu.Unlock()
}

// ensureDaemon is daemon.EnsureDaemon; tests swap it to see the restart policy
// each production caller passes (08-06-REVIEW IN-08).
var ensureDaemon = daemon.EnsureDaemon

// restartConsent is the GUI's daemon.RestartPolicy (DEBT-08). It never blocks
// startup: unless "Restart Now" approved this count, it keeps the old daemon and
// asks the frontend, once per launch at most once the user said "Not Now".
// WR-01: an approval covers the count shown or fewer; an unknown (-1) one
// covers only a count that is still unknown. Anything else is asked again.
func (a *App) restartConsent(q daemon.RestartQuestion) bool {
	sessions := q.Sessions
	a.restartMu.Lock()
	ok := a.restartApproved
	if ok != 0 && (sessions == ok || (sessions > 0 && sessions < ok)) {
		a.restartMu.Unlock()
		return true
	}
	ask := ok != 0 || !a.restartDeclined
	if ask {
		a.restartPrompt, a.restartMoveFailed = sessions, q.MoveFailed != ""
		a.emitEvent("daemon:restart-needed", sessions)
	}
	a.restartMu.Unlock()
	if ask {
		a.showWindow() // WR-03: never a question in a hidden window (start minimized, Quit GUI Only)
	}
	return false
}

// errRestartCountChanged is "Restart Now" finding a session count the user was
// not asked about (08-06-REVIEW WR-01); the dialog stays open with the new count.
var errRestartCountChanged = errors.New("The number of running sessions changed. Check it and choose again.")

// errNoRestartPending is Restart Now with no open question (08-06-REVIEW IN-01).
var errNoRestartPending = errors.New("no restart is pending")

// GetDaemonRestartPrompt returns the session count to ask about, or 0 when
// there is no question. The frontend calls it after GetDaemonError, because
// startup's daemon:restart-needed can fire before React subscribes.
func (a *App) GetDaemonRestartPrompt() int {
	a.restartMu.Lock()
	defer a.restartMu.Unlock()
	return a.restartPrompt
}

// GetDaemonRestartMoveFailed reports whether the open restart question follows
// a failed session handoff (UPGR-03); the dialog reads it when it opens, and
// the daemon:restart-needed event keeps its count payload.
func (a *App) GetDaemonRestartMoveFailed() bool {
	a.restartMu.Lock()
	defer a.restartMu.Unlock()
	return a.restartPrompt != 0 && a.restartMoveFailed
}

// AnswerDaemonRestart is the dialog's answer. "Not Now" (false) keeps the old
// daemon for the rest of this launch. "Restart Now" (true) restarts it, which
// ends its sessions, and tells the frontend to reload; a failure keeps the
// prompt while the old daemon still answers, and raises daemon:error once it is gone.
func (a *App) AnswerDaemonRestart(restart bool) error {
	if !restart {
		a.restartMu.Lock()
		a.restartPrompt, a.restartDeclined = 0, true
		a.restartMu.Unlock()
		return nil
	}
	if !a.awaitStartup() {
		return errStartupTimeout // never beside startup's EnsureDaemon (WR-02)
	}
	a.daemonMu.Lock()
	defer a.daemonMu.Unlock()
	if a.quitting.Load() { // Quit All may have just stopped the daemon
		return errors.New("quitting")
	}
	a.restartMu.Lock()
	if a.restartPrompt == 0 { // no open question, or Not Now already answered it (IN-01)
		a.restartMu.Unlock()
		return errNoRestartPending
	}
	a.restartApproved = a.restartPrompt
	a.restartMu.Unlock()
	err := a.ensure()(daemon.DefaultSocketPath())
	a.restartMu.Lock()
	reasked := a.restartPrompt != a.restartApproved // the policy found another count
	a.restartApproved = 0
	if err == nil && !reasked {
		a.restartPrompt = 0
	}
	a.restartMu.Unlock()
	if err != nil && a.client != nil && a.client.Health() != nil {
		// IN-02: the old daemon stopped (and its sessions with it) but no new
		// one answers. Close the question and hand over to the banner and Retry.
		err = fmt.Errorf("Restarting Portty's background service failed: %w", err)
		a.restartMu.Lock()
		a.restartPrompt = 0
		a.restartMu.Unlock()
		a.daemonErr.Store(&err)
		a.emitEvent("daemon:restart-needed", 0)
		a.emitEvent("daemon:error", err.Error())
	}
	if err != nil {
		return err
	}
	if reasked {
		return errRestartCountChanged
	}
	a.emitEvent("daemon:recovered", nil) // new relay port; the exit watcher closes the ended tabs
	return nil
}

// Respawn pacing: attempts wait 10 s, 20 s, 40 s and so on up to 2 min after
// the previous one; a minute of healthy daemon ends the streak; the third
// attempt raises daemon:error once.
const (
	respawnBaseDelay    = 10 * time.Second
	respawnMaxDelay     = 2 * time.Minute
	respawnHealthyReset = time.Minute
	respawnErrorAfter   = 3
	respawnLaunchGrace  = 10 * time.Second // the first two 5 s ticks (HARD-04)
)

const respawnKeepsStoppingMsg = "Portty restarted the daemon 3 times and it keeps stopping."

// respawnDaemonIfDown starts the daemon again when the poller finds it
// unreachable after startup (R6), so remote tabs, the sidebar and new sessions
// come back without a click. It skips while another EnsureDaemon runs.
func (a *App) respawnDaemonIfDown(now time.Time) {
	if a.client == nil || a.quitting.Load() {
		return
	}
	if a.startupDone != nil {
		select {
		case <-a.startupDone:
		default:
			return // startup's own EnsureDaemon is still running
		}
	}
	healthErr := a.client.Health()
	if !a.daemonMu.TryLock() {
		return
	}
	defer a.daemonMu.Unlock()
	if a.quitting.Load() { // QuitAll ran while Health was in flight
		return
	}
	if healthErr == nil {
		a.seenHealthy = true
		if a.respawnAttempts > 0 && now.Sub(a.lastRespawn) >= respawnHealthyReset {
			a.respawnAttempts = 0
		}
		// IN-01: the daemon is back (and stayed up through any streak), so drop
		// the error and let the frontend reload as Retry would.
		if a.respawnAttempts == 0 && a.daemonErr.Load() != nil {
			// 08-06-REVIEW IN-05: a daemon from another build is adopted only
			// through startup's version check and restart policy.
			if ver, err := a.client.GetDaemonVersion(); err != nil || daemon.StaleVersion(ver) {
				if err := a.ensure()(daemon.DefaultSocketPath()); err != nil {
					fmt.Fprintf(os.Stderr, "portty: daemon answering again, but not adopted: %v\n", err)
					return
				}
			}
			a.daemonErr.Store(nil)
			a.applyStoredAppearance() // skipped while startup failed
			a.emitEvent("daemon:recovered", nil)
		}
		return
	}
	if !a.seenHealthy && !a.launchedAt.IsZero() && now.Sub(a.launchedAt) < respawnLaunchGrace {
		if !a.launchWaitLogged {
			a.launchWaitLogged = true
			fmt.Fprintf(os.Stderr, "portty: daemon not answering right after launch (%v); waiting up to 10s before any respawn\n", healthErr)
		}
		return
	}
	if a.respawnAttempts > 0 {
		wait := min(respawnBaseDelay<<min(a.respawnAttempts-1, 4), respawnMaxDelay)
		if now.Sub(a.lastRespawn) < wait {
			return
		}
	}
	a.respawnAttempts++
	a.lastRespawn = now
	err := a.ensure()(daemon.DefaultSocketPath())
	result := "ok"
	if err != nil {
		result = err.Error()
	}
	fmt.Fprintf(os.Stderr, "portty: daemon unreachable (%v), respawn attempt %d: %s\n", healthErr, a.respawnAttempts, result)
	if a.respawnAttempts == respawnErrorAfter {
		if err == nil {
			err = errors.New(respawnKeepsStoppingMsg)
		}
		a.daemonErr.Store(&err) // GetDaemonError agrees with the banner (IN-01)
		a.emitEvent("daemon:error", err.Error())
	}
}

// GetDaemonError returns the startup error message, or "" if startup succeeded.
// Called by the frontend on mount to detect a failed startup (the daemon:error
// event may fire before React subscribes, so this is the reliable path). It
// waits for startup, so init never sees a half-started daemon (WR-07).
func (a *App) GetDaemonError() string {
	if !a.awaitStartup() {
		return errStartupTimeout.Error()
	}
	if err := a.daemonErr.Load(); err != nil {
		return (*err).Error()
	}
	return ""
}

// GetVersion returns the application version injected at build time.
// Returns "dev" in local development builds.
func (a *App) GetVersion() string {
	return Version
}

// RetryDaemon re-attempts daemon spawn after a startup failure.
// Called by the frontend "Retry Connection" button. It neither replaces
// a.client nor starts pollers: startup did both once (WR-05).
func (a *App) RetryDaemon() error {
	if !a.awaitStartup() {
		return errStartupTimeout // never run a second EnsureDaemon beside startup's
	}
	a.daemonMu.Lock()
	if a.quitting.Load() { // after the lock: Quit All may have just stopped the daemon (review it3 IN-01)
		a.daemonMu.Unlock()
		return errors.New("quitting")
	}
	err := a.ensure()(daemon.DefaultSocketPath())
	if err == nil {
		a.respawnAttempts = 0
	}
	a.daemonMu.Unlock()
	if err != nil {
		a.daemonErr.Store(&err)
		return err
	}
	a.daemonErr.Store(nil)
	a.applyStoredAppearance() // startup skipped it while the daemon was down
	return nil
}

// shutdown is called when the Wails app is about to exit.
func (a *App) shutdown(_ context.Context) {
	a.quitting.Store(true) // the app is exiting: no respawn from here on (WR-04)
	a.closeSFTP()
	// Remove the system tray icon before cleaning up other resources.
	if a.trayInit {
		a.cleanupTray()
	}
	// Daemon is an independent process — GUI does NOT stop it.
	// Sessions persist after GUI exits (DAEMON-03).
}

// onTerminate is the SIGTERM handler (UPGR-05): it quits the GUI only. The
// daemon and its sessions keep running; shutdown() never stops them.
func (a *App) onTerminate() {
	a.quitting.Store(true) // beforeClose now allows the quit
	a.closeSFTP()
	if a.quitFunc != nil {
		a.quitFunc()
		return
	}
	runtime.Quit(a.ctx)
}

// onSystemPowerOff runs when macOS terminates the app for a logout, restart
// or shutdown (terminate_darwin.m): the quit goes ahead with no dialog. The
// daemon is left alone; the logout ends it anyway. Nothing of the app runs after
// this, not even shutdown.
func (a *App) onSystemPowerOff() {
	a.quitting.Store(true)
	a.closeSFTP()
}

// beforeClose intercepts the window close button and emits a Wails event so
// the frontend can show a quit confirmation modal (D-12). The window is shown
// first if hidden (D-08) so the modal is always visible to the user.
// When called outside a Wails context (e.g., in unit tests), the event emit
// is skipped safely — sessions are unaffected in both cases.
func (a *App) beforeClose(ctx context.Context) bool {
	if a.quitting.Load() {
		return false // QuitAll already set flag — allow quit
	}
	// Wails stores the frontend under the "frontend" key; skip the call when
	// running outside the Wails event loop (tests, CLI helpers).
	if ctx.Value("frontend") != nil {
		runtime.WindowShow(ctx) // D-08: ensure window visible for modal
		a.setDockVisible(true)
		runtime.EventsEmit(ctx, "app:quit-requested", nil)
	}
	return true // always prevent default quit — modal owns the decision
}

// QuitGUIOnly hides the window to the menu bar without stopping the daemon
// or any active sessions, and sends a notification saying Portty is still
// running (D-10, D-11).
func (a *App) QuitGUIOnly() {
	if a.ctx == nil {
		return
	}
	// A hidden window must not leave strangers watching: the quit warning says
	// quitting stops sharing, so end the click-to-share before hiding (22-09).
	a.stopShareForQuit()
	a.setDockVisible(false)
	runtime.WindowHide(a.ctx)
	// Send macOS notification with session count (D-11)
	sessions := a.ListSessions()
	count := 0
	for _, s := range sessions {
		if s.Status != "" && s.Status != "stopped" {
			count++
		}
	}
	a.sendNotificationFunc(quitNotificationID, quitNotificationTitle, quitToMenuBarBody(count))
}

// QuitAll shuts down the daemon (terminating all sessions) and quits the
// application completely (D-09, APP-02).
func (a *App) QuitAll() {
	if a.ctx == nil {
		return
	}
	a.quitting.Store(true) // first: the poller must not respawn the daemon we stop (WR-04)
	a.cancelEnsure()       // IN-07: a running EnsureDaemon gives up daemonMu within a tick
	a.closeSFTP()
	if a.client != nil {
		// V-05b: another call hung on the daemon (CreateSession, a late health
		// read) must not hold Quit All; after quitLockWait it goes ahead unlocked.
		deadline := time.Now().Add(quitLockWait)
		locked := a.daemonMu.TryLock()
		for !locked && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			locked = a.daemonMu.TryLock()
		}
		// Waits out a handoff freeze (503, a live daemon), then stops whichever
		// daemon owns the socket. A daemon that never answers is given up on
		// after the 2 s per-attempt timeout and the GUI quits anyway; nothing is
		// killed (a takeover may own the sessions).
		_ = a.client.ShutdownDaemon()
		if locked {
			a.daemonMu.Unlock()
		}
	}
	if a.quitFunc != nil {
		a.quitFunc()
		return
	}
	runtime.Quit(a.ctx)
}

// quitLockWait bounds how long Quit All waits for daemonMu (V-05b).
const quitLockWait = time.Second

// --- Wails-bound methods ---

// CreateSession spawns a new login-shell session and returns its ID.
// Empty workDir starts in the home directory.
// cols and rows specify the initial PTY dimensions; pass 0 for defaults (80x24).
// Exit detection is the app-wide exit watcher (startExitWatcher), which covers
// every session regardless of how or when it was created.
func (a *App) CreateSession(name, workDir string, cols, rows int) (string, error) {
	if a.client == nil {
		return "", fmt.Errorf("daemon not connected")
	}
	unlock, err := a.lockForCreate()
	if err != nil {
		return "", err
	}
	defer unlock()
	return a.client.CreateSession(name, workDir, cols, rows)
}

// lockForCreate waits until a session may be created and returns the unlock.
func (a *App) lockForCreate() (unlock func(), err error) {
	// 08-06-REVIEW WR-02: a restart counts the daemon's sessions and then stops
	// it, so this never runs beside one: not beside startup's, not while a
	// restart question is open (Restart Now runs under it), and not beside the
	// poller's or Retry's EnsureDaemon (daemonMu).
	if !a.awaitStartup() {
		return nil, errStartupTimeout
	}
	for a.GetDaemonRestartPrompt() != 0 && !a.quitting.Load() {
		time.Sleep(restartPromptPoll)
	}
	a.daemonMu.Lock()
	return a.daemonMu.Unlock, nil
}

// restartPromptPoll is how often a waiting CreateSession checks the restart question.
const restartPromptPoll = 100 * time.Millisecond

// emitEvent sends a Wails event to the frontend. Tests inject emitEventFunc;
// otherwise the emit is skipped when there is no Wails frontend (unit tests,
// CLI helpers) because runtime.EventsEmit needs one.
func (a *App) emitEvent(name string, data any) {
	if a.emitEventFunc != nil {
		a.emitEventFunc(name, data)
		return
	}
	if a.ctx != nil && a.ctx.Value("frontend") != nil {
		runtime.EventsEmit(a.ctx, name, data)
	}
}

// startExitWatcher starts the single app-wide exit watcher: checkExits runs
// immediately and then every 500 ms until ctx is done. There is no deadline,
// so a shell that exits hours after it started is still reported (TERM-05).
// startup is the only caller.
func (a *App) startExitWatcher(ctx context.Context) {
	go func() {
		a.checkExits()
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.checkExits()
			case <-ctx.Done():
				return
			}
		}
	}()
}

// checkExits removes every session the daemon reports as stopped (a failed
// kill leaves it listed and the next tick retries) and emits session:exit once
// for every previously listed session that is now gone: one it just removed,
// or one removed elsewhere (CLI kill, daemon restart). Only the watcher
// goroutine (or a test) calls this, so seenSessions needs no lock.
func (a *App) checkExits() {
	if a.client == nil {
		return
	}
	sessions, err := a.client.ListSessions()
	if err != nil {
		return // daemon unreachable; the next tick retries
	}
	if a.seenSessions == nil {
		a.seenSessions = make(map[string]bool)
	}
	listed := make(map[string]bool, len(sessions))
	for _, s := range sessions {
		a.seenSessions[s.ID] = true
		if s.State == "stopped" && a.client.KillSession(s.ID) == nil {
			continue // removed; reported below
		}
		listed[s.ID] = true
	}
	for id := range a.seenSessions {
		if !listed[id] {
			delete(a.seenSessions, id)
			a.emitEvent("session:exit", map[string]any{"sessionId": id})
		}
	}
}

// ListSessions returns a snapshot of all registered sessions ([] when the
// daemon cannot be read).
func (a *App) ListSessions() []SessionInfo {
	sessions, err := a.ListSessionsChecked()
	if err != nil {
		return []SessionInfo{}
	}
	return sessions
}

// ListSessionsChecked is ListSessions with a failed read as an error, so the
// frontend promise rejects. For the callers where "none" and "unknown" differ
// (WR-04): a host tab's reconnect and the Quit dialog's count.
func (a *App) ListSessionsChecked() ([]SessionInfo, error) {
	if a.client == nil {
		return nil, errors.New("daemon not connected")
	}
	sessions, err := a.client.ListSessions()
	if err != nil {
		return nil, err
	}
	result := make([]SessionInfo, len(sessions))
	for i, s := range sessions {
		result[i] = SessionInfo{
			ID:         s.ID,
			Name:       s.Name,
			State:      s.State,
			Status:     s.Status,
			CreatedAt:  s.CreatedAt,
			Hostname:   s.Hostname,
			WebEnabled: s.WebEnabled,
			// Phase 131 / CARD-04..06, GRID-02: propagate Hub card fields from
			// daemon source of truth. Omitting these silently drops them to zero
			// (silent corruption).
			ViewerCount: s.ViewerCount,
			ExitCode:    s.ExitCode,
			Duration:    s.Duration,
			WorkDir:     s.WorkDir,
			SSH:         s.SSH,
		}
	}
	return result, nil
}

// RenameSession updates the display name of a session.
func (a *App) RenameSession(id, name string) error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	return a.client.RenameSession(id, name)
}

// KillSession terminates the session and removes it from all registries.
func (a *App) KillSession(id string) error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	return a.client.KillSession(id)
}

// GetSessionTailLines returns the last n plain-text lines from the session's
// scrollback buffer, with ANSI escape sequences and relay framing bytes stripped.
// Returns an empty slice if the session has no scrollback (e.g. remote sessions)
// or if the daemon is unreachable. n is clamped to [1..20] to bound response size.
// Used by the Hub mini-preview poller (CARD-07). Phase 132.
func (a *App) GetSessionTailLines(id string, n int) []string {
	if a.client == nil {
		return []string{}
	}
	if n < 1 {
		n = 1
	}
	if n > 20 {
		n = 20
	}
	lines, err := a.client.GetSessionTailLines(id, n)
	if err != nil || lines == nil {
		return []string{}
	}
	return lines
}

// GetRelayPort returns the TCP port the daemon's relay HTTP server is
// listening on (0 when it cannot be read).
func (a *App) GetRelayPort() int {
	port, err := a.GetRelayPortChecked()
	if err != nil {
		return 0
	}
	return port
}

// GetRelayPortChecked is GetRelayPort with a failed read as an error (WR-04).
func (a *App) GetRelayPortChecked() (int, error) {
	if a.client == nil {
		return 0, errors.New("daemon not connected")
	}
	port, err := a.client.GetRelayPort()
	if err == nil && port <= 0 {
		err = errors.New("the daemon's relay is not ready")
	}
	if err != nil {
		return 0, err
	}
	return port, nil
}

// GetStartMinimized returns the persisted start-minimized preference.
// Returns false (show window) when daemon is not connected.
func (a *App) GetStartMinimized() bool {
	if a.client == nil {
		return false
	}
	val, err := a.client.GetStartMinimized()
	if err != nil {
		return false
	}
	return val
}

// SetStartMinimized persists the start-minimized preference.
func (a *App) SetStartMinimized(val bool) error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	return a.client.SetStartMinimized(val)
}

// GetAppearance returns the persisted Appearance override (system|light|dark),
// or "system" when the daemon is not connected or the RPC fails.
func (a *App) GetAppearance() string {
	if a.client == nil {
		return "system"
	}
	val, err := a.client.GetAppearance()
	if err != nil {
		return "system"
	}
	return val
}

// GetTerminalFont returns the persisted Terminal Font, or the default
// (empty family, size 13) when the daemon is not connected or the RPC fails.
func (a *App) GetTerminalFont() daemon.TerminalFont {
	def := daemon.TerminalFont{Size: daemon.DefaultTerminalFontSize}
	if a.client == nil {
		return def
	}
	f, err := a.client.GetTerminalFont()
	if err != nil {
		return def
	}
	return f
}

// SetTerminalFont persists the Terminal Font. The daemon is the single
// validation point (quick 261116-ku9).
func (a *App) SetTerminalFont(family string, size int) error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	return a.client.SetTerminalFont(daemon.TerminalFont{Family: family, Size: size})
}

// SetAppearance validates, persists and applies the Appearance override live.
func (a *App) SetAppearance(mode string) error {
	switch mode {
	case "system", "light", "dark":
	default:
		return fmt.Errorf("invalid appearance %q: want system, light or dark", mode)
	}
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	a.appearanceMu.Lock()
	defer a.appearanceMu.Unlock()
	if err := a.client.SetAppearance(mode); err != nil {
		return err
	}
	a.applyAppearance(mode)
	return nil
}

// applyStoredAppearance applies the persisted Appearance natively. startup calls
// it while the window is still hidden, so a stored Dark never flashes Light.
func (a *App) applyStoredAppearance() {
	a.appearanceMu.Lock()
	defer a.appearanceMu.Unlock()
	a.applyAppearance(a.GetAppearance())
}

func (a *App) applyAppearance(mode string) {
	if a.applyAppearanceFunc != nil {
		a.applyAppearanceFunc(mode)
		return
	}
	setNativeAppearance(mode)
}

// GetPluginSettings returns the persisted plugin enable/disable preferences.
// Returns the zero-value PluginSettings when the daemon is not connected
// or when the RPC fails — callers MUST also gate on a toggleLoaded-style
// guard (the React Settings UI does this via `pluginsLoaded`).
//
// PLUG-03 / Phase 92.
func (a *App) GetPluginSettings() daemon.PluginSettings {
	if a.client == nil {
		return daemon.PluginSettings{}
	}
	s, err := a.client.GetPluginSettings()
	if err != nil {
		return daemon.PluginSettings{}
	}
	return s
}

// SetPluginSettings persists plugin preferences via the daemon AND
// broadcasts the change to all open desktop terminals via the
// "settings:plugins" Wails runtime event (PLUG-03).
//
// EventsEmit lives in app.go ONLY — internal/daemon has no Wails runtime
// context (Pitfall #2). The event fires AFTER the daemon RPC succeeds:
// a failed save MUST NOT emit the event, otherwise consumers would see
// a state the daemon never persisted.
func (a *App) SetPluginSettings(s daemon.PluginSettings) error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	if err := a.client.SetPluginSettings(s); err != nil {
		return err
	}
	// WR-05: guard against nil a.ctx (test harness or early Wails-bound
	// RPC fired before startup) — runtime.EventsEmit panics on nil ctx.
	// Mirrors the existing pattern at app.go:266 / app.go:355 / app.go:1006.
	if a.ctx != nil && a.ctx.Value("frontend") != nil {
		runtime.EventsEmit(a.ctx, "settings:plugins", s)
	}
	return nil
}

// SetSearchConfig persists ONLY the find-bar SearchConfig sub-key of
// PluginSettings via the daemon AND broadcasts the resulting full
// PluginSettings to all open desktop terminals via the "settings:plugins"
// Wails runtime event.
//
// Phase 94-07 WR-03 (gap closure) — used by TerminalPanel.handleSearchOptionsChange
// instead of SetPluginSettings(full snapshot from prop), which raced
// PluginsSection's stale local edit buffer.
//
// The event payload is the full PluginSettings (re-fetched via the daemon)
// because App.tsx's EventsOn('settings:plugins') subscription expects a
// PluginSettings shape — same listener consumes both Set methods. The
// re-fetch happens on the App side so the event reflects the post-write
// truth (including the unchanged non-search fields).
func (a *App) SetSearchConfig(cfg daemon.SearchConfig) error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	if err := a.client.SetSearchConfig(cfg); err != nil {
		return err
	}
	// Re-fetch the full PluginSettings so the event payload matches the
	// SetPluginSettings event shape (App.tsx listener expects PluginSettings).
	full, err := a.client.GetPluginSettings()
	if err != nil {
		// Persistence succeeded but readback failed — synthesize a payload
		// from defaults + new SearchConfig so listeners still receive a frame.
		// The next GetPluginSettings call will reconcile.
		full = daemon.PluginSettings{SearchConfig: cfg}
	}
	// WR-05: guard against nil a.ctx (test harness or pre-startup RPC).
	if a.ctx != nil && a.ctx.Value("frontend") != nil {
		runtime.EventsEmit(a.ctx, "settings:plugins", full)
	}
	return nil
}

// SetWebLinksConfig persists ONLY the WebLinksConfig sub-key of
// PluginSettings via the daemon AND broadcasts the resulting full
// PluginSettings to all open desktop terminals via the "settings:plugins"
// Wails runtime event.
//
// Phase 95 LNK-05 / LNK-06 — mirror of Phase 94-07 SetSearchConfig. The
// sub-key writer preserves PluginsSection's edit buffer semantics: a
// future Settings advanced-disclosure write (Phase 99 / PUI-03) cannot
// stomp an in-flight Plugins-tab boolean edit.
//
// The event payload is the full PluginSettings (re-fetched via the daemon)
// because App.tsx's EventsOn('settings:plugins') subscription expects a
// PluginSettings shape — the same listener consumes SetPluginSettings,
// SetSearchConfig, and SetWebLinksConfig events. The re-fetch happens on
// the App side so the event reflects the post-write truth (including the
// unchanged non-web-links fields).
func (a *App) SetWebLinksConfig(cfg daemon.WebLinksConfig) error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	if err := a.client.SetWebLinksConfig(cfg); err != nil {
		return err
	}
	// Re-fetch the full PluginSettings so the event payload matches the
	// SetPluginSettings event shape (App.tsx listener expects PluginSettings).
	full, err := a.client.GetPluginSettings()
	if err != nil {
		// Persistence succeeded but readback failed — synthesize a payload
		// from defaults + new WebLinksConfig so listeners still receive a
		// frame. The next GetPluginSettings call will reconcile.
		full = daemon.PluginSettings{WebLinksConfig: cfg}
	}
	// WR-05: guard against nil a.ctx (test harness or pre-startup RPC).
	if a.ctx != nil && a.ctx.Value("frontend") != nil {
		runtime.EventsEmit(a.ctx, "settings:plugins", full)
	}
	return nil
}

// SetImageConfig persists ONLY the ImageConfig sub-key of PluginSettings
// via the daemon, then re-fetches the full PluginSettings and emits
// 'settings:plugins' so the React listener consumes it like a
// SetPluginSettings frame (same shape, same handler).
//
// Phase 96 IMG-02 — mirror of Phase 95 SetWebLinksConfig and Phase 94-07
// SetSearchConfig. Concurrency contract is delegated to the daemon's
// engine.SetImageConfig sub-key writer (mutate under e.mu.Lock(); save;
// capture listener; release lock; invoke listener after release).
//
// Note on next-session-only semantics: the event fires (so future
// <details> UIs and the web SSE consumer reflect the new persisted
// value), but the desktop TerminalPanel mount useEffect intentionally
// does NOT include `imageConfig` in any hot-swap dep array — newly-
// mounted sessions pick up the new StorageLimit; already-open sessions
// do not. The PluginsSection italic caption is the user-facing
// affordance for this constraint.
func (a *App) SetImageConfig(cfg daemon.ImageConfig) error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	if err := a.client.SetImageConfig(cfg); err != nil {
		return err
	}
	// Re-fetch the full PluginSettings so the event payload matches the
	// SetPluginSettings event shape (App.tsx listener expects PluginSettings).
	full, err := a.client.GetPluginSettings()
	if err != nil {
		// Persistence succeeded but readback failed — synthesize a payload
		// from defaults + new ImageConfig so listeners still receive a
		// frame. The next GetPluginSettings call will reconcile.
		full = daemon.PluginSettings{ImageConfig: cfg}
	}
	// WR-05: guard against nil a.ctx (test harness or pre-startup RPC).
	// Phase 95 code-review fix carried forward.
	if a.ctx != nil && a.ctx.Value("frontend") != nil {
		runtime.EventsEmit(a.ctx, "settings:plugins", full)
	}
	return nil
}

// configDir returns os.UserConfigDir()/portty (~/Library/Application Support/portty
// on macOS), creating it 0700 if it does not exist.
func configDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "portty")
	_ = os.MkdirAll(dir, 0700)
	return dir
}

// ShareResult is what the share bindings return. They never throw: a failure
// fills ErrorCode (the daemon share error codes, or start_failed / stop_failed
// when the daemon is unreachable) and ErrorDetail. URL is the full-control link.
type ShareResult struct {
	Shared      bool   `json:"shared"`
	URL         string `json:"url"`
	FirstShare  bool   `json:"firstShare"`
	ErrorCode   string `json:"errorCode"`
	ErrorDetail string `json:"errorDetail"`
}

func shareResult(resp daemon.ShareResponse, err error, fallbackCode string) ShareResult {
	if err == nil {
		return ShareResult{Shared: resp.Shared, URL: resp.URL, FirstShare: resp.FirstShare}
	}
	var se *daemon.ShareError
	if errors.As(err, &se) {
		return ShareResult{ErrorCode: se.Code, ErrorDetail: se.Detail}
	}
	return ShareResult{ErrorCode: fallbackCode, ErrorDetail: err.Error()}
}

// GetSessionShare reports whether a session is shared and its link.
func (a *App) GetSessionShare(id string) ShareResult {
	if a.client == nil {
		return ShareResult{ErrorCode: "unavailable", ErrorDetail: "daemon not connected"}
	}
	resp, err := a.client.GetSessionShare(id)
	return shareResult(resp, err, "unavailable")
}

// SetSessionShared flips the session's one share switch in the daemon, the
// same state `portty share` / `portty unshare` and the sidebar menu flip.
func (a *App) SetSessionShared(id string, shared bool) ShareResult {
	code := "start_failed"
	if !shared {
		code = "stop_failed"
	}
	if a.client == nil {
		return ShareResult{ErrorCode: code, ErrorDetail: "daemon not connected"}
	}
	resp, err := a.client.SetSessionShared(id, shared)
	return shareResult(resp, err, code)
}

// ctDisclosurePath returns the path to the CT disclosure acknowledgement file.
func ctDisclosurePath() string {
	return filepath.Join(configDir(), "ct_disclosed")
}

// HasCTDisclosure returns true if the user has acknowledged the CT log disclosure.
func (a *App) HasCTDisclosure() bool {
	_, err := os.Stat(ctDisclosurePath())
	return err == nil
}

// AcknowledgeCTDisclosure persists the CT disclosure acknowledgement.
func (a *App) AcknowledgeCTDisclosure() error {
	return os.WriteFile(ctDisclosurePath(), []byte("1"), 0600)
}

// RegenerateSigningKey rotates the HMAC signing key (D-16 panic button in
// Settings > Security). Every old link stops verifying; shares get new links.
func (a *App) RegenerateSigningKey() error {
	if a.client == nil {
		return fmt.Errorf("daemon not connected")
	}
	return a.client.RegenerateSigningKey()
}

// OpenDirectoryDialog opens a native OS folder picker and returns the selected path.
// Returns "" if the user cancels. Falls back to the user's home directory when
// defaultDir is empty.
func (a *App) OpenDirectoryDialog(defaultDir string) (string, error) {
	if defaultDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			defaultDir = home
		}
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Select Working Directory",
		DefaultDirectory: defaultDir,
	})
}

// SaveTerminalSession opens a native Save File dialog and writes the supplied
// terminal scrollback content to the user-chosen path. Cancellation is silent
// success. Returns wrapped errors for dialog setup or write failures.
//
// Phase 97 SER-01. Follows the Wails dialog cancel="" pattern. Uses saveFileDialogFunc indirection (function-injection per
// PROJECT.md "Key Decisions") so unit tests can mock the Wails runtime.
func (a *App) SaveTerminalSession(defaultDir, defaultName, content string) error {
	if defaultDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			defaultDir = home
		}
	}
	path, err := a.saveFileDialogFunc(a.ctx, runtime.SaveDialogOptions{
		Title:                "Save Terminal As… (file will include any printed secrets)",
		DefaultDirectory:     defaultDir,
		DefaultFilename:      defaultName,
		CanCreateDirectories: true,
		Filters: []runtime.FileFilter{
			{DisplayName: "Text File (*.txt)", Pattern: "*.txt"},
		},
	})
	if err != nil {
		return fmt.Errorf("SaveTerminalSession: dialog: %w", err)
	}
	if path == "" {
		return nil // user cancelled — silent success, like OpenDirectoryDialog
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("SaveTerminalSession: write: %w", err)
	}
	return nil
}

// SetTrayProgress sets the cross-session aggregate progress quartile and
// refreshes the system tray icon if the quartile changed.
//
// Quartile semantics: 0 = no active progress (revert to base icon);
// 1..4 = 25/50/75/100% quartile glyphs. Frontend caller is App.tsx,
// which debounces at 200ms before invoking this RPC (Pitfall #5);
// the Go-side idempotency check (Pitfall #3 transition guard) ensures
// identical quartile values do not churn the platform tray API even
// if the debounce is bypassed by a slow flap.
//
// Returns an error if quartile is out of range [0,4]; silent no-op if
// the tray subsystem hasn't initialized (a.trayInit == false).
func (a *App) SetTrayProgress(quartile int) error {
	if !a.trayInit {
		return nil
	}
	if quartile < 0 || quartile > 4 {
		return fmt.Errorf("SetTrayProgress: quartile out of range [0,4]: %d", quartile)
	}
	if a.lastTrayQuartile.Load() == int32(quartile) {
		return nil
	}
	a.lastTrayQuartile.Store(int32(quartile))
	if a.refreshTrayStateFunc != nil {
		a.refreshTrayStateFunc()
	} else {
		a.refreshTrayState()
	}
	return nil
}

// GetTailscaleStatus runs a fresh Tailscale health check and returns it.
// It goes through checkTailscaleHealth so the poller knows every value the
// frontend has seen and emits the recovery from a transient failure.
func (a *App) GetTailscaleStatus() webserver.TailscaleHealth {
	return a.checkTailscaleHealth(context.Background())
}

// openAppCmd uses an absolute path so a modified PATH cannot swap in another
// `open` (review IN-05).
func openAppCmd(name string) *exec.Cmd {
	return exec.Command("/usr/bin/open", "-a", name)
}

// OpenTailscale launches the installed Tailscale app, or opens its download
// page if that fails (NET-01: it never installs or configures anything). The
// argv and URL are fixed; no frontend value reaches exec (T-02-30).
func (a *App) OpenTailscale() error {
	openApp := a.openAppFunc
	if openApp == nil {
		openApp = func(name string) error { return openAppCmd(name).Run() }
	}
	if err := openApp("Tailscale"); err == nil {
		return nil
	}
	openURL := a.openURLFunc
	if openURL == nil {
		openURL = func(url string) {
			if a.ctx != nil {
				runtime.BrowserOpenURL(a.ctx, url)
			}
		}
	}
	openURL("https://tailscale.com/download/mac")
	return nil
}

func (a *App) tailscaleCheck(ctx context.Context) webserver.TailscaleHealth {
	if a.tailscaleCheckFunc != nil {
		return a.tailscaleCheckFunc(ctx)
	}
	return webserver.CheckHealth(ctx)
}

// GetRemoteSessionsWithMeta discovers tailnet peers and fetches their shareable-session
// metadata via the open /api/sessions/meta endpoint (no cap required). Returns ALL
// probed peers including unreachable ones (Reachable=false) and peers with zero
// shareable sessions (Reachable=true, len(Sessions)==0) — enabling honest per-peer
// states in the Remote Sessions panel (RB-01, RB-04).
// Peers signed in to a different Tailscale account are dropped (SHAR-01).
func (a *App) GetRemoteSessionsWithMeta() []RemotePeerSessions {
	if a.client == nil {
		return []RemotePeerSessions{}
	}
	peers, err := a.client.ListTailnetPeers()
	if err != nil || len(peers) == 0 {
		return []RemotePeerSessions{}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return remotePeersFromGroups(tailnet.FetchAllPeerSessionsMeta(ctx, peers))
}

// remotePeersFromGroups maps the tailnet probe groups to the binding type. A
// group with no sessions keeps an empty (never nil) slice so it encodes as [].
func remotePeersFromGroups(groups []tailnet.PeerSessionMetaGroup) []RemotePeerSessions {
	results := make([]RemotePeerSessions, 0, len(groups))
	for _, g := range groups {
		sessions := make([]RemoteSession, 0, len(g.Sessions))
		for _, s := range g.Sessions {
			sessions = append(sessions, RemoteSession{
				ID:     s.ID,
				Name:   s.Name,
				Status: s.Status,
				URL:    s.URL,
			})
		}
		results = append(results, RemotePeerSessions{
			Hostname:  g.Hostname,
			DNSName:   g.DNSName,
			Reachable: g.Reachable,
			Sessions:  sessions,
			Desktop:   g.Desktop,
		})
	}
	return results
}

// PeerConnectResult is what ConnectPeerSession returns. It never throws: a
// failure fills ErrorCode with a POST /peers/connect code, or "unreachable" when
// the daemon can't be reached. URL is the session's link and carries the cap.
type PeerConnectResult struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	URL       string `json:"url"`
	ErrorCode string `json:"errorCode"`
}

// ConnectPeerSession connects to a session shared from another Mac on the same
// Tailscale account through the daemon (the same path `portty attach` uses).
// The daemon keeps the capability, so the remote terminal attaches through
// /api/relay/remote/{sessionId}/ws.
func (a *App) ConnectPeerSession(host, sessionID string) PeerConnectResult {
	if a.client == nil {
		return PeerConnectResult{ErrorCode: daemon.PeerErrUnreachable}
	}
	res, err := a.client.ConnectPeer(host, sessionID)
	if err != nil {
		var pe *daemon.PeerConnectError
		if errors.As(err, &pe) {
			return PeerConnectResult{ErrorCode: pe.Code}
		}
		return PeerConnectResult{ErrorCode: daemon.PeerErrUnreachable}
	}
	return PeerConnectResult{SessionID: res.SessionID, Name: res.Name, Host: res.Host, URL: res.URL}
}

// RemotePortResult is what OpenRemotePort returns. It never throws: a failure
// fills ErrorCode (a daemon.PortErr* code, or "unreachable"). The frontend
// opens URL only when Status is "open" and shows the consent sheet when it is
// "consent". It carries no capability or port token.
type RemotePortResult struct {
	Status    string `json:"status"`
	URL       string `json:"url"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	ErrorCode string `json:"errorCode"`
}

// OpenRemotePort asks the daemon to open a loopback forward for a remote
// session's localhost URL. consent is false on the first click (the daemon
// answers "consent" when the user has not yet approved this Mac and port) and
// true once the user has approved.
func (a *App) OpenRemotePort(sessionID, rawURL string, consent bool) RemotePortResult {
	if a.client == nil {
		return RemotePortResult{ErrorCode: daemon.PortErrUnreachable}
	}
	h, err := a.client.HealthInfo()
	if err != nil {
		return RemotePortResult{ErrorCode: daemon.PortErrUnreachable}
	}
	// An API 4 daemon kept running after an upgrade has no forward code.
	if daemon.DaemonAPI(h) < daemon.PortProxyAPI {
		return RemotePortResult{ErrorCode: daemon.PortErrDaemonOutdated}
	}
	res, err := a.client.OpenRemotePort(sessionID, rawURL, consent)
	if err != nil {
		var pe *daemon.PortOpenError
		if errors.As(err, &pe) {
			return RemotePortResult{ErrorCode: pe.Code}
		}
		return RemotePortResult{ErrorCode: daemon.PortErrUnreachable}
	}
	return RemotePortResult{Status: res.Status, URL: res.URL, Host: res.Host, Port: res.Port}
}

// startTrayPoller starts a background goroutine that refreshes tray state
// (icon, tooltip, session list) immediately and then every 5 seconds.
// The goroutine exits when ctx is cancelled (Wails shutdown).
func (a *App) startTrayPoller(ctx context.Context) {
	go func() {
		// Do an immediate refresh before the first tick. Each refresh first
		// brings a dead daemon back (R6), so the tray reads the new one.
		a.respawnDaemonIfDown(time.Now())
		a.refreshTrayState()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.respawnDaemonIfDown(time.Now())
				a.rehomeIfUnmanaged(time.Now())
				a.refreshTrayState()
			case <-ctx.Done():
				return
			}
		}
	}()
}

// refreshTrayState reads daemon connectivity and session list, then updates
// the tray icon, tooltip, and session menu entries.
func (a *App) refreshTrayState() {
	if !a.trayInit {
		return // tray not yet initialised
	}
	if a.client == nil {
		// Startup failed — tray is visible but daemon is unreachable.
		// Show error icon and appropriate tooltip.
		a.updateTray(nil, false)
		a.setTrayDesktopLine("")
		return
	}
	connected := a.client.Health() == nil
	var sessions []SessionInfo
	desktopLine := "" // an unreachable daemon or a failed read clears the line
	if connected {
		sessions = a.ListSessions()
		// gui=1 tells the daemon this GUI is running, which makes it the lapse sender.
		if st, err := a.client.DesktopStatusAsGUI(); err == nil {
			desktopLine = desktopTrayLine(st)
			a.claimAndPostLapse(st)
		}
	}
	a.updateTray(sessions, connected)
	a.setTrayDesktopLine(desktopLine)
}

// claimAndPostLapse is the GUI half of the lapse notification's one-sender rule
// (CONTEXT: the GUI when it runs, otherwise the daemon): a new lapse in
// awaiting_approval is claimed once, and only the winner posts, so a lapse the
// daemon already took posts nothing here. A failed claim is not retried; the
// daemon posts itself if no claim reaches it.
func (a *App) claimAndPostLapse(st daemon.DesktopStatusResponse) {
	seq := int64(st.LapseSeq)
	tried := a.lapseTried.Load()
	awaiting := st.State == "awaiting_approval"
	if !awaiting || seq < tried {
		// The lapse is over, or LapseSeq restarted (a new daemon or a rebuilt
		// Manager): the next lapse is claimed whatever its number.
		if a.lapseTried.CompareAndSwap(tried, 0) {
			tried = 0
		}
	}
	if !awaiting || seq <= tried || st.LapseSeq <= st.LapseClaimedSeq {
		return
	}
	if !a.lapseTried.CompareAndSwap(tried, seq) {
		return // another refresh took this lapse
	}
	if won, err := a.client.ClaimDesktopLapse(st.LapseSeq); err == nil && won {
		a.sendNotificationFunc("portty.desktop-approval-lapse", "Portty", "Portty desktop needs approval at the Mac.")
	}
}

// checkTailscaleHealth runs one health check and emits "tailscale:health" when
// it is the first result or differs from the last one. The first result is
// always emitted: "not connected" is the zero value, so comparing against a
// zero starting point would never report a launch-time disconnect. The emit
// happens under healthMu so events reach the frontend in lastHealth order.
func (a *App) checkTailscaleHealth(ctx context.Context) webserver.TailscaleHealth {
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	h := a.tailscaleCheck(checkCtx)
	cancel()
	a.healthMu.Lock()
	defer a.healthMu.Unlock()
	if a.lastHealth == nil || *a.lastHealth != h {
		a.lastHealth = &h
		a.emitEvent("tailscale:health", h)
	}
	return h
}

// startWakeWatcher forwards the 05-10 wake/network detector to the frontend as
// system:wake ("wake" or "network"), so guest views redial right after sleep or
// a network switch instead of waiting out the watchdog (user requirement, SHAR-07).
// The detector closes its channel when ctx ends, which ends the goroutine.
func (a *App) startWakeWatcher(ctx context.Context) {
	watch := a.wakeWatchFunc
	if watch == nil {
		watch = wakewatch.Watch
	}
	events := watch(ctx)
	go func() {
		for r := range events {
			a.emitEvent("system:wake", string(r))
			a.askSync()
		}
	}()
}

// startHealthPoller checks Tailscale health once immediately and then every
// 10 seconds. The goroutine exits when ctx is cancelled (Wails shutdown).
func (a *App) startHealthPoller(ctx context.Context) {
	go func() {
		a.checkTailscaleHealth(ctx)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.checkTailscaleHealth(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
}

// Re-home retry schedule: gaps after the 1st..4th attempts, then every
// rehomeEvery, at most rehomeMaxAttempts attempts per GUI run.
var rehomeBackoff = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute}

const (
	rehomeEvery       = 10 * time.Minute
	rehomeMaxAttempts = 8
)
