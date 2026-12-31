package sshconn

// The saved connections: connections.json (CONN-01). Phase 32 syncs these
// records between Macs, so the format has to outlive this version:
//   - a field this version doesn't know stays where it is, in every write;
//   - a file with a higher schemaVersion, or one that can't be read or isn't
//     valid, is never written;
//   - a deleted record stays as a tombstone, and a tombstone is never removed.
// No password, passphrase or key content is ever a field.

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// What a saved connection signs in with (Connection.Auth).
const (
	AuthAuto     = "auto"
	AuthKey      = "key"
	AuthPassword = "password"
)

// What Portty offers to save for a saved connection (Connection.Offer).
const (
	OfferPasswords = "" // passwords and key passphrases
	OfferKey       = "key"
	OfferNever     = "never"
)

// Connection is what the sheet shows and sends. It is not the record on disk:
// the catalog reads and writes raw fields and keeps the port a number.
type Connection struct {
	ID      string `json:"id"`
	Name    string `json:"name"` // "" = show user@host
	Host    string `json:"host"`
	Port    string `json:"port"` // "" = the config decides
	User    string `json:"user"`
	Auth    string `json:"auth"`
	KeyFile string `json:"keyFile"`     // "/..." or "~/..."
	Offer   string `json:"offerToSave"` // an Offer* value
}

// DisplayName is the name, else user@host or host.
func (c Connection) DisplayName() string {
	if strings.TrimSpace(c.Name) != "" {
		return c.Name
	}
	c = c.trimmed()
	return Target{Host: c.Host, User: c.User}.Server()
}

// FindKey resolves a saved key path against the home folder and reports
// whether a file is there. A missing key stops the connect: ssh would skip it
// and sign in another way.
func FindKey(keyFile string) (path string, ok bool) {
	if rest, found := strings.CutPrefix(keyFile, "~/"); found {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		keyFile = filepath.Join(home, rest)
	}
	fi, err := os.Stat(keyFile)
	return keyFile, err == nil && !fi.IsDir()
}

// Entry is one saved connection with what is wrong with it; one with field
// errors never connects.
type Entry struct {
	Connection
	FieldErrors map[string]string `json:"fieldErrors,omitempty"`
	State       string            `json:"state,omitempty"`  // Marked, Kept or "" (merge.go)
	Unsure      bool              `json:"unsure,omitempty"` // whether this Mac has its own private key for it
	Seen        bool              `json:"seen,omitempty"`   // the user has seen the question about it
}

// How List found the file.
const (
	CatalogOK         = "ok"         // read, or not there yet
	CatalogUnreadable = "unreadable" // can't be read, or isn't valid
	CatalogNewer      = "newer"      // written by a later version: read only
)

const (
	catalogFile   = "connections.json"
	catalogSchema = 1
	// Milliseconds: two quick edits must not look equal to a later merge.
	catalogTime = "2006-01-02T15:04:05.000Z07:00"
)

type record = map[string]json.RawMessage

// Catalog is connections.json in one folder. It keeps nothing in memory.
type Catalog struct {
	path string
	Now  func() time.Time // the clock; only a test sets another one
}

// OpenCatalog names the file in dir; it touches nothing.
func OpenCatalog(dir string) *Catalog {
	return &Catalog{path: filepath.Join(dir, catalogFile), Now: time.Now}
}

// Path is the file's path.
func (c *Catalog) Path() string { return c.path }

// List returns the live records, in no order, and a Catalog* status.
func (c *Catalog) List() (entries []Entry, status string) {
	_, records, status := c.read()
	for id, r := range records {
		if !deleted(r) {
			entries = append(entries, entry(id, r))
		}
	}
	return entries, status
}

// Why Save stores nothing.
var (
	ErrChanged = errors.New("the connection was changed meanwhile")
	ErrDeleted = errors.New("the connection was deleted")
)

// Save stores conn and returns its ID; an empty ID creates a record. seen is the connection as the
// user began to change it: if other values are stored now, the answer is ErrChanged. Without it conn
// goes over whatever is there. A deleted record never comes back: ErrDeleted.
func (c *Catalog) Save(conn Connection, seen *Connection) (id string, err error) {
	if len(Validate(conn)) != 0 {
		return "", errors.New("the connection isn't valid")
	}
	conn = conn.trimmed()
	conn.Offer = knownOffer(conn.Offer)
	if conn.Auth != AuthKey {
		conn.KeyFile = "" // left in the sheet by another choice, and never checked
	}
	port, _ := strconv.Atoi(conn.Port) // Validate: digits, or empty for 0
	if id = conn.ID; id == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		id = hex.EncodeToString(b)
	}
	var refused error
	err = c.change(func(records map[string]record) bool {
		r := records[id]
		switch {
		case r != nil && deleted(r), r == nil && conn.ID != "" && seen != nil:
			refused = ErrDeleted
			return false
		case r == nil:
			r = record{}
			records[id] = r
		case seen != nil:
			if now := entry(id, r).Connection; now != *seen && now != conn {
				refused = ErrChanged
				return false
			}
		}
		r["updatedAt"] = c.stamp(r)
		for field, value := range map[string]any{
			"name": conn.Name, "host": conn.Host, "port": port,
			"user": conn.User, "auth": conn.Auth, "keyFile": conn.KeyFile,
			"offerToSave": conn.Offer,
		} {
			r[field] = raw(value)
		}
		return true
	})
	if err = errors.Join(err, refused); err != nil {
		return "", err
	}
	return id, nil
}

