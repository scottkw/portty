package sshconn

// Phase 28 (CONN-01): connections.json. Phase 32 syncs these records, so no
// write may lose anything: a file that can't be read is left alone, fields this
// version doesn't know stay, and a delete leaves a tombstone. Every test uses a
// temp folder.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func catalogIn(t *testing.T, content string) (*Catalog, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "connections.json")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return OpenCatalog(dir), path
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// stored is the file as it is on disk.
func stored(t *testing.T, path string) (top map[string]any, records map[string]map[string]any) {
	t.Helper()
	var f struct {
		Connections map[string]map[string]any `json:"connections"`
	}
	b := read(t, path)
	if err := json.Unmarshal(b, &top); err != nil {
		t.Fatalf("%v in %s", err, b)
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("%v in %s", err, b)
	}
	return top, f.Connections
}

func save(t *testing.T, c *Catalog, conn Connection) string {
	t.Helper()
	if conn.Auth == "" {
		conn.Auth = AuthAuto
	}
	id, err := c.Save(conn, nil)
	if err != nil {
		t.Fatalf("Save(%+v): %v", conn, err)
	}
	return id
}

func list(t *testing.T, c *Catalog, status string) map[string]Entry {
	t.Helper()
	entries, got := c.List()
	if got != status {
		t.Fatalf("status %q, want %q", got, status)
	}
	byID := map[string]Entry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	return byID
}

func TestCatalog_FirstSave(t *testing.T) {
	c, path := catalogIn(t, "")
	if got := list(t, c, CatalogOK); len(got) != 0 {
		t.Errorf("no file: %v", got)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("List made a file: %v", err)
	}
	id := save(t, c, Connection{Name: "Box", Host: "  box  ", Port: " 2222 ", User: " me ", Auth: AuthKey, KeyFile: "~/.ssh/id"})
	if len(id) != 32 {
		t.Errorf("id %q, want 128 bits of hex", id)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v", info.Mode().Perm(), err)
	}
	top, records := stored(t, path)
	if top["schemaVersion"] != 1.0 {
		t.Errorf("schemaVersion %v", top["schemaVersion"])
	}
	want := Connection{ID: id, Name: "Box", Host: "box", Port: "2222", User: "me", Auth: AuthKey, KeyFile: "~/.ssh/id"}
	if got := list(t, c, CatalogOK)[id]; got.Connection != want || len(got.FieldErrors) != 0 {
		t.Errorf("listed %+v %v, want %+v", got.Connection, got.FieldErrors, want)
	}
	if r := records[id]; r["host"] != "box" || r["user"] != "me" || r["deletedAt"] != nil {
		t.Errorf("record %v", r)
	}
	if matches, _ := filepath.Glob(path + ".tmp*"); len(matches) != 0 {
		t.Errorf("temp files left: %v", matches)
	}
}

func TestCatalog_RefusesInvalidAndStoresNoStrayKey(t *testing.T) {
	c, path := catalogIn(t, "")
	if _, err := c.Save(Connection{Host: "-oProxyCommand=x", Auth: AuthAuto}, nil); err == nil {
		t.Error("an invalid connection was saved")
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("a refused save wrote: %v", err)
	}
	// A key path left in the sheet by another choice is not kept.
	id := save(t, c, Connection{Host: "box", Auth: AuthPassword, KeyFile: "-oProxyCommand=x"})
	_, records := stored(t, path)
	if records[id]["keyFile"] != "" {
		t.Errorf("keyFile %v", records[id]["keyFile"])
	}
}

const unknownFields = `{
  "schemaVersion": 1,
  "syncCursor": {"n": 12345678901234567890},
  "connections": {
    "a": {"name": "A", "host": "a.example", "port": 22, "user": "u", "auth": "key", "keyFile": "/k",
          "updatedAt": "2026-01-01T00:00:00.000Z", "color": "red", "tags": ["x", "<y>"]},
    "b": {"host": "b.example", "later": true}
  }
}`

