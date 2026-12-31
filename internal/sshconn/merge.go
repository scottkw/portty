package sshconn

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
)

const (
	// cloudFormat is the format number of every record in iCloud, in its field "format".
	cloudFormat = 1
	// localField holds what is about this Mac alone. It neither leaves the Mac nor comes in.
	localField = "local"
)

// Merged is what a merge did here and what iCloud has to get.
type Merged struct {
	Send    map[string][]byte // records by ID: iCloud lacks them or has older ones
	Changed []string          // IDs of the connections that are new or different here
	Deleted []string          // IDs of those that are gone here
	Refused int               // records in iCloud that this Portty can't use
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

// Merge takes what iCloud holds, by ID, into the list, and says what iCloud has to get.
func (c *Catalog) Merge(cloud map[string][]byte) (Merged, error) {
	m := Merged{Send: map[string][]byte{}}
	err := c.change(func(records map[string]record) bool {
		for id, b := range cloud {
			var r record
			if records[id] != nil || !ValidID(id) || json.Unmarshal(b, &r) != nil || r == nil || deleted(r) {
				continue
			}
			delete(r, "format")
			delete(r, localField)
			if len(entry(id, r).FieldErrors) == 0 {
				records[id] = r
				m.Changed = append(m.Changed, id)
			}
		}
		for id, r := range records {
			if _, there := cloud[id]; !there && ValidID(id) && !deleted(r) {
				m.Send[id] = toCloud(r)
			}
		}
		return len(m.Changed) > 0
	})
	if err != nil {
		return Merged{}, err
	}
	slices.Sort(m.Changed)
	return m, nil
}

// toCloud is a record as iCloud gets it.
func toCloud(r record) []byte {
	r = maps.Clone(r)
	delete(r, localField)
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
