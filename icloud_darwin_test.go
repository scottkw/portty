package main

import (
	"strings"
	"testing"
)

// No test reads, writes or even wakes this Mac's iCloud.
func TestICloud_BridgeRefusesInTests(t *testing.T) {
	var s iCloudStore
	s.Start(func(int) { t.Error("a notice came") })
	if got := s.Account(); got != nil {
		t.Errorf("Account: %d bytes", len(got))
	}
	if s.HasCopy() {
		t.Error("HasCopy says yes")
	}
	if s.SameAccount([]byte("x")) || s.SameAccount(nil) {
		t.Error("SameAccount says yes")
	}
	if values, odd, err := s.Read(); len(values) != 0 || len(odd) != 0 || err != errNoICloud {
		t.Errorf("Read: %d values, %d odd, %v; want %v", len(values), len(odd), err, errNoICloud)
	}
	if err := s.Write(nil, nil); err != errNoICloud {
		t.Errorf("Write: %v, want %v", err, errNoICloud)
	}
}

// What the bridge would hand to macOS holds only Portty's own keys, because a long key ends the app,
// and only texts.
func TestICloud_ChangeHasOnlyKnownKeys(t *testing.T) {
	good := "c." + strings.Repeat("0a", 16)
	b, err := iCloudChange(map[string]string{good: `{"name":"<ü>"}`}, []string{good})
	if want := `{"set":{"` + good + `":"{\"name\":\"\u003cü\u003e\"}"},"remove":["` + good + `"]}`; err != nil || string(b) != want {
		t.Errorf("%s, %v; want %s", b, err, want)
	}
	for _, kind := range []string{"on.", "rm."} { // turn-on IDs and markers
		if _, err := iCloudChange(map[string]string{kind + good[2:]: "1"}, []string{kind + good[2:]}); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
	for _, key := range []string{"on.", "rm." + good, "", "c.", good + "0", good[:33], "x." + good[2:], strings.ToUpper(good), "c." + strings.Repeat("é", 16), strings.Repeat("k", 2000)} {
		if _, err := iCloudChange(map[string]string{key: "{}"}, nil); err == nil {
			t.Errorf("setting %.40q wasn't refused", key)
		}
		if _, err := iCloudChange(nil, []string{key}); err == nil {
			t.Errorf("removing %.40q wasn't refused", key)
		}
	}
	if _, err := iCloudChange(map[string]string{good: "\xff"}, nil); err == nil {
		t.Error("a value that isn't UTF-8 wasn't refused")
	}
}
