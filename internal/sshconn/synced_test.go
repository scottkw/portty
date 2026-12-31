package sshconn

// Phase 32 (SYNC-03, SYNC-05): what the notes say, and which copy counts.

import (
	"testing"

	"github.com/scottkw/portty/internal/keychain"
	"github.com/scottkw/portty/internal/testutil"
)

// An item of an earlier build has one line or two. A third is never taken for a key file.
func TestNote_ThreeLines(t *testing.T) {
	for note, want := range map[string]itemNote{
		"":                               {},
		"u@h":                            {target: "u@h"},
		"u@h\n/k/id":                     {target: "u@h", keyFile: "/k/id"},
		"u@h\n\nW1":                      {target: "u@h", write: "W1"},
		"u@h\n/k/id\nW1":                 {target: "u@h", keyFile: "/k/id", write: "W1"},
		"u@h\n~/.ssh/id\nW1\npassphrase": {target: "u@h", keyFile: "~/.ssh/id", write: "W1", passphrase: true},
	} {
		if got := parseNote(note); got != want || got.String() != note {
			t.Errorf("%q: %+v, written %q", note, got, got.String())
		}
	}

	testutil.ScratchSSH(t, "")
	path, _ := keyFile(t, "")
	c := Connection{ID: connID, Host: "h", User: "u", Auth: AuthKey, KeyFile: path}
	for _, kind := range savedKinds {
		for note, differs := range map[string]bool{
			"u@h": false, "u@h\n" + path: false, "u@h\n" + path + "\nW1": false, "u@h\n\nW1": false,
			"u@h\n/another/id\nW1": true, "u@other\n\nW1": true,
		} {
			if err := keychain.Write(account(connID, kind), note, []byte("never read")); err != nil {
				t.Fatal(err)
			}
			if got, err := SavedFor(c); err != nil || got.Differs != differs {
				t.Errorf("%s, %q: %+v, %v; want differs %v", kind, note, got, err, differs)
			}
		}
		if err := keychain.Delete(account(connID, kind)); err != nil {
			t.Fatal(err)
		}
	}
}
