package keychain

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Both keychains hold items of one app, and an own item that was asked for as a synced one would be
// moved. So each file has one place its queries come from, and that one says which keychain it means.
func TestSynced_Query(t *testing.T) {
	b, err := os.ReadFile("synced_darwin.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	_, rest, _ := strings.Cut(src, "CFMutableDictionaryRef ps_query(")
	body, rest, ok := strings.Cut(rest, "\n}\n")
	for _, line := range []string{
		"CFDictionarySetValue(q, kSecAttrAccessGroup, g);",
		"CFDictionarySetValue(q, kSecAttrSynchronizable, kCFBooleanTrue);",
		"CFDictionarySetValue(q, kSecUseDataProtectionKeychain, kCFBooleanTrue);",
	} {
		if !ok || !strings.Contains(body, line) {
			t.Errorf("ps_query lacks %s", line)
		}
	}
	for _, m := range regexp.MustCompile(`\bq = (\w+)`).FindAllStringSubmatch(rest, -1) {
		if m[1] != "ps_query" {
			t.Errorf("a query comes from %s, want ps_query", m[1])
		}
	}
	calls := regexp.MustCompile(`SecItem(?:CopyMatching|Add|Update|Delete)\((\w+)`).FindAllStringSubmatch(src, -1)
	if len(calls) == 0 {
		t.Error("no SecItem call found")
	}
	for _, m := range calls {
		if m[1] != "q" {
			t.Errorf("%s is called without ps_query's query", m[0])
		}
	}
	if !strings.Contains(rest, "CFDictionarySetValue(q, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlock);") {
		t.Error("a new item isn't readable after the first unlock")
	}
	own, err := os.ReadFile("keychain_darwin.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(own), "kSecAttrSynchronizable") || strings.Contains(src, "pk_") {
		t.Error("the two keychains share code")
	}
	plist, err := os.ReadFile("../../build/entitlements.plist")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plist), "<string>"+syncedGroup+"</string>") {
		t.Errorf("the app isn't signed for %s", syncedGroup)
	}
}

// Two Macs of a test share the synced items and nothing else, and no test reaches iCloud Keychain.
func TestSynced_StandIn(t *testing.T) {
	const account = "c1:password"
	calls := func() map[string]error {
		_, read := ReadSynced(account)
		_, note := NoteSynced(account)
		return map[string]error{"ReadSynced": read, "NoteSynced": note, "WriteSynced": WriteSynced(account, "", []byte("x")), "DeleteSynced": DeleteSynced(account)}
	}
	t.Setenv("PORTTY_TEST_SSH_DIR", t.TempDir())
	t.Setenv("PORTTY_TEST_SYNCED_DIR", "")
	for name, err := range calls() {
		if !errors.Is(err, ErrNoAccess) {
			t.Errorf("without a folder, %s: %v, want ErrNoAccess", name, err)
		}
	}
	for _, dir := range []string{"relative", "/usr", filepath.Join(t.TempDir(), "missing")} {
		t.Setenv("PORTTY_TEST_SYNCED_DIR", dir)
		for name, err := range calls() {
			if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoAccess) {
				t.Errorf("folder %q, %s: %v; want a refusal", dir, name, err)
			}
		}
	}

	shared := t.TempDir()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", shared)
	if err := WriteSynced(account, "me@h\n\nid", []byte("synced")); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(account); !errors.Is(err, ErrNotFound) {
		t.Errorf("the own Keychain has it too: %v", err)
	}
	if err := Write(account, "me@h", []byte("own")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PORTTY_TEST_SSH_DIR", t.TempDir()) // the other Mac
	got, err := ReadSynced(account)
	note, noteErr := NoteSynced(account)
	if string(got) != "synced" || err != nil || note != "me@h\n\nid" || noteErr != nil {
		t.Errorf("the other Mac reads %q, %v, note %q, %v", got, err, note, noteErr)
	}
	for file, want := range map[string]error{"keychain-locked": ErrLocked, "keychain-unusable": ErrUnusable} {
		marker := filepath.Join(shared, file)
		if err := os.WriteFile(marker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		for name, err := range calls() {
			if !errors.Is(err, want) {
				t.Errorf("%s, %s: %v", file, name, err)
			}
		}
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
	if err := DeleteSynced(account); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSynced(account); !errors.Is(err, ErrNotFound) {
		t.Errorf("after DeleteSynced: %v", err)
	}
}
