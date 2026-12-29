package sshconn

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The daemon and the supervisor read a saved connection through one function.
func TestSavedTarget(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "id")
	if err := os.WriteFile(key, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	save := func(c Connection) string {
		t.Helper()
		id, err := OpenCatalog(dir).Save(c)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, catalogFile), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	refused := func(name, id string, want error) {
		t.Helper()
		if got, _, err := SavedTarget(dir, id); !errors.Is(err, want) || got != (Target{}) {
			t.Errorf("%s: %+v, %v; want %v", name, got, err, want)
		}
	}

	refused("no file yet", "nope", ErrNotFound)
	for name, c := range map[string]struct {
		conn Connection
		want Target
		as   string
	}{
		"plain":    {Connection{Host: "box", Auth: AuthAuto}, Target{Host: "box"}, "box"},
		"password": {Connection{Name: "Mine", Host: "h", User: "u", Port: "2222", Auth: AuthPassword}, Target{Host: "h", User: "u", Port: 2222, PasswordOnly: true}, "Mine"},
		"key":      {Connection{Host: "h", User: "u", Auth: AuthKey, KeyFile: key}, Target{Host: "h", User: "u", KeyFile: key}, "u@h"},
	} {
		c.want.ConnectionID = save(c.conn)
		if got, as, err := SavedTarget(dir, c.want.ConnectionID); err != nil || got != c.want || as != c.as {
			t.Errorf("%s: %+v, %q, %v; want %+v, %q", name, got, as, err, c.want, c.as)
		}
	}

	gone := save(Connection{Host: "box", Auth: AuthAuto})
	if err := OpenCatalog(dir).Delete(gone); err != nil {
		t.Fatal(err)
	}
	refused("deleted", gone, ErrNotFound)

	noKey := save(Connection{Host: "h", Auth: AuthKey, KeyFile: filepath.Join(dir, "missing")})
	var missing KeyMissingError
	if _, _, err := SavedTarget(dir, noKey); !errors.As(err, &missing) || missing.KeyFile != filepath.Join(dir, "missing") {
		t.Errorf("key missing: %v (%q)", err, missing.KeyFile)
	}

	write(`{"schemaVersion":1,"connections":{"bad":{"host":"-oProxyCommand=x"}}}`)
	refused("invalid", "bad", ErrInvalidRecord)
	write(`{`)
	refused("unreadable", "bad", ErrCatalogUnreadable)
}