func TestCatalog_UnknownFieldsAndTombstone(t *testing.T) {
	c, path := catalogIn(t, unknownFields)
	save(t, c, Connection{ID: "a", Name: "A2", Host: "a2.example"})
	check := func(step string) map[string]map[string]any {
		t.Helper()
		b := read(t, path)
		if !bytes.Contains(b, []byte("12345678901234567890")) {
			t.Errorf("%s: a big number of the file changed: %s", step, b)
		}
		top, records := stored(t, path)
		if top["syncCursor"] == nil {
			t.Errorf("%s: a top-level field is gone", step)
		}
		a := records["a"]
		tags, _ := a["tags"].([]any)
		if a["color"] != "red" || len(tags) != 2 || tags[1] != "<y>" || records["b"]["later"] != true {
			t.Errorf("%s: unknown fields lost: %v / %v", step, a, records["b"])
		}
		return records
	}
	if a := check("save")["a"]; a["name"] != "A2" || a["host"] != "a2.example" {
		t.Errorf("save: %v", a)
	}

	if err := c.Delete("a"); err != nil {
		t.Fatal(err)
	}
	a := check("delete")["a"]
	for _, gone := range []string{"name", "host", "user", "port", "auth", "keyFile"} {
		if _, ok := a[gone]; ok {
			t.Errorf("the tombstone keeps %s: %v", gone, a)
		}
	}
	if a["updatedAt"] == nil || a["deletedAt"] != a["updatedAt"] {
		t.Errorf("tombstone times: %v", a)
	}
	got := list(t, c, CatalogOK)
	if _, listed := got["a"]; listed || len(got) != 1 {
		t.Errorf("listed %v", got)
	}

	// Again, and of an ID that isn't there: nothing to do, nothing written.
	before := read(t, path)
	for _, id := range []string{"a", "nope"} {
		if err := c.Delete(id); err != nil {
			t.Errorf("Delete(%s): %v", id, err)
		}
	}
	if after := read(t, path); !bytes.Equal(before, after) {
		t.Errorf("a second delete wrote: %s", after)
	}

	// It stays deleted, whoever asks for it to come back.
	stays := func(step string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", step, err, want)
		}
		if after := read(t, path); !bytes.Equal(before, after) {
			t.Errorf("%s wrote: %s", step, after)
		}
	}
	_, err := c.Save(Connection{ID: "a", Host: "back.example", Auth: AuthAuto}, nil)
	stays("save", err, ErrDeleted)
	stays("offer", c.SetOffer("a", OfferKey), ErrNotFound)

	c, path = catalogIn(t, listOf(map[string]string{mid("a"): `{"updatedAt":"2026-01-01T00:00:00Z","deletedAt":"2026-01-01T00:00:00Z"}`}))
	before = read(t, path)
	_, err = c.Merge(map[string][]byte{mid("a"): inCloud(`{"updatedAt":"2027-01-01T00:00:00Z","host":"back.example"}`)}, nil)
	stays("merge", err, nil)
}

// The sheet was open while something else changed the connection.
func TestCatalog_SaveChanged(t *testing.T) {
	c, path := catalogIn(t, unknownFields)
	opened := list(t, c, CatalogOK)["a"].Connection
	mine := opened
	mine.Name = "Mine"

	// Stored again without a change: another time, the same values.
	if err := c.SetOffer("a", opened.Offer); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Save(mine, &opened); err != nil {
		t.Fatalf("the same values with another time: %v", err)
	}
	if got := list(t, c, CatalogOK)["a"].Connection; got != mine {
		t.Errorf("saved %+v, want %+v", got, mine)
	}

	opened = mine
	theirs := opened
	theirs.Host = "theirs.example"
	if _, err := c.Save(theirs, &opened); err != nil {
		t.Fatal(err)
	}
	before := read(t, path)
	mine.User = "me"
	if _, err := c.Save(mine, &opened); !errors.Is(err, ErrChanged) {
		t.Errorf("changed meanwhile: %v", err)
	}
	if after := read(t, path); !bytes.Equal(before, after) {
		t.Errorf("a refused save wrote: %s", after)
	}
	if _, err := c.Save(theirs, &opened); err != nil {
		t.Errorf("what is stored already, the same edit made twice: %v", err)
	}
	_, records := stored(t, path)
	last := records["a"]["updatedAt"].(string)
	if _, err := c.Save(mine, nil); err != nil { // Overwrite
		t.Fatal(err)
	}
	_, records = stored(t, path)
	if got := list(t, c, CatalogOK)["a"].Connection; got != mine || records["a"]["updatedAt"].(string) <= last || records["a"]["color"] != "red" {
		t.Errorf("overwritten: %+v at %v, want %+v after %s", got, records["a"], mine, last)
	}
}

