// Command portty-probe is the throwaway iCloud test app of Phase 27 (SIGN-01). One binary is the
// app with a window, the launchd daemon and the command, as Portty is. Each process writes a
// fresh random value to iCloud key-value storage and to a synced Keychain item, reads the other
// Mac's value and echoes its nonce back. It is a separate module and is never part of Portty.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	usage = `usage: portty-probe [command]

  (no command)          open the window
  daemon                run as the launchd job
  install home|office   label this Mac and start the launchd job
  status [minutes]      show what arrived in the last minutes (default 30)
  uninstall             stop the job, remove this Mac's synced values and the probe's files
`
	jobLabel      = "app.portty.iCloudProbe.daemon"
	keychainGroup = "S2K7P43927.app.portty.iCloudProbe"
	nonceLife     = 10 * time.Minute // not shorter: Apple throttles frequent key-value writes
	tickEvery     = 30 * time.Second
	lookEvery     = 5 * time.Second
)

var (
	routes = []string{"kv", "kc"}
	modes  = []string{"app", "daemon"}

	// Replaced by the tests.
	launchctl = func(args ...string) ([]byte, error) {
		return exec.Command("/bin/launchctl", args...).CombinedOutput()
	}
	executable = func() (string, error) {
		p, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.EvalSymlinks(p)
	}
	pushWait = 10 * time.Second // for a removal to reach iCloud before the process ends
)

// AppKit, the run loop and the key-value store need the process's first thread.
func init() { runtime.LockOSThread() }

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw io.Writer) int {
	switch {
	case len(args) == 0:
		return live("app")
	case args[0] == "daemon" && len(args) == 1:
		return live("daemon")
	case args[0] == "install" && len(args) == 2:
		return install(args[1], out, errw)
	case args[0] == "status" && len(args) == 1:
		return status(out, 30, time.Now())
	case args[0] == "status" && len(args) == 2:
		if minutes, err := strconv.Atoi(args[1]); err == nil && minutes > 0 {
			return status(out, minutes, time.Now())
		}
	case args[0] == "uninstall" && len(args) == 1:
		return uninstall(out, errw)
	}
	_, _ = fmt.Fprint(errw, usage)
	return 2
}

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		panic(err) // every file the probe has lives under it
	}
	return h
}

func supportDir() string {
	return filepath.Join(home(), "Library", "Application Support", "PorttyProbe")
}

func plistPath() string {
	return filepath.Join(home(), "Library", "LaunchAgents", jobLabel+".plist")
}

func target() (domain, job string) {
	domain = "gui/" + strconv.Itoa(os.Getuid())
	return domain, domain + "/" + jobLabel
}

// readLabel is this Mac's name in the test, home or office. ok is false until install ran.
func readLabel() (label string, ok bool) {
	b, err := os.ReadFile(filepath.Join(supportDir(), "label"))
	label = strings.TrimSpace(string(b))
	return label, err == nil && isLabel(label)
}

// tilde keeps the account name out of logs and pasted output.
func tilde(path string) string {
	if rest, ok := strings.CutPrefix(path, home()); ok && (rest == "" || rest[0] == '/') {
		return "~" + rest
	}
	return path
}

// record is one tick, one JSON line of app.jsonl or daemon.jsonl.
type record struct {
	TS           string   `json:"ts"`
	Mode         string   `json:"mode"`
	Mac          string   `json:"mac"`
	BundlePath   string   `json:"bundlePath"`
	BundleID     string   `json:"bundleID"`
	LaunchdLabel string   `json:"launchdLabel"`
	EntKVStore   string   `json:"ent_kvstore"`
	EntGroups    []string `json:"ent_keychain_groups"`
	ICloudToken  bool     `json:"icloudToken"`
	KV           routeRec `json:"kv"`
	KC           routeRec `json:"kc"`
}

type routeRec struct {
	Nonce        string   `json:"nonce"`
	Issued       int64    `json:"issued"`
	Peer         string   `json:"peer"` // the other Mac's value as read, "" when absent
	SyncReturned *bool    `json:"syncReturned,omitempty"`
	ChangeReason *int     `json:"changeReason,omitempty"`
	ChangedKeys  []string `json:"changedKeys,omitempty"`
	OSStatus     int      `json:"osstatus"`
	OSStatusText string   `json:"osstatusText,omitempty"`
}

func (r record) route(name string) routeRec {
	if name == "kv" {
		return r.KV
	}
	return r.KC
}

// loggable keeps a value that is not ours in form out of the log.
func loggable(text string) string {
	if _, err := parseSlot(text); text != "" && err != nil {
		return "invalid"
	}
	return text
}

// prober is one process's own slots. It never writes or deletes another one.
type prober struct {
	mode    string
	own     map[string]slot   // by route
	written map[string]string // by route, what the store holds
}

func newProber(mode string) *prober {
	return &prober{mode: mode, own: map[string]slot{}, written: map[string]string{}}
}

// next is this process's slot for a route after a look at the other Mac's one.
func (p *prober) next(route, mac string, now time.Time, peerText string) slot {
	s := p.own[route]
	if s.Mac != mac || now.Unix()-s.Issued >= int64(nonceLife.Seconds()) {
		var b [8]byte
		_, _ = rand.Read(b[:]) // never fails
		s = slot{mac, p.mode, hex.EncodeToString(b[:]), now.Unix(), s.Echo}
	}
	s = answer(s, peerText)
	p.own[route] = s
	return s
}

// tick looks at both routes once, writes this process's slots when they changed and logs what it
// saw. Without the entitlement nothing is written, so an unsigned or wrongly signed build leaves
// iCloud and the Keychain as they are.
func (p *prober) tick(mac string, now time.Time) error {
	peer := "office"
	if mac == "office" {
		peer = "home"
	}
	key, peerKey := mac+"."+p.mode, peer+"."+p.mode
	in := readInfo()
	rec := record{
		TS: now.UTC().Format(time.RFC3339), Mode: p.mode, Mac: mac,
		BundlePath: tilde(in.BundlePath), BundleID: in.BundleID, LaunchdLabel: os.Getenv("XPC_SERVICE_NAME"),
		EntKVStore: in.KVStore, EntGroups: in.Groups, ICloudToken: in.ICloudToken,
	}

	synced := kvSync()
	kv := kvGet(peerKey)
	s := p.next("kv", mac, now, kv.Value)
	if in.KVStore != "" && s.String() != p.written["kv"] {
		kvSet(key, s.String())
		p.written["kv"] = s.String()
	}
	rec.KV = routeRec{Nonce: s.Nonce, Issued: s.Issued, Peer: loggable(kv.Value), SyncReturned: &synced,
		ChangeReason: kv.ChangeReason, ChangedKeys: kv.ChangedKeys}

	got := kcGet(peerKey)
	s = p.next("kc", mac, now, got.Value)
	rec.KC = routeRec{Nonce: s.Nonce, Issued: s.Issued, Peer: loggable(got.Value),
		OSStatus: got.OSStatus, OSStatusText: got.OSStatusText}
	if slices.Contains(in.Groups, keychainGroup) && s.String() != p.written["kc"] {
		if set := kcSet(key, s.String()); set.OSStatus == 0 {
			p.written["kc"] = s.String()
		} else {
			rec.KC.OSStatus, rec.KC.OSStatusText = set.OSStatus, set.OSStatusText
		}
	}

	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(supportDir(), p.mode+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// live is the app and the daemon: the same loop, with a window or a bare run loop in front.
func live(mode string) int {
	go func() {
		p := newProber(mode)
		var last time.Time
		for {
			now := time.Now()
			mac, ok := readLabel()
			switch {
			case !ok:
				p, last = newProber(mode), time.Time{} // install again writes afresh
			case now.Sub(last) >= tickEvery:
				last = now
				if err := p.tick(mac, now); err != nil {
					_, _ = fmt.Fprintln(os.Stderr, "portty-probe:", err)
				}
			}
			if mode == "app" {
				windowText(windowReport(mac, ok, last, now))
			}
			time.Sleep(lookEvery)
		}
	}()
	if mode == "app" {
		runApp()
	} else {
		runLoop()
	}
	return 0
}

func windowReport(mac string, ok bool, last, now time.Time) string {
	if !ok {
		return "Run the install command first."
	}
	return fmt.Sprintf("Portty Probe on the %s Mac. Leave this window open.\nLast look: %s\n\n%s",
		mac, last.Format("15:04:05"), verdictLines(mac, now.Add(-30*time.Minute), now))
}

// readLog returns the records of one mode, the newest line as written and the number of lines
// that did not parse (a line being written while this reads).
func readLog(mode string) (recs []record, latest string, skipped int) {
	b, err := os.ReadFile(filepath.Join(supportDir(), mode+".jsonl"))
	if err != nil {
		return nil, "", 0
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		var r record
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			skipped++
			continue
		}
		recs, latest = append(recs, r), sc.Text()
	}
	return recs, latest, skipped
}

// verdictLines is one line per route and mode, judged from this Mac's own logs.
func verdictLines(mac string, start, now time.Time) string {
	var b strings.Builder
	for _, route := range routes {
		for _, mode := range modes {
			recs, _, _ := readLog(mode)
			issued := map[string]time.Time{}
			var reads []read
			for _, r := range recs {
				at, err := time.Parse(time.RFC3339, r.TS)
				if err != nil || r.Mac != mac {
					continue
				}
				rr := r.route(route)
				issued[rr.Nonce] = time.Unix(rr.Issued, 0)
				entitled := r.EntKVStore != ""
				if route == "kc" {
					entitled = slices.Contains(r.EntGroups, keychainGroup)
				}
				reads = append(reads, read{At: at, Slot: rr.Peer, Entitled: entitled, OSStatus: rr.OSStatus,
					SyncFailed: rr.SyncReturned != nil && !*rr.SyncReturned})
			}
			text := "no record"
			if len(reads) > 0 {
				text = describe(verdict(issued, reads, mac, start.Truncate(time.Second), now))
			}
			_, _ = fmt.Fprintf(&b, "%s %s: %s\n", route, mode, text)
		}
	}
	return b.String()
}

func describe(v result) string {
	switch {
	case v.State == "pass":
		return fmt.Sprintf("pass (round trip in %d s, echoed nonce %s)", v.Seconds, v.Nonce)
	case v.State == "one-way" && v.StaleEcho:
		return "one-way (the other Mac's value arrived, its echo of this Mac is stale)"
	case v.State == "one-way":
		return "one-way (the other Mac's value arrived, no echo of this Mac yet)"
	case v.State == "not-arrived":
		return fmt.Sprintf("not-arrived (waited %d min)", v.Minutes)
	}
	return v.State
}

func status(out io.Writer, minutes int, now time.Time) int {
	in := readInfo()
	or := func(s, empty string) string {
		if s == "" {
			return empty
		}
		return s
	}
	mac, ok := readLabel()
	if !ok {
		mac = ""
	}
	start := now.Add(-time.Duration(minutes) * time.Minute)
	_, _ = fmt.Fprintf(out, "command: %s\nbundle ID: %s\nkey-value entitlement: %s\nKeychain entitlement: %s\nlabel: %s\nwindow: last %d min, %s to %s\n",
		tilde(os.Args[0]), or(in.BundleID, "none"), or(in.KVStore, "absent"), or(strings.Join(in.Groups, " "), "absent"),
		or(mac, "not installed"), minutes, start.UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339))
	for _, mode := range modes {
		_, latest, skipped := readLog(mode)
		_, _ = fmt.Fprintf(out, "latest %s record: %s\n", mode, or(latest, "none"))
		if skipped > 0 {
			_, _ = fmt.Fprintf(out, "unreadable %s lines: %d\n", mode, skipped)
		}
	}
	_, _ = fmt.Fprint(out, verdictLines(mac, start, now))
	return 0
}

// agentPlist is the LaunchAgent for the daemon at exe, shaped like Portty's.
func agentPlist(exe string) ([]byte, error) {
	var esc bytes.Buffer
	if err := xml.EscapeText(&esc, []byte(exe)); err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>daemon</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
</dict>
</plist>
`, jobLabel, esc.String()), nil
}

