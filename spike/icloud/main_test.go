package main

import (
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