func TestCatalog_SaveDeleted(t *testing.T) {
	c, path := catalogIn(t, unknownFields)
	opened := list(t, c, CatalogOK)["a"].Connection
	if err := c.Delete("a"); err != nil {
		t.Fatal(err)
	}
	before := read(t, path)
	never := opened
	never.ID = "never"
	for name, save := range map[string]func() (string, error){
		"seen":      func() (string, error) { return c.Save(opened, &opened) },
		"overwrite": func() (string, error) { return c.Save(opened, nil) },
		"no record": func() (string, error) { return c.Save(never, &never) },
	} {
		if id, err := save(); !errors.Is(err, ErrDeleted) || id != "" {
			t.Errorf("%s: %q, %v", name, id, err)
		}
		if after := read(t, path); !bytes.Equal(before, after) {
			t.Errorf("%s wrote: %s", name, after)
		}
	}

	again := opened
	again.ID = ""
	id, err := c.Save(again, &opened)
	if err != nil || id == "a" || id == "" {
		t.Fatalf("without the ID: %q, %v", id, err)
	}
	_, records := stored(t, path)
	if records["a"]["deletedAt"] == nil || records["a"]["host"] != nil || records[id]["host"] != "a.example" {
		t.Errorf("records %v", records)
	}
}

func TestCatalog_UpdatedAtOnlyMovesForward(t *testing.T) {
	c, path := catalogIn(t, "")
	now := time.Date(2026, 12, 28, 10, 0, 0, 123456789, time.FixedZone("x", 3600))
	c.Now = func() time.Time { return now }
	id := save(t, c, Connection{Host: "box"})
	var times []time.Time
	note := func() {
		t.Helper()
		_, records := stored(t, path)
		s, _ := records[id]["updatedAt"].(string)
		at, err := time.Parse("2006-01-02T15:04:05.000Z", s)
		if err != nil {
			t.Fatalf("updatedAt %q: %v", s, err)
		}
		if n := len(times); n > 0 && !at.After(times[n-1]) {
			t.Errorf("updatedAt %v is not later than %v", at, times[n-1])
		}
		times = append(times, at)
	}
	note()
	if want := time.Date(2026, 12, 28, 9, 0, 0, 123000000, time.UTC); !times[0].Equal(want) {
		t.Errorf("first updatedAt %v, want %v", times[0], want)
	}
	save(t, c, Connection{ID: id, Host: "box2"}) // the same millisecond
	note()
	now = now.Add(-time.Hour)
	save(t, c, Connection{ID: id, Host: "box3"})
	note()
	if err := c.Delete(id); err != nil {
		t.Fatal(err)
	}
	note()
}

// What is on disk is never replaced when this version can't be sure of it.
func TestCatalog_NeverWritten(t *testing.T) {
	const record = `{"a":{"host":"a.example"}}`
	for name, content := range map[string]string{
		"not JSON":           `{"schemaVersion":1,`,
		"empty":              " ",
		"trailing data":      `{"schemaVersion":1} {}`,
		"array":              `[]`,
		"null":               `null`,
		"no schema":          `{"connections":` + record + `}`,
		"schema text":        `{"schemaVersion":"1"}`,
		"schema null":        `{"schemaVersion":null}`,
		"schema 0":           `{"schemaVersion":0}`,
		"connections array":  `{"schemaVersion":1,"connections":[]}`,
		"connections null":   `{"schemaVersion":1,"connections":null}`,
		"record not object":  `{"schemaVersion":1,"connections":{"a":{"host":"x"},"b":5}}`,
		"record null":        `{"schemaVersion":1,"connections":{"a":null}}`,
		"record without ID":  `{"schemaVersion":1,"connections":{"":{"host":"x"}}}`,
		"one ID twice":       `{"schemaVersion":1,"connections":{"a":{"host":"x"},"a":{"host":"y"}}}`,
		"one field twice":    `{"schemaVersion":1,"connections":{"a":{"host":"x","host":"y"}}}`,
		"nested field twice": `{"schemaVersion":1,"x":[{"k":1,"k":2}]}`,
		"not UTF-8":          "{\"schemaVersion\":1,\"x\":\"\xff\"}",
		"newer":              `{"schemaVersion":2,"connections":` + record + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, path := catalogIn(t, content)
			want := CatalogUnreadable
			if name == "newer" {
				want = CatalogNewer
			}
			got := list(t, c, want)
			if name == "newer" && got["a"].Host != "a.example" {
				t.Errorf("a newer file lists %v", got)
			}
			if _, err := c.Save(Connection{Host: "box", Auth: AuthAuto}, nil); err == nil {
				t.Error("Save wrote")
			}
			if _, err := c.Save(Connection{ID: "a", Host: "box", Auth: AuthAuto}, nil); err == nil {
				t.Error("Save wrote over a record")
			}
			if err := c.Delete("a"); err == nil {
				t.Error("Delete wrote")
			}
			if after := read(t, path); string(after) != content {
				t.Errorf("the file changed: %s", after)
			}
		})
	}
}

