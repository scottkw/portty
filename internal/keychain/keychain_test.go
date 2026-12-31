package keychain

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestKeychain_FileBased: with keychain-access-groups in the signature, a query
// that names no keychain could look into the other one, and saved sign-ins
// would seem gone. So the one place every query comes from names it.
func TestKeychain_FileBased(t *testing.T) {
	b, err := os.ReadFile("keychain_darwin.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	_, rest, _ := strings.Cut(src, "CFMutableDictionaryRef pk_query(")
	body, rest, ok := strings.Cut(rest, "\n}\n")
	if !ok || !strings.Contains(body, "CFDictionarySetValue(q, kSecUseDataProtectionKeychain, kCFBooleanFalse);") {
		t.Errorf("pk_query does not name the file-based keychain:\n%s", body)
	}
	for _, m := range regexp.MustCompile(`\bq = (\w+)`).FindAllStringSubmatch(rest, -1) {
		if m[1] != "pk_query" {
			t.Errorf("a query comes from %s, want pk_query", m[1])
		}
	}
	calls := regexp.MustCompile(`SecItem(?:CopyMatching|Add|Update|Delete)\((\w+)`).FindAllStringSubmatch(src, -1)
	if len(calls) == 0 {
		t.Error("no SecItem call found")
	}
	for _, m := range calls {
		if m[1] != "q" {
			t.Errorf("%s is called without pk_query's query", m[0])
		}
	}
}

// TestKeychain_TestBinary: no test reaches the developer's Keychain. Without a
// scratch folder every call is an error; with one, items are files there.
func TestKeychain_TestBinary(t *testing.T) {
	const account = "c1:password"
	for _, dir := range []string{"", "relative", "/usr", filepath.Join(t.TempDir(), "missing")} {
		t.Setenv("PORTTY_TEST_SSH_DIR", dir)
		_, readErr := Read(account)
		for name, err := range map[string]error{"Read": readErr, "Write": Write(account, "", []byte("x")), "Delete": Delete(account)} {
			if err == nil || errors.Is(err, ErrNotFound) {
				t.Errorf("folder %q, %s: %v; want a refusal", dir, name, err)
			}
		}
	}

	dir := t.TempDir()
	t.Setenv("PORTTY_TEST_SSH_DIR", dir)
	if _, err := Read(account); !errors.Is(err, ErrNotFound) {
		t.Errorf("Read of nothing: %v", err)
	}
	if err := Delete(account); err != nil {
		t.Errorf("Delete of nothing: %v", err)
	}
	for _, data := range []string{"first", "second"} { // Write adds or replaces
		if err := Write(account, "", []byte(data)); err != nil {
			t.Fatal(err)
		}
		if got, err := Read(account); err != nil || !bytes.Equal(got, []byte(data)) {
			t.Errorf("Read = %q, %v; want %q", got, err, data)
		}
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "keychain-item-*")); len(files) != 1 {
		t.Errorf("item files %v, want one", files)
	}
	// The note is replaced with the data, read without it, and gone with it.
	for _, note := range []string{"me@h", "me@h:2222", ""} {
		if err := Write(account, note, []byte("second")); err != nil {
			t.Fatal(err)
		}
		if got, err := Note(account); err != nil || got != note {
			t.Errorf("Note = %q, %v; want %q", got, err, note)
		}
	}

	for file, want := range map[string]error{"keychain-locked": ErrLocked, "keychain-unusable": ErrUnusable} {
		marker := filepath.Join(dir, file)
		if err := os.WriteFile(marker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		_, readErr := Read(account)
		_, noteErr := Note(account)
		for name, err := range map[string]error{"Read": readErr, "Note": noteErr, "Write": Write(account, "", []byte("third")), "Delete": Delete(account)} {
			if !errors.Is(err, want) {
				t.Errorf("%s, %s: %v, want %v", file, name, err, want)
			}
		}
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := Read(account); err != nil || string(got) != "second" {
		t.Errorf("a refused call changed the item: %q, %v", got, err)
	}
	if err := Delete(account); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(account); !errors.Is(err, ErrNotFound) {
		t.Errorf("Read after Delete: %v", err)
	}
	if _, err := Note(account); !errors.Is(err, ErrNotFound) {
		t.Errorf("Note after Delete: %v", err)
	}
}