// SetOffer changes only what Portty offers to save for a saved connection.
func (c *Catalog) SetOffer(id, offer string) error {
	found := false
	err := c.change(func(records map[string]record) bool {
		r := records[id]
		if r == nil || deleted(r) {
			return false
		}
		found = true
		r["updatedAt"] = c.stamp(r)
		r["offerToSave"] = raw(knownOffer(offer))
		return true
	})
	if err == nil && !found {
		err = ErrNotFound
	}
	return err
}

// knownOffer reads a value this build doesn't know as never: it then offers
// nothing the user may not want. It never makes a record invalid.
func knownOffer(offer string) string {
	if offer == OfferPasswords || offer == OfferKey {
		return offer
	}
	return OfferNever
}

// Delete turns the record into a tombstone: the ID, the times and unknown
// fields stay, and the server's address does not. A record that is already
// gone is left as it is.
//
// first runs once nothing but the file's replacement is left to do; its error
// leaves the record.
func (c *Catalog) Delete(id string, first ...func() error) error {
	return c.change(func(records map[string]record) bool {
		r := records[id]
		if r == nil || deleted(r) {
			return false
		}
		at := c.stamp(r)
		dropDetails(r)
		delete(r, localField)
		r["updatedAt"], r["deletedAt"] = at, at
		return true
	}, first...)
}

// Keep holds a marked connection on this Mac for good. It is not synced any more.
func (c *Catalog) Keep(id string) error {
	return c.note([]string{id}, func(n *elsewhere) { n.State, n.Unsure = Kept, false })
}

// MarkSeen notes that the user has seen the question about these marked connections.
func (c *Catalog) MarkSeen(ids []string) error {
	return c.note(ids, func(n *elsewhere) { n.Seen = true })
}

// note changes what this Mac notes about those of ids that are marked. Nothing of it is an edit, so
// the time stays.
func (c *Catalog) note(ids []string, edit func(*elsewhere)) error {
	return c.change(func(records map[string]record) (write bool) {
		for _, id := range ids {
			if n, _ := elsewhereOf(records[id]); n.State == Marked {
				edit(&n)
				n.into(records[id])
				write = true
			}
		}
		return write
	})
}

// Deleted returns those of ids that are deleted. A list that can't be used is an error.
func (c *Catalog) Deleted(ids []string) (gone []string, err error) {
	_, records, status := c.read()
	if status != CatalogOK {
		return nil, errUnreadable
	}
	for _, id := range ids {
		if deleted(records[id]) {
			gone = append(gone, id)
		}
	}
	return gone, nil
}

var (
	errUnreadable = errors.New("the saved connections file can't be read or isn't valid, so it was left unchanged")
	errNewer      = errors.New("your connections were saved by a newer Portty")
)

// change reads the file under an exclusive lock, lets edit change the records
// and writes the result. The lock is a sidecar, because the file itself is
// replaced by each write.
func (c *Catalog) change(edit func(map[string]record) bool, first ...func() error) error {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(c.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }() // closing releases the lock
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	top, records, status := c.read()
	switch status {
	case CatalogNewer:
		return errNewer
	case CatalogUnreadable:
		return errUnreadable
	}
	if !edit(records) {
		return nil
	}
	top["connections"] = raw(records)
	b, err := json.MarshalIndent(top, "", "  ")
	if err != nil {
		return err
	}
	return ReplaceFile(c.path, append(b, '\n'), first...)
}

// read returns the whole file: its top-level fields and its records.
func (c *Catalog) read() (top record, records map[string]record, status string) {
	b, err := os.ReadFile(c.path)
	if errors.Is(err, fs.ErrNotExist) {
		// A link whose target is away is not "no file": writing would replace it.
		if _, lerr := os.Lstat(c.path); errors.Is(lerr, fs.ErrNotExist) {
			return record{"schemaVersion": raw(catalogSchema)}, map[string]record{}, CatalogOK
		}
	}
	// A repeated name or a bad byte is read without error and lost by the next write.
	if err != nil || !utf8.Valid(b) || json.Unmarshal(b, &top) != nil || top == nil || repeatsName(b) {
		return nil, nil, CatalogUnreadable
	}
	var version float64
	if json.Unmarshal(top["schemaVersion"], &version) != nil || version < catalogSchema {
		return nil, nil, CatalogUnreadable
	}
	records = map[string]record{}
	if v, ok := top["connections"]; ok {
		if json.Unmarshal(v, &records) != nil || records == nil {
			return nil, nil, CatalogUnreadable
		}
	}
	for id, r := range records {
		if id == "" || r == nil {
			return nil, nil, CatalogUnreadable
		}
	}
	if version > catalogSchema {
		return top, records, CatalogNewer
	}
	return top, records, CatalogOK
}

