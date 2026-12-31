package sshconn

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"time"
	"unicode/utf8"
)

const (
	// cloudFormat is the format number of every record in iCloud, in its field "format".
	cloudFormat = 1
	// localField holds what is about this Mac alone. It neither leaves the Mac nor comes in.
	localField = "local"
	// maxRecord bounds one record in iCloud, in bytes. A normal one has a few hundred.
	maxRecord = 4096
)

// Merged is what a merge did here and what iCloud has to get.
type Merged struct {
	Send    map[string][]byte // records by ID: iCloud lacks them or has older ones
	Live    map[string]bool   // IDs of the connections here whose record is in iCloud or in Send
	TooLong int               // connections whose record is too long for iCloud
	Changed []string          // IDs of the connections that are new or different here
	Deleted []string          // IDs of those that are gone here
	Marked  []string          // IDs of those that were deleted elsewhere and stay here, marked
	Arrived bool              // something of iCloud's is in the list now, a deletion of an unknown ID too
	Refused int               // records in iCloud that this Portty can't use
}

// What becomes of a connection here that another Mac deleted while this one has its own private key
// for it (Entry.State): it stays and works, and iCloud gets only its deletion from this Mac.
const (
	Marked = "marked" // until the user chooses
	Kept   = "kept"   // the user wants it on this Mac
)

// elsewhere is what this Mac notes about such a connection, in localField.
type elsewhere struct {
	State    string `json:"state"`
	Unsure   bool   `json:"unsure,omitempty"`
	Seen     bool   `json:"seen,omitempty"`
	Deletion record `json:"deletion"` // as it came
}

const elsewhereField = "elsewhere"

// elsewhereOf is the note in r; a zero one and false without a usable one.
func elsewhereOf(r record) (elsewhere, bool) {
	var local record
	var n elsewhere
	if json.Unmarshal(r[localField], &local) != nil || json.Unmarshal(local[elsewhereField], &n) != nil ||
		n.State != Marked && n.State != Kept || !deleted(n.Deletion) {
		return elsewhere{}, false
	}
	return n, true
}

// into puts the note into r and leaves the other local fields.
func (n elsewhere) into(r record) {
	var local record
	if json.Unmarshal(r[localField], &local) != nil || local == nil {
		local = record{}
	}
	local[elsewhereField] = raw(n)
	r[localField] = raw(local)
}

// shared is what the other Macs may know of r: of a marked or kept connection its deletion.
func shared(r record) record {
	if n, ok := elsewhereOf(r); ok {
		return n.Deletion
	}
	return r
}

// ValidID reports whether id has the form of the IDs that Save makes.
func ValidID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for i := range len(id) {
		if b := id[i]; (b < '0' || b > '9') && (b < 'a' || b > 'f') {
			return false
		}
	}
	return true
}

// Merge takes what iCloud holds, by ID, into the list, and says what iCloud has to get. The rule:
//  1. A deletion on either side wins, whatever the times say.
//  2. Then the later updatedAt wins; none is the oldest.
//  3. At equal times with different content every Mac picks the same record.
//  4. iCloud gets only what it lacks, has older, or has as the loser of rule 3. A difference in
//     content or format alone is never a reason: two Macs would answer each other for ever.
//  5. A deletion by another Mac marks a connection instead, unless keys says that this Mac has no
//     private key of its own for it. Without an answer it waits for the next merge. A connection that
//     is marked or kept counts as deleted in all of this.
//
// So nothing goes from the list because iCloud is empty or lacks it. A record there that isn't valid
// changes nothing here and stays, until this Mac has a later edit or a deletion for it; one of a newer
// Portty stays in any case. A list that can't be used is an error, and nothing is sent.
func (c *Catalog) Merge(cloud map[string][]byte, keys map[string]OwnKey) (Merged, error) {
	m := Merged{Send: map[string][]byte{}, Live: map[string]bool{}}
	err := c.change(func(records map[string]record) bool {
		write := false
		for id, r := range records {
			if _, there := cloud[id]; !there {
				m.send(id, judge(shared(r)))
			}
		}
		for id, b := range cloud {
			theirs, newer := fromCloud(b)
			if newer || !ValidID(id) {
				m.Refused++ // and never written over
				continue
			}
			mine := judge(shared(records[id]))
			if !theirs.ok {
				// A later edit or a deletion made here goes over it.
				late := theirs.at.IsZero() || mine.dead || mine.at.After(theirs.at)
				if !late || !m.send(id, mine) {
					m.Refused++
				}
				continue
			}
			switch mine.against(theirs) {
			case 0:
				m.Live[id] = !mine.dead
			case 1:
				m.send(id, mine)
			case -1:
				if theirs.dead && mine.record != nil && keys[id] != KeyNone {
					if keys[id] != KeyNotAsked {
						write, m.Arrived = true, true
						elsewhere{State: Marked, Unsure: keys[id] == KeyMaybe, Deletion: theirs.record}.into(mine.record)
						m.Marked = append(m.Marked, id)
					}
					continue
				}
				write, m.Arrived = true, true
				if local, ok := mine.record[localField]; ok && !theirs.dead {
					theirs.record[localField] = local
				}
				records[id] = theirs.record
				m.Live[id] = !theirs.dead
				if !theirs.dead {
					m.Changed = append(m.Changed, id)
				} else if mine.record != nil {
					m.Deleted = append(m.Deleted, id)
				}
			}
		}
		return write
	})
	if err != nil {
		return Merged{}, err
	}
	slices.Sort(m.Changed)
	slices.Sort(m.Deleted)
	slices.Sort(m.Marked)
	return m, nil
}