func TestCatalog_NoReadPermission(t *testing.T) {
	const content = `{"schemaVersion":1,"connections":{"a":{"host":"a.example"}}}`
	c, path := catalogIn(t, content)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	list(t, c, CatalogUnreadable)
	if _, err := c.Save(Connection{Host: "box", Auth: AuthAuto}, nil); err == nil {
		t.Error("Save wrote")
	}
	if err := c.Delete("a"); err == nil {
		t.Error("Delete wrote")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if after := read(t, path); string(after) != content {
		t.Errorf("the file changed: %s", after)
	}
}

// A link to a file that isn't there (an unmounted volume) is not "no file".
func TestCatalog_DanglingLink(t *testing.T) {
	c, path := catalogIn(t, "")
	target := filepath.Join(t.TempDir(), "gone")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	list(t, c, CatalogUnreadable)
	if _, err := c.Save(Connection{Host: "box", Auth: AuthAuto}, nil); err == nil {
		t.Error("Save wrote")
	}
	if got, err := os.Readlink(path); err != nil || got != target {
		t.Errorf("the link was replaced: %q, %v", got, err)
	}
}

func TestCatalog_NoWritePermission(t *testing.T) {
	c, path := catalogIn(t, "")
	id := save(t, c, Connection{Host: "box"})
	before := read(t, path)
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if _, err := c.Save(Connection{Host: "other", Auth: AuthAuto}, nil); err == nil {
		t.Error("Save succeeded in a read-only folder")
	}
	if err := c.Delete(id); err == nil {
		t.Error("Delete succeeded in a read-only folder")
	}
	if after := read(t, path); !bytes.Equal(before, after) {
		t.Errorf("the old file changed: %s", after)
	}
}

func TestCatalog_TwoWritersKeepEveryRecord(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		c := OpenCatalog(dir)
		go func() {
			defer wg.Done()
			for range 50 {
				if _, err := c.Save(Connection{Host: "box", Auth: AuthAuto}, nil); err != nil {
					t.Errorf("Save: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if got := list(t, OpenCatalog(dir), CatalogOK); len(got) != 100 {
		t.Errorf("%d records, want 100", len(got))
	}
}

func TestCatalog_PortIsANumber(t *testing.T) {
	c, path := catalogIn(t, `{"schemaVersion":1,"connections":{"none":{"host":"a"},"zero":{"host":"b","port":0}}}`)
	id := save(t, c, Connection{Host: "box", Port: "2222"})
	empty := save(t, c, Connection{Host: "box", Port: ""})
	b := string(read(t, path))
	for _, want := range []string{`"port": 2222`, `"port": 0`} {
		if !strings.Contains(b, want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
	got := list(t, c, CatalogOK)
	for name, want := range map[string]string{id: "2222", empty: "", "none": "", "zero": ""} {
		if e := got[name]; e.Port != want || len(e.FieldErrors) != 0 {
			t.Errorf("%s: port %q %v, want %q", name, e.Port, e.FieldErrors, want)
		}
	}
}

func TestCatalog_WrongTypes(t *testing.T) {
	for _, tc := range []struct{ name, fields, field, found string }{
		{"port as text", `"host":"a","port":"22"`, "port", "22"},
		{"port fraction", `"host":"a","port":22.5`, "port", "22.5"},
		{"port null", `"host":"a","port":null`, "port", "null"},
		{"port too big", `"host":"a","port":70000`, "port", "70000"},
		{"port negative", `"host":"a","port":-1`, "port", "-1"},
		{"name number", `"host":"a","name":5`, "name", "5"},
		{"host number", `"host":5`, "host", "5"},
		{"user list", `"host":"a","user":["u"]`, "user", `["u"]`},
		{"auth number", `"host":"a","auth":1`, "auth", "1"},
		{"key object", `"host":"a","keyFile":{}`, "keyFile", "{}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, path := catalogIn(t, `{"schemaVersion":1,"keep":1,"connections":{"bad":{"mine":2,`+tc.fields+`},"good":{"host":"g"}}}`)
			got := list(t, c, CatalogOK)
			bad := got["bad"]
			values := map[string]string{"name": bad.Name, "host": bad.Host, "port": bad.Port, "user": bad.User, "auth": bad.Auth, "keyFile": bad.KeyFile}
			if bad.FieldErrors[tc.field] == "" || len(bad.FieldErrors) != 1 || values[tc.field] != tc.found {
				t.Errorf("bad = %+v %v, want only %s with %q", bad.Connection, bad.FieldErrors, tc.field, tc.found)
			}
			if good := got["good"]; len(good.FieldErrors) != 0 {
				t.Errorf("the record beside it: %v", good.FieldErrors)
			}
			save(t, c, Connection{ID: "good", Host: "g2"})
			if after := list(t, c, CatalogOK)["bad"]; after.FieldErrors[tc.field] == "" {
				t.Errorf("saving another record changed the bad one: %+v", after)
			}

			save(t, c, Connection{ID: "bad", Host: "a", Port: "22"})
			top, records := stored(t, path)
			if records["bad"]["port"] != 22.0 || records["bad"]["mine"] != 2.0 || top["keep"] != 1.0 {
				t.Errorf("after the save: %v %v", records["bad"], top["keep"])
			}
			if after := list(t, c, CatalogOK)["bad"]; len(after.FieldErrors) != 0 {
				t.Errorf("still invalid: %v", after.FieldErrors)
			}
		})
	}
}

// A hand edit is judged by the same rules, and nothing is cut off to make it pass.
func TestCatalog_HandEdited(t *testing.T) {
	c, _ := catalogIn(t, `{"schemaVersion":1,"connections":{
		"option":{"host":"-oProxyCommand=x"},
		"newline":{"host":"box\n"},
		"spaces":{"host":" box ","user":" me "},
		"named":{"host":"h","user":"u","name":" "},
		"gone":{"host":"x","deletedAt":"2026-01-01T00:00:00.000Z"}}}`)
	got := list(t, c, CatalogOK)
	if len(got) != 4 {
		t.Errorf("listed %v", got)
	}
	for _, id := range []string{"option", "newline"} {
		if got[id].FieldErrors["host"] == "" {
			t.Errorf("%s passes: %+v", id, got[id])
		}
	}
	if e := got["spaces"]; e.Host != "box" || e.User != "me" || e.Auth != AuthAuto || len(e.FieldErrors) != 0 {
		t.Errorf("spaces: %+v %v", e.Connection, e.FieldErrors)
	}
	if n := got["named"].DisplayName(); n != "u@h" {
		t.Errorf("display name %q", n)
	}
}

func TestConnection_DisplayName(t *testing.T) {
	for want, c := range map[string]Connection{
		"Office":   {Name: "Office", Host: "h", User: "u"},
		"u@h":      {Host: "h", User: "u"},
		"h.local":  {Host: "h.local"},
		"me@h.lan": {Host: " h.lan ", User: " me "},
	} {
		if got := c.DisplayName(); got != want {
			t.Errorf("%+v: %q, want %q", c, got, want)
		}
	}
}

// Phase 29 (CRED-03): what Portty offers to save is one field of the record.
func TestCatalog_Offer(t *testing.T) {
	c, path := catalogIn(t, unknownFields)
	offers := func() (a string) {
		t.Helper()
		entries, _ := c.List()
		for _, e := range entries {
			if e.ID == "a" {
				if e.FieldErrors["offerToSave"] != "" {
					t.Errorf("the offer makes the record invalid: %v", e.FieldErrors)
				}
				return e.Offer
			}
		}
		t.Fatal("record a is gone")
		return ""
	}
	if got := offers(); got != OfferPasswords {
		t.Errorf("a record without the field offers %q", got)
	}
	_, before := stored(t, path)
	for _, offer := range []string{OfferNever, OfferKey, OfferPasswords} {
		if err := c.SetOffer("a", offer); err != nil {
			t.Fatal(err)
		}
		if got := offers(); got != offer {
			t.Errorf("offer %q, want %q", got, offer)
		}
	}
	_, after := stored(t, path)
	if after["a"]["updatedAt"] == before["a"]["updatedAt"] {
		t.Error("the time of the change is not kept")
	}
	for _, field := range []string{"updatedAt", "offerToSave"} {
		delete(before["a"], field)
		delete(after["a"], field)
	}
	if !reflect.DeepEqual(after, before) {
		t.Errorf("SetOffer changed more: %v, was %v", after, before)
	}

	for _, unknown := range []string{`"everything"`, `7`, `null`} {
		if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"connections":{"a":{"name":"A","host":"a.example","auth":"auto","offerToSave":`+unknown+`}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := offers(); got != OfferNever {
			t.Errorf("%s reads as %q, want never", unknown, got)
		}
	}

	save(t, c, Connection{ID: "a", Name: "A", Host: "a.example", Offer: OfferKey})
	if got := offers(); got != OfferKey {
		t.Errorf("Save kept %q", got)
	}
	if err := c.Delete("a"); err != nil {
		t.Fatal(err)
	}
	if _, records := stored(t, path); records["a"]["offerToSave"] != nil {
		t.Errorf("the tombstone keeps the offer: %v", records["a"])
	}
	if err := c.SetOffer("a", OfferNever); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetOffer on a deleted record: %v", err)
	}
}
