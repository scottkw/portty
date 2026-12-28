package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestVerdict(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	now := start.Add(30 * time.Minute)
	// aa01 was issued inside the window, bb02 an hour before it.
	issued := map[string]time.Time{"aa01": start.Add(time.Minute), "bb02": start.Add(-time.Hour)}
	at := func(min int, text string) read {
		return read{At: start.Add(time.Duration(min) * time.Minute), Slot: text, Entitled: true}
	}
	peer := func(echo string) string { return slot{"office", "app", "cc03", 5, echo}.String() }
	mine := slot{"home", "app", "dd04", 5, "aa01"}.String()
	status := func(code int) read { r := at(2, ""); r.OSStatus = code; return r }

	cases := []struct {
		name  string
		reads []read
		want  result
	}{
		{"pass", []read{at(1, ""), at(2, peer("aa01"))}, result{State: "pass", Seconds: 60, Nonce: "aa01"}},
		{"pass survives a later error", []read{at(2, peer("aa01")), status(-50)}, result{State: "pass", Seconds: 60, Nonce: "aa01"}},
		{"one-way", []read{at(2, peer(""))}, result{State: "one-way"}},
		{"one-way with a stale echo", []read{at(2, peer("bb02"))}, result{State: "one-way", StaleEcho: true}},
		{"stale, old echo", []read{at(-5, peer("bb02")), at(2, peer("bb02"))}, result{State: "stale"}},
		{"stale, unknown echo", []read{at(-5, peer("ffff")), at(2, peer("ffff"))}, result{State: "stale"}},
		{"stale, old value without echo", []read{at(-5, peer("")), at(2, peer(""))}, result{State: "stale"}},
		{"same-mac", []read{at(2, mine)}, result{State: "same-mac"}},
		{"not-arrived", []read{at(1, ""), at(20, "")}, result{State: "not-arrived", Minutes: 29}},
		{"not-arrived, absent Keychain item", []read{status(-25300)}, result{State: "not-arrived", Minutes: 28}},
		{"not-arrived, garbage is no value", []read{at(2, "office|app")}, result{State: "not-arrived", Minutes: 28}},
		{"not-arrived, nothing inside the window", []read{at(-5, peer(""))}, result{State: "not-arrived"}},
		{"not-entitled, no entitlement", []read{{At: now}}, result{State: "not-entitled"}},
		{"not-entitled, -34018", []read{status(-34018)}, result{State: "not-entitled"}},
		{"locked", []read{status(-25308)}, result{State: "locked"}},
		{"error, other status", []read{status(-50)}, result{State: "error"}},
		{"error, synchronize failed", []read{{At: now, Entitled: true, SyncFailed: true}}, result{State: "error"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := verdict(issued, c.reads, "home", start, now); got != c.want {
				t.Errorf("verdict = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestParseSlot(t *testing.T) {
	for _, s := range []slot{{"home", "app", "aa01", 5, ""}, {"office", "daemon", "bb02", 1_800_000_000, "aa01"}} {
		if got, err := parseSlot(s.String()); err != nil || got != s {
			t.Errorf("parseSlot(%q) = %+v, %v", s.String(), got, err)
		}
	}
	for name, text := range map[string]string{
		"empty":       "",
		"bad label":   "laptop|app|aa01|5|",
		"bad mode":    "home|cli|aa01|5|",
		"four fields": "home|app|aa01|5",
		"six fields":  "home|app|aa01|5||",
		"bad nonce":   "home|app|a b|5|",
		"no nonce":    "home|app||5|",
		"bad echo":    "home|app|aa01|5|<x>",
		"bad time":    "home|app|aa01|soon|",
		"over 200":    "home|app|" + strings.Repeat("a", 200) + "|5|",
	} {
		if _, err := parseSlot(text); err == nil {
			t.Errorf("%s: parseSlot accepted %q", name, text)
		}
	}
}

func TestEchoStops(t *testing.T) {
	home := slot{"home", "app", "aa01", 5, ""}
	office := slot{"office", "app", "cc03", 5, ""}
	writes := 0
	for range 5 {
		if next := answer(home, office.String()); next != home {
			home, writes = next, writes+1
		}
		if next := answer(office, home.String()); next != office {
			office, writes = next, writes+1
		}
	}
	if writes != 2 || home.Echo != "cc03" || office.Echo != "aa01" {
		t.Errorf("writes = %d, home %+v, office %+v", writes, home, office)
	}
	for _, text := range []string{"", "junk", slot{"home", "app", "ee05", 5, ""}.String(), slot{"office", "daemon", "ee05", 5, ""}.String()} {
		if next := answer(home, text); next != home {
			t.Errorf("answer changed the slot for %q", text)
		}
	}
}

// fakes points HOME at a scratch folder and replaces launchctl, the executable path and the
// Apple calls, so no test reaches the real Mac. It returns the calls made.
func fakes(t *testing.T, exe string, in info) *[]string {
	t.Setenv("HOME", t.TempDir())
	calls := &[]string{}
	note := func(s ...string) { *calls = append(*calls, strings.Join(s, " ")) }
	oldLaunchctl, oldExe, oldWait, oldInfo := launchctl, executable, pushWait, readInfo
	oldSync, oldKVGet, oldKVSet, oldKCGet, oldKCSet, oldKCDelete := kvSync, kvGet, kvSet, kcGet, kcSet, kcDelete
	t.Cleanup(func() {
		launchctl, executable, pushWait, readInfo = oldLaunchctl, oldExe, oldWait, oldInfo
		kvSync, kvGet, kvSet, kcGet, kcSet, kcDelete = oldSync, oldKVGet, oldKVSet, oldKCGet, oldKCSet, oldKCDelete
	})
	launchctl = func(args ...string) ([]byte, error) { note(append([]string{"launchctl"}, args...)...); return nil, nil }
	executable = func() (string, error) { return exe, nil }
	pushWait = 0
	readInfo = func() info { return in }
	kvSync = func() bool { return true }
	kvGet = func(string) kvValue { return kvValue{} }
	kvSet = func(k, v string) { note("kvSet", k, v) }
	kcGet = func(string) kcValue { return kcValue{OSStatus: errSecItemNotFound} }
	kcSet = func(k, v string) kcValue { note("kcSet", k, v); return kcValue{} }
	kcDelete = func(k string) kcValue { note("kcDelete", k); return kcValue{} }
	return calls
}

var entitled = info{KVStore: keychainGroup, Groups: []string{keychainGroup}}

func TestUnknownCommand(t *testing.T) {
	for _, args := range [][]string{{"kv-set"}, {"status", "soon"}, {"status", "0"}, {"install"}, {"daemon", "x"}} {
		var out, errw strings.Builder
		if code := run(args, &out, &errw); code != 2 || !strings.Contains(errw.String(), "usage:") {
			t.Errorf("run(%q) = %d, %q", args, code, errw.String())
		}
	}
}

func TestInstallRefuses(t *testing.T) {
	for _, c := range []struct {
		label, exe string
		code       int
		want       string
	}{
		{"laptop", "/Applications/Portty Probe.app/Contents/MacOS/portty-probe", 2, "home or office"},
		{"office", "/Volumes/x/Portty Probe.app/Contents/MacOS/portty-probe", 1, "Applications"},
		{"office", "/private/var/folders/x/AppTranslocation/y/d/Portty Probe.app/Contents/MacOS/portty-probe", 1, "Applications"},
	} {
		calls := fakes(t, c.exe, entitled)
		var out, errw strings.Builder
		if code := run([]string{"install", c.label}, &out, &errw); code != c.code || !strings.Contains(errw.String(), c.want) {
			t.Errorf("install %s from %s = %d, %q", c.label, c.exe, code, errw.String())
		}
		if _, err := os.Stat(supportDir()); len(*calls) != 0 || !os.IsNotExist(err) {
			t.Errorf("a refused install did something: %q, %v", *calls, err)
		}
	}
}

func TestInstallTickStatusUninstall(t *testing.T) {
	exe := "/Applications/Portty Probe.app/Contents/MacOS/portty-probe"
	calls := fakes(t, exe, entitled)
	var out, errw strings.Builder
	if code := run([]string{"install", "home"}, &out, &errw); code != 0 {
		t.Fatalf("install = %d, %s", code, errw.String())
	}
	_, job := target()
	domain, _ := target()
	if want := []string{"launchctl bootout " + job, "launchctl bootstrap " + domain + " " + plistPath()}; !slices.Equal(*calls, want) {
		t.Errorf("install ran %q, want %q", *calls, want)
	}
	if to, err := os.Readlink(filepath.Join(supportDir(), "portty-probe")); err != nil || to != exe {
		t.Errorf("symlink = %q, %v", to, err)
	}
	plist, _ := os.ReadFile(plistPath())
	for _, want := range []string{"<string>app.portty.iCloudProbe.daemon</string>", "<string>" + exe + "</string>", "<string>daemon</string>"} {
		if !strings.Contains(string(plist), want) {
			t.Errorf("plist lacks %s", want)
		}
	}

	// Two ticks, then the other Mac answers with this Mac's nonce: only then is it a pass.
	*calls = nil
	p := newProber("daemon")
	start := time.Now().Add(-time.Minute)
	for i := range 2 {
		if err := p.tick("home", start.Add(time.Duration(i)*tickEvery)); err != nil {
			t.Fatal(err)
		}
	}
	if len(*calls) != 2 || !strings.HasPrefix((*calls)[0], "kvSet home.daemon home|daemon|") ||
		!strings.HasPrefix((*calls)[1], "kcSet home.daemon home|daemon|") {
		t.Errorf("an unchanged slot was rewritten, or another one written: %q", *calls)
	}
	out.Reset()
	status(&out, 30, time.Now())
	if !strings.Contains(out.String(), "kv daemon: not-arrived") || !strings.Contains(out.String(), "kc app: no record") {
		t.Errorf("status before an answer:\n%s", out.String())
	}
	kvGet = func(key string) kvValue {
		return kvValue{Value: slot{"office", "daemon", "cc03", 5, p.own["kv"].Nonce}.String()}
	}
	if err := p.tick("home", time.Now()); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	status(&out, 30, time.Now())
	if !strings.Contains(out.String(), "kv daemon: pass") || !strings.Contains(out.String(), "kc daemon: not-arrived") {
		t.Errorf("status after an answer:\n%s", out.String())
	}

	*calls = nil
	if code := run([]string{"uninstall"}, &out, &errw); code != 0 {
		t.Fatalf("uninstall = %d, %s", code, errw.String())
	}
	want := []string{"launchctl bootout " + job, "kvSet home.app ", "kcDelete home.app", "kvSet home.daemon ", "kcDelete home.daemon"}
	if !slices.Equal(*calls, want) {
		t.Errorf("uninstall ran %q, want %q", *calls, want)
	}
	for _, path := range []string{plistPath(), supportDir()} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s is still there", path)
		}
	}
}

func TestNotEntitledWritesNothing(t *testing.T) {
	calls := fakes(t, "", info{})
	if err := os.MkdirAll(supportDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := newProber("app").tick("office", time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 {
		t.Errorf("wrote without an entitlement: %q", *calls)
	}
}