// Incoming are the connections here that a merge with cloud would delete or mark.
func (c *Catalog) Incoming(cloud map[string][]byte) (ids []string) {
	_, records, _ := c.read()
	for id, b := range cloud {
		mine := judge(shared(records[id]))
		if mine.record == nil || mine.dead || !ValidID(id) {
			continue
		}
		if theirs, _ := fromCloud(b); theirs.ok && theirs.dead {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// Held compares by ID alone what iCloud holds with the list, and changes nothing. here are the IDs of
// those the list has, deleted ones too; only counts the others, but for deletions.
func (c *Catalog) Held(cloud map[string][]byte) (here []string, only int) {
	_, records, _ := c.read() // of a list that can't be used, nothing is here
	for id, b := range cloud {
		if !ValidID(id) {
			continue
		}
		if records[id] != nil {
			here = append(here, id)
		} else if theirs, _ := fromCloud(b); !theirs.ok || !theirs.dead {
			only++
		}
	}
	return here, only
}

// send notes v for iCloud, unless the other Macs would refuse it.
func (m *Merged) send(id string, v version) bool {
	if !v.ok || !ValidID(id) {
		return false
	}
	b := toCloud(v.record)
	if len(b) > maxRecord && v.dead {
		// It has to go: without what a newer Portty may have left in it.
		r := record{"deletedAt": v.record["deletedAt"]}
		if at, there := v.record["updatedAt"]; there {
			r["updatedAt"] = at
		}
		b = toCloud(r)
	}
	if len(b) > maxRecord {
		m.TooLong++
		return false
	}
	m.Send[id] = b
	m.Live[id] = !v.dead
	return true
}

// version is one side's record of a connection.
type version struct {
	record record    // nil: this side has none
	at     time.Time // when it was changed; zero when it doesn't say
	dead   bool      // deleted
	ok     bool      // valid: it may be used and sent
}

// judge reads a record. A live one is valid as it is for a save and for a connect.
func judge(r record) version {
	if r == nil {
		return version{}
	}
	v := version{record: r, dead: deleted(r), ok: true}
	if value, there := r["updatedAt"]; there {
		v.at, v.ok = readTime(value)
	}
	if v.dead {
		_, readable := readTime(r["deletedAt"])
		v.ok = v.ok && readable
	} else {
		v.ok = v.ok && len(entry("", r).FieldErrors) == 0
	}
	return v
}

// readTime refuses years after 9998: a write goes past the last time by a millisecond, and the year
// 10000 has no form in this format.
func readTime(value json.RawMessage) (time.Time, bool) {
	var s string
	if json.Unmarshal(value, &s) != nil {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || at.UTC().Year() > 9998 {
		return time.Time{}, false
	}
	return at, true
}

// against compares this Mac's version with a valid one in iCloud: 1 when this one wins, -1 when
// iCloud's does, 0 when there is nothing to do.
func (mine version) against(theirs version) int {
	switch {
	case mine.record == nil:
		return -1
	case mine.dead && theirs.dead:
		return 0
	case mine.dead:
		return 1
	case theirs.dead:
		return -1
	case !mine.at.Equal(theirs.at):
		return mine.at.Compare(theirs.at)
	case !mine.ok:
		return -1 // the other Macs have iCloud's
	}
	return bytes.Compare(fixedForm(mine.record), fixedForm(theirs.record))
}

// fixedForm is the record's content in the one form that every Mac makes of it: names sorted at
// every depth, no spaces, numbers as written, without the fields that aren't content.
func fixedForm(r record) []byte {
	dec := json.NewDecoder(bytes.NewReader(compact(content(r))))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		panic(err) // it was read before
	}
	return compact(v)
}

// fromCloud reads a record as iCloud holds it. Nothing about it is trusted. newer says that a newer
// Portty wrote it, in a format this one doesn't know.
func fromCloud(b []byte) (v version, newer bool) {
	var r record
	if !utf8.Valid(b) || json.Unmarshal(b, &r) != nil || r == nil {
		return version{}, false
	}
	var format float64
	if json.Unmarshal(r["format"], &format) == nil && format > cloudFormat {
		return version{}, true
	}
	v = judge(content(r))
	v.ok = v.ok && format == cloudFormat && len(b) <= maxRecord && !repeatsName(b)
	return v, false
}

// content is a copy of the record with what the Macs share: no field of one Mac alone, no format
// number, and of a deleted connection no detail of its server.
func content(r record) record {
	r = maps.Clone(r)
	delete(r, localField)
	delete(r, "format")
	if deleted(r) {
		dropDetails(r)
	}
	return r
}

// toCloud is a record as iCloud gets it.
func toCloud(r record) []byte {
	r = content(r)
	r["format"] = raw(cloudFormat)
	return compact(r)
}

// compact encodes v without spaces and leaves the texts in it as they are written.
func compact(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err) // a record that was read can be written
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
