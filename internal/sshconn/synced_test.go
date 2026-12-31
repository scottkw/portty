package sshconn

// Phase 32 (SYNC-03, SYNC-05): what the notes say, and which copy counts.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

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

// The table of 32-UI-SPEC.md section 4, "States of one switch", with what goes on around it. iCloud's
// notes name the write W2.
func TestSyncState_Table(t *testing.T) {
	const at = "u@h"
	c := Connection{ID: connID, Host: "h", User: "u", Auth: AuthAuto}
	type notes map[string]string
	for name, x := range map[string]struct {
		own, synced notes
		kind, state string
		used        bool // the one in iCloud Keychain
		pair        bool
	}{
		"own only":                       {notes{"password": at}, nil, "password", StateOff, false, false},
		"turned on here":                 {notes{"password": at + "\n\nW2"}, notes{"password": at + "\n\nW2"}, "password", StateOn, true, false},
		"a password follows":             {notes{"password": at + "\n\nW1"}, notes{"password": at + "\n\nW2"}, "password", StateOn, true, false},
		"not turned on here":             {notes{"password": at}, notes{"password": at + "\n\nW2"}, "password", StateOwn, false, false},
		"from another Mac":               {nil, notes{"password": at + "\n\nW2"}, "password", StateReceived, true, false},
		"no longer there":                {notes{"password": at + "\n\nW1"}, nil, "password", StateGone, false, false},
		"a key only":                     {notes{"key": at + "\n/k"}, nil, "key", StateOff, false, false},
		"a key, turned on here":          {notes{"key": at + "\n/k\nW2"}, notes{"key": at + "\n/k\nW2"}, "key", StateOn, false, false}, // the own one is the same
		"a key, replaced":                {notes{"key": at + "\n/k\nW1"}, notes{"key": at + "\n/k\nW2"}, "key", StateReplaced, false, false},
		"a key, not turned on here":      {notes{"key": at + "\n/k"}, notes{"key": at + "\n/k\nW2"}, "key", StateOwn, false, false},
		"a key from another Mac":         {nil, notes{"key": at + "\n/k\nW2\npassphrase"}, "key", StateReceived, true, true},
		"a key, no longer there":         {notes{"key": at + "\n/k\nW1"}, nil, "key", StateGone, false, false},
		"a pair":                         {notes{"key": at + "\n/k\nW2", "passphrase": at + "\n/k\nW2"}, notes{"key": at + "\n/k\nW2\npassphrase"}, "key", StateOn, false, true},
		"a pair with a new passphrase":   {notes{"key": at + "\n/k\nW2", "passphrase": at + "\n/k"}, notes{"key": at + "\n/k\nW2\npassphrase"}, "key", StateOwn, false, true},
		"a key beside another's phrase":  {notes{"key": at + "\n/k", "passphrase": at + "\n/other"}, nil, "key", StateOff, false, false},
		"a passphrase beside its key":    {notes{"key": at + "\n/k", "passphrase": at + "\n/k"}, nil, "passphrase", "", false, false},
		"a passphrase of a key file":     {notes{"passphrase": at + "\n/k\nW1"}, notes{"passphrase": at + "\n/k\nW2"}, "passphrase", StateOn, true, false},
		"a passphrase beside an own key": {notes{"key": at + "\n/k"}, notes{"passphrase": at + "\n/k\nW2"}, "passphrase", "", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			testutil.ScratchSSH(t, "")
			t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
			for kind, note := range x.own {
				if err := keychain.Write(account(connID, kind), note, []byte("never read")); err != nil {
					t.Fatal(err)
				}
			}
			for kind, note := range x.synced {
				if err := keychain.WriteSynced(account(connID, kind), note, []byte("never read")); err != nil {
					t.Fatal(err)
				}
			}
			all, err := SyncState(c)
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range all {
				if k.Kind != x.kind {
					continue
				}
				_, own := x.own[x.kind]
				_, synced := x.synced[x.kind]
				if k.State != x.state || k.fromICloud() != x.used || k.Passphrase != x.pair || k.Own != own || k.Synced != synced || k.Differs {
					t.Errorf("%+v, from iCloud %v; want %s, %v", k, k.fromICloud(), x.state, x.used)
				}
				return
			}
			t.Errorf("nothing about %s: %+v", x.kind, all)
		})
	}

	// A side that doesn't answer is an error, never "nothing there"; a build without access has nothing.
	dir, shared := testutil.ScratchSSH(t, ""), t.TempDir()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", shared)
	for _, side := range []string{dir, shared} {
		marker := filepath.Join(side, "keychain-locked")
		if err := os.WriteFile(marker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if all, err := SyncState(c); !errors.Is(err, keychain.ErrLocked) {
			t.Errorf("locked: %+v, %v", all, err)
		}
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PORTTY_TEST_SYNCED_DIR", "")
	if all, err := SyncState(c); err != nil || len(all) != 0 {
		t.Errorf("no access: %+v, %v", all, err)
	}
}

// aMac makes this process one of the user's Macs: a home folder, a Keychain and a list of its own. srv is
// "box" there. The home folder is short, because ssh names a key by 100 bytes of its path.
func aMac(t *testing.T, srv *testutil.SSHD, home string) (path string) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.Mkdir(filepath.Join(dir, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	scratch := testutil.ScratchSSH(t, srv.Alias("box"))
	if err := os.WriteFile(filepath.Join(scratch, "known_hosts"), []byte(srv.KnownHostsLine(srv.HostKey)), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// own saves an own item as a sign-in to srv would have.
func own(t *testing.T, srv *testutil.SSHD, kind, keyFile string, pub ssh.PublicKey, secret []byte) {
	t.Helper()
	b := binding{User: "tester", Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), KeyFile: keyFile}
	if kind == SecretKey {
		b.Fingerprint = ssh.FingerprintSHA256(pub)
	} else {
		b.KeyFile = keyName(keyFile)
	}
	data, err := json.Marshal(savedItem{Version: itemVersion, Binding: b, Secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	if err := keychain.Write(account(connID, kind), itemNote{target: "box", keyFile: b.KeyFile}.String(), data); err != nil {
		t.Fatal(err)
	}
}

// items is every item of this Mac and of iCloud Keychain.
func items(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	for _, dir := range []string{os.Getenv(testDirEnv), os.Getenv("PORTTY_TEST_SYNCED_DIR")} {
		files, err := filepath.Glob(filepath.Join(dir, "keychain-[in]*-*"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			all.WriteString(filepath.Base(f) + "\n" + string(readFile(t, f)) + "\n")
		}
	}
	return all.String()
}

func turnOn(t *testing.T, kind, action, seen, want string) (write string) {
	t.Helper()
	got, write, err := TurnSyncOn(connID, kind, action, seen)
	if got != want {
		t.Fatalf("%s %s: %s, %v; want %s", kind, action, got, err, want)
	}
	return write
}

func stateOf(t *testing.T, kind string) KindState {
	t.Helper()
	all, err := SyncState(connNow(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range all {
		if k.Kind == kind {
			return k
		}
	}
	return KindState{}
}

func connNow(t *testing.T) Connection {
	t.Helper()
	dir, err := catalogDir()
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := OpenCatalog(dir).List()
	for _, e := range entries {
		if e.ID == connID {
			return e.Connection
		}
	}
	t.Fatal("no connection")
	return Connection{}
}

// syncedKey is what iCloud Keychain holds of the private key.
func syncedKey(t *testing.T) (item savedItem) {
	t.Helper()
	data, err := keychain.ReadSynced(account(connID, SecretKey))
	if errors.Is(err, keychain.ErrNotFound) {
		return item
	}
	if err != nil || json.Unmarshal(data, &item) != nil {
		t.Fatalf("iCloud's key: %v", err)
	}
	return item
}

// A key and its passphrase are one item in iCloud Keychain, so no Mac gets half of them. Every step of
// turning the switch on fails once, and then the Keychain stops answering for good from there.
func TestSyncKey_OneItem(t *testing.T) {
	isolate(t)
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	path, pub := keyFile(t, keyPassphrase)
	srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
	aMac(t, srv, "a-")
	keyRecord(t, OfferKey, path)
	original := readFile(t, path)
	reset := func() {
		t.Helper()
		if err := keychain.DeleteSynced(account(connID, SecretKey)); err != nil {
			t.Fatal(err)
		}
		own(t, srv, SecretKey, path, pub, original)
		own(t, srv, SecretPassphrase, path, nil, []byte(keyPassphrase))
	}
	reset()
	before := items(t)
	t.Cleanup(func() { keychain.OnTestChange = nil })

	const steps = 3 // iCloud's item, the own key, the own passphrase
	for step := range steps {
		for name, fail := range map[string]func(n int, data []byte) ([]byte, error){
			"fails once": func(n int, data []byte) ([]byte, error) {
				if n == step {
					return nil, keychain.ErrLocked
				}
				return data, nil
			},
			"is lost": func(n int, data []byte) ([]byte, error) {
				if n == step {
					return nil, nil
				}
				return data, nil
			},
			"stops for good": func(n int, data []byte) ([]byte, error) {
				if n >= step {
					return nil, keychain.ErrLocked
				}
				return data, nil
			},
		} {
			n := 0
			keychain.OnTestChange = func(_ bool, _ string, data []byte) ([]byte, error) {
				n++
				return fail(n-1, data)
			}
			outcome, _, _ := TurnSyncOn(connID, SecretKey, SyncOn, "")
			keychain.OnTestChange = nil
			if outcome == SyncOK || n <= step {
				t.Errorf("step %d %s: %s after %d changes", step, name, outcome, n)
			}
			if name != "stops for good" {
				if items(t) != before {
					t.Errorf("step %d %s: the Keychains aren't as before", step, name)
				}
				continue
			}
			there := syncedKey(t)
			if keySecret(t, SecretKey) != string(original) || keySecret(t, SecretPassphrase) != keyPassphrase ||
				there.Secret != nil && string(there.Passphrase) != keyPassphrase || stateOf(t, SecretKey).State == StateOn {
				t.Errorf("step %d %s: half a pair, state %s", step, name, stateOf(t, SecretKey).State)
			}
			reset()
		}
	}

	turnOn(t, SecretKey, SyncOn, "", SyncOK)
	there := syncedKey(t)
	if string(there.Secret) != string(original) || string(there.Passphrase) != keyPassphrase {
		t.Error("the item doesn't hold both")
	}
	if _, err := keychain.NoteSynced(account(connID, SecretPassphrase)); !errors.Is(err, keychain.ErrNotFound) {
		t.Errorf("the passphrase has an item of its own: %v", err)
	}
	if k := stateOf(t, SecretKey); k.State != StateOn || !k.Passphrase || k.Write == "" {
		t.Errorf("then: %+v", k)
	}
	if k := stateOf(t, SecretPassphrase); k.State != "" || !k.Own {
		t.Errorf("the passphrase: %+v", k)
	}
	turnOn(t, SecretPassphrase, SyncOn, "", SyncFailed) // it has no switch of its own
}

// The other Mac never had the key's file, and its home folder has another name.
func TestSyncKey_OtherMac(t *testing.T) {
	for name, passphrase := range map[string]string{"open key": "", "locked key": keyPassphrase} {
		t.Run(name, func(t *testing.T) {
			tmp := isolate(t)
			t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
			made, pub := keyFile(t, passphrase)
			original := readFile(t, made)
			srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
			path := filepath.Join(aMac(t, srv, "first-"), ".ssh", "id")
			if err := os.Rename(made, path); err != nil {
				t.Fatal(err)
			}
			keyRecord(t, OfferKey, "~/.ssh/id")
			own(t, srv, SecretKey, path, pub, original)
			if passphrase != "" {
				own(t, srv, SecretPassphrase, path, nil, []byte(passphrase))
			}
			turnOn(t, SecretKey, SyncOn, "", SyncOK)
			note, err := keychain.NoteSynced(account(connID, SecretKey))
			if err != nil || !strings.HasPrefix(note, "box\n~/.ssh/id\n") {
				t.Errorf("iCloud's note: %q, %v", note, err)
			}

			home := aMac(t, srv, "second-mac-")
			tabs := keyRecord(t, OfferKey, "~/.ssh/id")
			if k := stateOf(t, SecretKey); k.State != StateReceived || k.Differs || k.Passphrase != (passphrase != "") {
				t.Errorf("on the other Mac: %+v", k)
			}
			s := tabs.open()
			tabs.up(s)
			// The key is in memory only: nothing below the home folder and the tab's own folder holds it.
			for _, root := range []string{home, tmp} {
				err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
					if err == nil && d.Type().IsRegular() && !strings.HasPrefix(d.Name(), "keychain-item-") && bytes.Contains(readFile(t, file), []byte("PRIVATE KEY")) {
						t.Errorf("%s holds a private key", file)
					}
					return err
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			tabs.finish(s, nil, nil)
			s.shows(wantUsingKey, 1)
			s.shows(passphrasePrompt, 0)
			if keySecret(t, SecretKey)+keySecret(t, SecretPassphrase) != "" {
				t.Error("it made itself an own copy")
			}
		})
	}
}

// Another Mac's key never takes the place of this Mac's own one (T-32-33).
func TestSyncKey_OwnKeyWins(t *testing.T) {
	isolate(t)
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	path, pub := keyFile(t, keyPassphrase)
	otherPath, otherPub := keyFile(t, "another one")
	srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub, otherPub})
	aMac(t, srv, "other-")
	keyRecord(t, OfferKey, path)
	own(t, srv, SecretKey, path, otherPub, readFile(t, otherPath)) // the other Mac's, for the same path
	own(t, srv, SecretPassphrase, path, nil, []byte("another one"))
	turnOn(t, SecretKey, SyncOn, "", SyncOK)

	aMac(t, srv, "mine-")
	tabs := keyRecord(t, OfferKey, path)
	original := readFile(t, path)
	signsInWithOwn := func(state string) {
		t.Helper()
		if k := stateOf(t, SecretKey); k.State != state {
			t.Errorf("%+v, want %s", k, state)
		}
		srv.Reset()
		before := items(t)
		s := tabs.open()
		tabs.finish(s, nil, nil)
		s.shows(wantUsingKey, 1)
		for _, k := range srv.OfferedKeys() {
			if ssh.FingerprintSHA256(k) == ssh.FingerprintSHA256(otherPub) {
				t.Errorf("%s: the other Mac's key was offered", state)
			}
		}
		if items(t) != before {
			t.Errorf("%s: the sign-in changed a Keychain", state)
		}
	}
	own(t, srv, SecretKey, path, pub, original)
	own(t, srv, SecretPassphrase, path, nil, []byte(keyPassphrase))
	signsInWithOwn(StateOwn)
	// Turned on here once, and replaced by the other Mac since.
	for _, kind := range []string{SecretKey, SecretPassphrase} {
		data, err := keychain.Read(account(connID, kind))
		if err != nil {
			t.Fatal(err)
		}
		if err := keychain.Write(account(connID, kind), itemNote{"box", path, "an older write", false}.String(), data); err != nil {
			t.Fatal(err)
		}
	}
	signsInWithOwn(StateReplaced)

	// A passphrase alone in iCloud Keychain is of no use to an own key that lost its own.
	if err := keychain.Delete(account(connID, SecretPassphrase)); err != nil {
		t.Fatal(err)
	}
	alone, err := json.Marshal(savedItem{Version: itemVersion, Write: "W", Secret: []byte(keyPassphrase),
		Binding: binding{User: "tester", Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), KeyFile: keyName(path)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := keychain.WriteSynced(account(connID, SecretPassphrase), "box\n"+path+"\nW", alone); err != nil {
		t.Fatal(err)
	}
	if k := stateOf(t, SecretPassphrase); k.State != "" || !k.Synced {
		t.Errorf("the passphrase alone: %+v", k)
	}
	s := tabs.open()
	s.expect(wantUnusable)
	s.expect(passphrasePrompt)
	s.shows(wantUsingPassphrase, 0)
	s.send(keyPassphrase + "\r")
	s.signedIn()
	if keySecret(t, SecretKey) != string(original) {
		t.Error("the own key is another one")
	}
}

// The passphrase of a key file that both Macs have, each below its own home folder.
func TestSyncKey_KeyFilePassphrase(t *testing.T) {
	for name, c := range map[string]struct {
		file string
		fits bool
	}{
		"short path": {".ssh/id", true},
		// ssh names only the first 100 bytes, so two homes can't be compared any more.
		"over 100 bytes": {".ssh/" + strings.Repeat("k", 120), false},
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
			made, pub := keyFile(t, keyPassphrase)
			original := readFile(t, made)
			srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
			mac := func(home string) keyTab {
				t.Helper()
				if err := os.WriteFile(filepath.Join(aMac(t, srv, home), c.file), original, 0o600); err != nil {
					t.Fatal(err)
				}
				return keyRecord(t, "", "~/"+c.file)
			}
			tabs := mac("first-")
			own(t, srv, SecretPassphrase, filepath.Join(os.Getenv("HOME"), c.file), nil, []byte(keyPassphrase))
			turnOn(t, SecretPassphrase, SyncOn, "", SyncOK)
			usesIt := func() {
				t.Helper()
				s := tabs.open()
				tabs.finish(s, nil, nil)
				s.shows(wantUsingPassphrase, 1)
				s.shows(passphrasePrompt, 0)
			}
			usesIt()
			if err := keychain.Delete(account(connID, SecretPassphrase)); err != nil { // as on a Mac with a home folder of the same name
				t.Fatal(err)
			}
			usesIt()

			tabs = mac("second-mac-")
			if k := stateOf(t, SecretPassphrase); k.State != StateReceived || k.Differs == c.fits {
				t.Errorf("on the other Mac: %+v", k)
			}
			if !c.fits {
				s := tabs.open()
				s.expect(passphrasePrompt)
				s.shows(wantUsingPassphrase, 0)
				s.send(keyPassphrase + "\r")
				s.signedIn()
				return
			}
			usesIt()

			// A key that is saved here takes the passphrase along: beside an own key iCloud's isn't used.
			tabs = keyRecord(t, OfferKey, "~/"+c.file)
			s := tabs.open()
			tabs.up(s)
			if got := tabs.save(); got != OutcomeSaved {
				t.Fatalf("outcome %q", got)
			}
			s.send("exit 0\r")
			s.exit()
			if keySecret(t, SecretPassphrase) != keyPassphrase || keySecret(t, SecretKey) != string(original) {
				t.Error("the own pair isn't whole")
			}
			s = tabs.open()
			tabs.finish(s, nil, nil)
			s.shows(wantUsingKey, 1)
		})
	}
}

// The question about two different keys: each answer replaces a whole pair, or nothing.
func TestSyncKey_Differs(t *testing.T) {
	isolate(t)
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	type pair struct {
		phrase string
		path   string
		pub    ssh.PublicKey
	}
	var pairs [2][2]pair // this Mac's and iCloud's, each without and with a passphrase
	var pubs []ssh.PublicKey
	for side := range pairs {
		for i, phrase := range []string{"", "phrase of " + strconv.Itoa(side)} {
			path, pub := keyFile(t, phrase)
			pairs[side][i] = pair{phrase, path, pub}
			pubs = append(pubs, pub)
		}
	}
	srv, _ := keyBox(t, testutil.SSHDOptions{}, pubs)
	const file = "~/.ssh/id"
	put := func(home string, p pair) {
		t.Helper()
		path := filepath.Join(aMac(t, srv, home), ".ssh", "id")
		own(t, srv, SecretKey, path, p.pub, readFile(t, p.path))
		if p.phrase != "" {
			own(t, srv, SecretPassphrase, path, nil, []byte(p.phrase))
		}
	}
	t.Cleanup(func() { keychain.OnTestChange = nil })
	for _, mine := range pairs[0] {
		for _, theirs := range pairs[1] {
			for action, kept := range map[string]pair{SyncOnThisMac: mine, SyncOnICloud: theirs} {
				t.Run(action+", "+mine.phrase+", "+theirs.phrase, func(t *testing.T) {
					if err := keychain.DeleteSynced(account(connID, SecretKey)); err != nil {
						t.Fatal(err)
					}
					put("other-", theirs)
					turnOn(t, SecretKey, SyncOn, "", SyncOK)
					put("mine-", mine)
					tabs := keyRecord(t, OfferKey, file)
					before := items(t)
					seen := turnOn(t, SecretKey, SyncOn, "", SyncDiffers)
					if seen == "" || seen != stateOf(t, SecretKey).Write || items(t) != before {
						t.Fatal("the question changed something, or is about another write")
					}
					outcome, step := "", 0
					for ; outcome != SyncOK && step < 6; step++ {
						n := 0
						keychain.OnTestChange = func(_ bool, _ string, data []byte) ([]byte, error) {
							n++
							if n == step+1 {
								return nil, keychain.ErrLocked
							}
							return data, nil
						}
						outcome, _, _ = TurnSyncOn(connID, SecretKey, action, seen)
						keychain.OnTestChange = nil
						if outcome != SyncOK && items(t) != before {
							t.Errorf("a failure in step %d: the Keychains aren't as before", step)
						}
					}
					if want := map[bool]int{true: 2, false: 1}[action == SyncOnThisMac]; outcome != SyncOK || step <= want {
						t.Fatalf("%s after %d tries", outcome, step)
					}
					there, original := syncedKey(t), string(readFile(t, kept.path))
					if keySecret(t, SecretKey) != original || keySecret(t, SecretPassphrase) != kept.phrase ||
						string(there.Secret) != original || string(there.Passphrase) != kept.phrase {
						t.Error("both sides don't have the pair that was picked")
					}
					if k := stateOf(t, SecretKey); k.State != StateOn || k.Differs || k.Passphrase != (kept.phrase != "") {
						t.Errorf("then: %+v", k)
					}
					s := tabs.open()
					tabs.finish(s, nil, nil)
					s.shows(wantUsingKey, 1)
				})
			}
		}
	}
}

// The passphrase of a key file follows as a password does: once it opened the key.
func TestSyncKey_PassphraseFollows(t *testing.T) {
	isolate(t)
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	path, pub := keyFile(t, keyPassphrase)
	srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
	aMac(t, srv, "p-")
	tabs := keyRecord(t, "", path)
	// put is what the other Mac had when it wrote secret, and this Mac's older copy.
	put := func(older, secret string) {
		t.Helper()
		if err := keychain.DeleteSynced(account(connID, SecretPassphrase)); err != nil {
			t.Fatal(err)
		}
		own(t, srv, SecretPassphrase, path, nil, []byte(older))
		turnOn(t, SecretPassphrase, SyncOn, "", SyncOK)
		data, err := json.Marshal(savedItem{Version: itemVersion, Write: "W2", Secret: []byte(secret),
			Binding: binding{User: "tester", Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), KeyFile: keyName(path)}})
		if err != nil {
			t.Fatal(err)
		}
		if err := keychain.WriteSynced(account(connID, SecretPassphrase), "box\n"+path+"\nW2", data); err != nil {
			t.Fatal(err)
		}
	}
	put("an older one", keyPassphrase)
	s := tabs.open()
	tabs.finish(s, nil, nil)
	s.shows(wantUsingPassphrase, 1)
	if got := keySecret(t, SecretPassphrase); got != keyPassphrase {
		t.Errorf("the own copy didn't follow: %q", got)
	}
	if k := stateOf(t, SecretPassphrase); k.State != StateOn || k.Differs {
		t.Errorf("then: %+v", k)
	}

	put("an older one", "a wrong one")
	s = tabs.open()
	s.expect(passphrasePrompt)
	s.send(keyPassphrase + "\r")
	tabs.up(s)
	s.send("exit 0\r")
	s.exit()
	if got := keySecret(t, SecretPassphrase); got != "an older one" {
		t.Errorf("the own copy followed one that doesn't open the key: %q", got)
	}
}

// Off takes a key and its passphrase together, on the Mac that has its own and on one that only received them.
// Every step fails once, and then the Keychain stops answering for good from there.
func TestSyncOff_Key(t *testing.T) {
	isolate(t)
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	path, pub := keyFile(t, keyPassphrase)
	original := string(readFile(t, path))
	srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
	aMac(t, srv, "k-")
	tabs := keyRecord(t, OfferKey, path)
	t.Cleanup(func() { keychain.OnTestChange = nil })
	for _, mine := range []bool{true, false} {
		for _, action := range []string{SyncOffHere, SyncOffForAll} {
			t.Run(action+", own "+strconv.FormatBool(mine), func(t *testing.T) {
				reset := func() (before, write string) {
					t.Helper()
					if err := keychain.DeleteSynced(account(connID, SecretKey)); err != nil {
						t.Fatal(err)
					}
					own(t, srv, SecretKey, path, pub, []byte(original))
					own(t, srv, SecretPassphrase, path, nil, []byte(keyPassphrase))
					turnOn(t, SecretKey, SyncOn, "", SyncOK)
					if !mine {
						if err := RemoveSaved(connID); err != nil {
							t.Fatal(err)
						}
					}
					return items(t), stateOf(t, SecretKey).Write
				}
				steps := map[string]int{SyncOffHere: 2, SyncOffForAll: 3}[action] // the own two, then iCloud's
				for step := range steps {
					for name, fail := range map[string]func(n int, data []byte) ([]byte, error){
						"fails once": func(n int, data []byte) ([]byte, error) {
							if n == step {
								return nil, keychain.ErrLocked
							}
							return data, nil
						},
						"stops for good": func(n int, data []byte) ([]byte, error) {
							if n >= step {
								return nil, keychain.ErrLocked
							}
							return data, nil
						},
					} {
						before, write := reset()
						n := 0
						keychain.OnTestChange = func(_ bool, _ string, data []byte) ([]byte, error) {
							n++
							return fail(n-1, data)
						}
						outcome, _ := TurnSyncOff(connID, SecretKey, action, write)
						keychain.OnTestChange = nil
						want := SyncLocked
						if step == 2 {
							want = SyncStill
						}
						if outcome != want || n <= step {
							t.Errorf("step %d %s: %s after %d changes, want %s", step, name, outcome, n, want)
						}
						there := syncedKey(t)
						if string(there.Secret) != original || string(there.Passphrase) != keyPassphrase {
							t.Errorf("step %d %s: iCloud's isn't whole", step, name)
						}
						key, phrase := keySecret(t, SecretKey), keySecret(t, SecretPassphrase)
						switch {
						case step < 2 && name == "fails once":
							if items(t) != before {
								t.Errorf("step %d %s: the Keychains aren't as before", step, name)
							}
						case mine || step == 2:
							if key != original || phrase != keyPassphrase {
								t.Errorf("step %d %s: the own pair isn't whole", step, name)
							}
						case key != "": // a passphrase alone does no harm: iCloud's key is still the one that counts
							t.Errorf("step %d %s: a key without its passphrase", step, name)
						}
					}
				}

				_, write := reset()
				if outcome, err := TurnSyncOff(connID, SecretKey, action, write); outcome != SyncOK {
					t.Fatalf("%s, %v", outcome, err)
				}
				want := map[string]string{SyncOffHere: StateOwn, SyncOffForAll: StateOff}[action]
				if k := stateOf(t, SecretKey); k.State != want || !k.Passphrase {
					t.Errorf("then: %+v, want %s", k, want)
				}
				if (syncedKey(t).Secret == nil) != (action == SyncOffForAll) {
					t.Error("iCloud's side is the wrong one")
				}
				if keySecret(t, SecretKey) != original || keySecret(t, SecretPassphrase) != keyPassphrase {
					t.Error("the own pair isn't whole")
				}
				s := tabs.open()
				tabs.finish(s, nil, nil)
				s.shows(wantUsingKey, 1)
				s.shows(passphrasePrompt, 0)
			})
		}
	}
}

// A sign-in that began with iCloud's password and got in after the switch was turned off: this Mac's own one stays.
func TestSyncOff_DuringSignIn(t *testing.T) {
	testutil.ScratchSSH(t, "")
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	mine, theirs := savedItem{Version: itemVersion, Secret: []byte("mine")}, savedItem{Version: itemVersion, Secret: []byte("theirs"), Write: "W2"}
	data, err := json.Marshal(mine)
	if err != nil {
		t.Fatal(err)
	}
	for _, write := range []string{"", "W1"} { // off, and still on
		if err := keychain.Write(account(connID, SecretPassword), itemNote{target: "box", write: write}.String(), data); err != nil {
			t.Fatal(err)
		}
		before := items(t)
		s := &signIn{id: connID, note: "box", saved: map[string]*savedRead{SecretPassword: {own: mine, item: theirs}}}
		s.follow(SecretPassword, theirs)
		if on := write != ""; (items(t) != before) != on {
			t.Errorf("turned on %v: the own copy followed: %v", on, !on)
		}
	}
}

// The switch is turned off in the background service right before the sign-in's process writes: only the note of
// the own item is another one then, and it must not be written over.
func TestSyncOff_BeforeTheWrite(t *testing.T) {
	testutil.ScratchSSH(t, "")
	own := place{false, account(connID, SecretPassword)}
	on, off := itemNote{target: "box", write: "W1"}.String(), itemNote{target: "box"}.String()
	put := func() error { // what follow writes, once it has seen the switch on
		r := &rewrite{noted: on}
		defer r.undo()
		return r.put(own, []byte("mine"), itemNote{target: "box", write: "W2"}.String(), []byte("theirs"))
	}
	for note, want := range map[string]error{on: nil, off: errMeanwhile} {
		if err := keychain.Write(own.account, note, []byte("mine")); err != nil {
			t.Fatal(err)
		}
		before := items(t)
		if err := put(); !errors.Is(err, want) || items(t) != before { // undo takes a write back
			t.Errorf("noted %q: %v, want %v; the item is as before: %v", note, err, want, items(t) == before)
		}
	}
}