func install(label string, out, errw io.Writer) int {
	fail := func(code int, msg any) int {
		_, _ = fmt.Fprintln(errw, "portty-probe install:", msg)
		return code
	}
	if !isLabel(label) {
		return fail(2, "the label is home or office")
	}
	exe, err := executable()
	if err != nil {
		return fail(1, err)
	}
	if strings.HasPrefix(exe, "/Volumes/") || strings.Contains(exe, "/AppTranslocation/") {
		return fail(1, "Move Portty Probe to the Applications folder, open it from there, then run install again.")
	}
	plist, err := agentPlist(exe)
	if err != nil {
		return fail(1, err)
	}
	link := filepath.Join(supportDir(), "portty-probe")
	if err := os.MkdirAll(supportDir(), 0o700); err != nil {
		return fail(1, err)
	}
	if err := os.WriteFile(filepath.Join(supportDir(), "label"), []byte(label), 0o600); err != nil {
		return fail(1, err)
	}
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		return fail(1, err)
	}
	if err := os.Symlink(exe, link); err != nil {
		return fail(1, err)
	}
	if err := os.MkdirAll(filepath.Dir(plistPath()), 0o755); err != nil {
		return fail(1, err)
	}
	if err := os.WriteFile(plistPath(), plist, 0o644); err != nil {
		return fail(1, err)
	}
	domain, job := target()
	_, _ = launchctl("bootout", job) // fails when the job is not loaded, which is fine
	// A job that was just booted out can still be leaving, and launchd refuses it until it is gone.
	for try := 1; ; try++ {
		msg, err := launchctl("bootstrap", domain, plistPath())
		if err == nil {
			break
		}
		if try == 10 {
			return fail(1, fmt.Sprintf("launchctl bootstrap: %v: %s", err, bytes.TrimSpace(msg)))
		}
		time.Sleep(500 * time.Millisecond)
	}
	_, _ = fmt.Fprintf(out, "Installed as %s. Now run:\n\"$HOME/Library/Application Support/PorttyProbe/portty-probe\" status\n", label)
	return 0
}