// repeatsName reports whether an object in the valid JSON b has a name twice.
func repeatsName(b []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber() // a number too large for a float is still valid JSON
	var value func() bool
	value = func() bool {
		t, err := dec.Token()
		if err != nil {
			return true
		}
		switch t {
		case json.Delim('{'):
			seen := map[any]bool{}
			for dec.More() {
				name, err := dec.Token()
				if err != nil || seen[name] {
					return true
				}
				seen[name] = true
				if value() {
					return true
				}
			}
		case json.Delim('['):
			for dec.More() {
				if value() {
					return true
				}
			}
		default:
			return false
		}
		_, err = dec.Token() // the closing bracket
		return err != nil
	}
	return value()
}

// dropDetails leaves of a deleted record what isn't about the server.
func dropDetails(r record) {
	for _, field := range []string{"name", "host", "port", "user", "auth", "keyFile", "offerToSave"} {
		delete(r, field)
	}
}

func deleted(r record) bool {
	v, ok := r["deletedAt"]
	return ok && string(v) != "null"
}

// entry reads the known fields of r one by one, so one wrong type spoils only
// its own record. A field stored with the wrong type keeps the value as found.
func entry(id string, r record) Entry {
	wrong := map[string]bool{}
	text := func(field string) string {
		v, ok := r[field]
		if !ok {
			return ""
		}
		var s string
		if string(v) != "null" && json.Unmarshal(v, &s) == nil {
			return s
		}
		wrong[field] = true
		return string(v)
	}
	conn := Connection{ID: id, Name: text("name"), Host: text("host"), User: text("user"), Auth: text("auth"), KeyFile: text("keyFile")}
	if _, ok := r["auth"]; !ok {
		conn.Auth = AuthAuto
	}
	if v, ok := r["port"]; ok {
		n, err := strconv.Atoi(string(v))
		switch {
		case err == nil && n == 0:
		case err == nil && n >= 1 && n <= 65535:
			conn.Port = strconv.Itoa(n)
		default:
			// "22" in quotes shows as 22; anything else as written.
			if json.Unmarshal(v, &conn.Port) != nil || string(v) == "null" {
				conn.Port = string(v)
			}
			wrong["port"] = true
		}
	}
	if v, ok := r["offerToSave"]; ok {
		var offer string
		if string(v) == "null" || json.Unmarshal(v, &offer) != nil {
			offer = OfferNever
		}
		conn.Offer = knownOffer(offer)
	}
	conn = conn.trimmed()
	errs := Validate(conn)
	for field := range wrong {
		if errs[field] == "" {
			errs[field] = fieldMessage[field]
		}
	}
	note, _ := elsewhereOf(r)
	return Entry{Connection: conn, FieldErrors: errs, State: note.State, Unsure: note.Unsure, Seen: note.Seen}
}

// stamp is the time of this write: now, or just after the record's last one
// when the clock has not moved past it.
func (c *Catalog) stamp(r record) json.RawMessage {
	at := c.Now().UTC().Truncate(time.Millisecond)
	var s string
	if json.Unmarshal(r["updatedAt"], &s) == nil {
		if last, err := time.Parse(time.RFC3339Nano, s); err == nil && !at.After(last) {
			at = last.UTC().Truncate(time.Millisecond).Add(time.Millisecond)
		}
	}
	return raw(at.Format(catalogTime))
}

// raw encodes a value that can't fail to encode.
func raw(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("encode %T: %v", v, err))
	}
	return b
}

// SyncFile brings a file's bytes to the disk itself. Only a test that writes thousands of files, and
// loses nothing in a crash, sets another one.
var SyncFile = (*os.File).Sync

// ReplaceFile writes a 0600 temp file beside path, syncs it and renames it
// over path, so a crash leaves the old file or the new, never half of one. first
// runs before the rename; its error keeps the old file.
func ReplaceFile(path string, b []byte, first ...func() error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op after the rename
	err = tmp.Chmod(0o600)
	if err == nil {
		_, err = tmp.Write(b)
	}
	if err == nil {
		err = SyncFile(tmp)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	for _, f := range first {
		if err == nil {
			err = f()
		}
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