func uninstall(out, errw io.Writer) int {
	fail := func(msg any) int {
		_, _ = fmt.Fprintln(errw, "portty-probe uninstall:", msg)
		return 1
	}
	_, job := target()
	if msg, err := launchctl("bootout", job); err != nil {
		if _, loaded := launchctl("print", job); loaded == nil {
			return fail(fmt.Sprintf("the job is still loaded: %v: %s", err, bytes.TrimSpace(msg)))
		}
	}
	mac, ok := readLabel()
	// The label goes first: an open window stops writing when it is missing.
	if err := os.Remove(filepath.Join(supportDir(), "label")); err != nil && !os.IsNotExist(err) {
		return fail(err)
	}
	var left []string // synced values that may still exist
	if ok {
		in := readInfo()
		kv, kc := in.KVStore != "", slices.Contains(in.Groups, keychainGroup)
		for _, mode := range modes {
			key := mac + "." + mode // this Mac's own slots only
			if kv {
				kvSet(key, "")
			}
			if kc {
				if del := kcDelete(key); del.OSStatus != 0 && del.OSStatus != errSecItemNotFound {
					left = append(left, fmt.Sprintf("Keychain %s (%d)", key, del.OSStatus))
				}
			}
		}
		if !kv {
			left = append(left, "key-value (not entitled)")
		}
		if !kc {
			left = append(left, "Keychain (not entitled)")
		}
		if kv || kc {
			kvSync()
			time.Sleep(pushWait)
		}
	}
	if err := os.Remove(plistPath()); err != nil && !os.IsNotExist(err) {
		return fail(err)
	}
	if err := os.RemoveAll(supportDir()); err != nil {
		return fail(err)
	}
	_, _ = fmt.Fprintln(out, "Removed the launchd job and the PorttyProbe folder.")
	if len(left) > 0 {
		return fail("synced values not removed: " + strings.Join(left, ", "))
	}
	if ok {
		_, _ = fmt.Fprintln(out, "Removed this Mac's synced values. Now drag Portty Probe to the Trash.")
	}
	return 0
}
