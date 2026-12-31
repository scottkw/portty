package sshconn

// Phase 32 (SYNC-01, SYNC-02): the list and iCloud's records become one. Every test uses a temp
// folder, and what iCloud holds is a map.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// mid is a valid ID made of one hex digit.
func mid(digit string) string { return strings.Repeat(digit, 32) }

// listOf is a connections.json with these records, by ID.
func listOf(records map[string]string) string {
	var parts []string
	for _, id := range slices.Sorted(maps.Keys(records)) {
		parts = append(parts, fmt.Sprintf("%q:%s", id, records[id]))
	}
	return `{"schemaVersion":1,"connections":{` + strings.Join(parts, ",") + `}}`
}

// inCloud is a record as another Mac sends it.
func inCloud(rec string) []byte { return []byte(strings.Replace(rec, "{", `{"format":1,`, 1)) }

// merge is one on a Mac without a private key of its own.
func merge(t *testing.T, c *Catalog, cloud map[string][]byte) Merged {
	t.Helper()
	keys := map[string]OwnKey{}
	for _, id := range c.Incoming(cloud) {
		keys[id] = KeyNone
	}
	return mergeWith(t, c, cloud, keys)
}

func mergeWith(t *testing.T, c *Catalog, cloud map[string][]byte, keys map[string]OwnKey) Merged {
	t.Helper()
	m, err := c.Merge(cloud, keys)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// same reports whether two JSON texts say the same.
func same(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatalf("%v in %s", err, a)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("%v in %s", err, b)
	}
	return string(raw(x)) == string(raw(y))
}

// recordOf is one record of the file, "" when it isn't there.
func recordOf(t *testing.T, c *Catalog, id string) string {
	t.Helper()
	_, records, _ := c.read()
	if records[id] == nil {
		return ""
	}
	return string(compact(records[id]))
}

func TestMerge_Rules(t *testing.T) {
	const day = "2026-01-0%sT10:00:00.000Z"
	// "live 2" is a connection last changed on the 2nd, "dead 1" one deleted on the 1st, "live -" one
	// without a time, "" none.
	record := func(side, what string) string {
		kind, when, _ := strings.Cut(what, " ")
		at := ""
		if len(when) == 1 && when != "-" {
			when = fmt.Sprintf(day, when)
		}
		if when != "-" {
			at = fmt.Sprintf(`"updatedAt":%q,`, when)
		}
		switch kind {
		case "live":
			return fmt.Sprintf(`{%s"host":"%s.example"}`, at, side)
		case "dead":
			if when == "-" { // when it was deleted is always known
				when = fmt.Sprintf(day, "5")
			}
			return fmt.Sprintf(`{%s"deletedAt":%q}`, at, when)
		}
		return ""
	}
	id := mid("a")
	for _, c := range []struct {
		here, there string
		want        string // whose record is here afterwards
		send        bool
		says        string // what Merged calls it
	}{
		{"", "live 2", "there", false, "changed"},
		{"", "live -", "there", false, "changed"},
		{"", "dead 2", "there", false, ""},
		{"live 2", "", "here", true, ""},
		{"live -", "", "here", true, ""},
		{"dead 2", "", "here", true, ""},

		{"live 2", "live 1", "here", true, ""},
		{"live 2", "live 3", "there", false, "changed"},
		{"live 2", "live -", "here", true, ""},
		{"live -", "live 2", "there", false, "changed"},

		{"live 2", "dead 1", "there", false, "deleted"},
		{"live 2", "dead 2", "there", false, "deleted"},
		{"live 2", "dead 3", "there", false, "deleted"},
		{"live 2", "dead -", "there", false, "deleted"},
		{"live -", "dead 2", "there", false, "deleted"},

		{"dead 1", "live 2", "here", true, ""},
		{"dead 2", "live 2", "here", true, ""},
		{"dead 3", "live 2", "here", true, ""},
		{"dead -", "live 2", "here", true, ""},
		{"dead 2", "live -", "here", true, ""},

		{"dead 1", "dead 2", "here", false, ""},
		{"dead 2", "dead 2", "here", false, ""},
		{"dead 3", "dead 2", "here", false, ""},

		// Times are times, not texts.
		{"live 2026-01-02T10:00:00Z", "live 2026-01-02T10:00:00.001Z", "there", false, "changed"},
		{"live 2026-01-02T09:00:00Z", "live 2026-01-02T10:00:00+05:00", "here", true, ""},
		{"live 2026-01-02T10:00:00+05:00", "live 2026-01-02T09:00:00Z", "there", false, "changed"},
		{"live 2026-01-02T10:00:00Z", "live 9998-12-31T23:59:59Z", "there", false, "changed"},
	} {
		t.Run(c.here+" and "+c.there, func(t *testing.T) {
			list, cloud := map[string]string{}, map[string][]byte{}
			here, there := record("here", c.here), record("there", c.there)
			if here != "" {
				list[id] = here
			}
			if there != "" {
				cloud[id] = inCloud(there)
			}
			cat, _ := catalogIn(t, listOf(list))
			m := merge(t, cat, cloud)
			want := map[string]string{"here": here, "there": there}[c.want]
			if got := recordOf(t, cat, id); !same(t, []byte(got), []byte(want)) {
				t.Errorf("here now %s, want %s", got, want)
			}
			sent, ok := m.Send[id]
			if ok != c.send || len(m.Send) > 1 {
				t.Errorf("sent %v, want %v", m.Send, c.send)
			}
			if ok && !same(t, sent, inCloud(want)) {
				t.Errorf("sent %s, want %s", sent, inCloud(want))
			}
			says := strings.Repeat("changed", len(m.Changed)) + strings.Repeat("deleted", len(m.Deleted))
			if says != c.says || m.Refused != 0 {
				t.Errorf("says %q and %d refused, want %q", says, m.Refused, c.says)
			}
			// What iCloud holds then asks for nothing more.
			if ok {
				cloud[id] = sent
			}
			if again := merge(t, cat, cloud); len(again.Send)+len(again.Changed)+len(again.Deleted) != 0 {
				t.Errorf("a second look: %+v", again)
			}
		})
	}
}

func TestMerge_SameTime(t *testing.T) {
	id := mid("b")
	for name, c := range map[string]struct {
		one, two string
		equal    bool
	}{
		"another host":             {`{"updatedAt":"2026-01-01T00:00:00.000Z","host":"a.example"}`, `{"updatedAt":"2026-01-01T00:00:00.000Z","host":"b.example"}`, false},
		"no time":                  {`{"host":"a.example"}`, `{"host":"b.example"}`, false},
		"the time in another form": {`{"updatedAt":"2026-01-01T00:00:00Z","host":"a.example"}`, `{"updatedAt":"2026-01-01T02:00:00+02:00","host":"a.example"}`, false},
		"a field more":             {`{"host":"a.example"}`, `{"host":"a.example","x":0}`, false},
		"a number in another form": {`{"host":"a.example","x":1}`, `{"host":"a.example","x":1.0}`, false},
		"the order of fields":      {`{"host":"a.example","user":"me","x":{"p":1,"q":[{"r":1,"s":2}]}}`, `{"x":{"q":[{"s":2,"r":1}],"p":1},"user":"me","host":"a.example"}`, true},
		"spaces":                   {`{"host":"a.example","x":{"p":[1,2]}}`, "{ \"host\" : \"a.example\",\n\t\"x\": { \"p\": [ 1, 2 ] } }", true},
		"local and format":         {`{"host":"a.example","local":{"kept":true},"format":7}`, `{"host":"a.example"}`, true},
		"a letter in another form": {`{"host":"a.example","name":"<ü>"}`, `{"host":"a.example","name":"\u003c\u00fc>"}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			var ends []string
			for _, side := range [][2]string{{c.one, c.two}, {c.two, c.one}} {
				cat, _ := catalogIn(t, listOf(map[string]string{id: side[0]}))
				there := map[string]json.RawMessage{}
				if err := json.Unmarshal([]byte(side[1]), &there); err != nil {
					t.Fatal(err)
				}
				cloud := map[string][]byte{id: inCloud(side[1])}
				if there["format"] != nil {
					cloud[id] = []byte(strings.Replace(side[1], `"format":7`, `"format":1`, 1))
				}
				before := recordOf(t, cat, id)
				m := merge(t, cat, cloud)
				if wrote := len(m.Send) + len(m.Changed); c.equal && (wrote != 0 || recordOf(t, cat, id) != before) || !c.equal && wrote != 1 {
					t.Errorf("sent %d, changed %d", len(m.Send), len(m.Changed))
				}
				if m.Send[id] != nil {
					cloud[id] = m.Send[id]
				}
				if m = merge(t, cat, cloud); len(m.Send)+len(m.Changed) != 0 {
					t.Errorf("a second look sent %d, changed %d", len(m.Send), len(m.Changed))
				}
				ends = append(ends, recordOf(t, cat, id))
			}
			if !c.equal && ends[0] != ends[1] {
				t.Errorf("the two Macs end with\n%s\n%s", ends[0], ends[1])
			}
		})
	}
}

func TestMerge_BothListsAreKept(t *testing.T) {
	here := map[string]string{
		mid("1"): `{"updatedAt":"2026-01-01T00:00:00.000Z","name":"Server","host":"same.example","port":22,"user":"me","auth":"key","keyFile":"~/.ssh/here","offerToSave":""}`,
		mid("2"): `{"updatedAt":"2026-01-02T00:00:00.000Z","host":"mine.example","port":0}`,
	}
	there := map[string]string{
		mid("3"): `{"updatedAt":"2026-01-03T00:00:00.000Z","name":"Server","host":"same.example","port":22,"user":"me","auth":"password","keyFile":"","offerToSave":"never"}`,
		mid("4"): `{"updatedAt":"2026-01-04T00:00:00.000Z","host":"theirs.example","port":2222}`,
	}
	cat, _ := catalogIn(t, listOf(here))
	cloud := map[string][]byte{}
	for id, r := range there {
		cloud[id] = inCloud(r)
	}
	m := merge(t, cat, cloud)
	all := maps.Clone(here)
	maps.Copy(all, there)
	if _, records, _ := cat.read(); len(records) != 4 {
		t.Errorf("%d records, want 4", len(records))
	}
	for id, want := range all {
		if got := recordOf(t, cat, id); !same(t, []byte(got), []byte(want)) {
			t.Errorf("%s is %s, want %s", id[:1], got, want)
		}
	}
	if got := slices.Sorted(maps.Keys(m.Send)); !slices.Equal(got, []string{mid("1"), mid("2")}) {
		t.Errorf("sent %v", got)
	}
	if !slices.Equal(m.Changed, []string{mid("3"), mid("4")}) || len(m.Deleted) != 0 {
		t.Errorf("changed %v, deleted %v", m.Changed, m.Deleted)
	}
}

// An empty, failed or broken answer never changes the list, and a list that can't be used is no
// empty list.
func TestMerge_NothingFromNothing(t *testing.T) {
	full := listOf(map[string]string{mid("a"): `{"host":"a.example"}`, mid("b"): `{"deletedAt":"2026-01-01T00:00:00Z"}`})
	for name, cloud := range map[string]map[string][]byte{
		"nil":              nil,
		"empty":            {},
		"without one":      {mid("b"): inCloud(`{"deletedAt":"2026-01-01T00:00:00Z"}`)},
		"only nonsense":    {mid("a"): nil, mid("b"): []byte("null"), "": []byte("{}"), mid("c"): []byte("[]")},
		"another one only": {mid("c"): inCloud(`{"deletedAt":"2026-01-01T00:00:00Z"}`)},
	} {
		t.Run(name, func(t *testing.T) {
			cat, path := catalogIn(t, full)
			before := read(t, path)
			m := merge(t, cat, cloud)
			if got := recordOf(t, cat, mid("a")); got != `{"host":"a.example"}` {
				t.Errorf("the connection is %s", got)
			}
			if after := read(t, path); name != "another one only" && !bytes.Equal(before, after) {
				t.Errorf("the file is now %s", after)
			}
			if m.Send[mid("a")] == nil || len(m.Changed)+len(m.Deleted) != 0 {
				t.Errorf("%+v", m)
			}
		})
	}
	for name, content := range map[string]string{
		"no JSON":         `{"schemaVersion":1,`,
		"empty":           " ",
		"one ID twice":    `{"schemaVersion":1,"connections":{"a":{"host":"x"},"a":{"host":"y"}}}`,
		"a newer Portty":  strings.Replace(full, `"schemaVersion":1`, `"schemaVersion":2`, 1),
		"a newer, empty":  `{"schemaVersion":2}`,
		"not a file even": "",
	} {
		t.Run(name, func(t *testing.T) {
			cat, path := catalogIn(t, content)
			if content == "" {
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			m, err := cat.Merge(map[string][]byte{mid("c"): inCloud(`{"host":"c.example"}`)}, nil)
			if err == nil || len(m.Send)+len(m.Changed)+len(m.Deleted) != 0 {
				t.Errorf("%+v, %v", m, err)
			}
			if content != "" && string(read(t, path)) != content {
				t.Errorf("the file is now %s", read(t, path))
			}
		})
	}
}

func TestMerge_NewestWins(t *testing.T) {
	id := mid("a")
	cat, _ := catalogIn(t, listOf(map[string]string{id: `{"updatedAt":"2026-01-01T00:00:00.000Z","host":"old.example","user":"me","x-mine":1}`}))
	theirs := `{"updatedAt":"2026-06-01T00:00:00.000Z","host":"new.example","x-theirs":2}`
	merge(t, cat, map[string][]byte{id: inCloud(theirs)})
	if got := recordOf(t, cat, id); !same(t, []byte(got), []byte(theirs)) {
		t.Errorf("%s, want the whole later record %s", got, theirs)
	}
	// This Mac's clock is months behind, and the edit made after seeing the other's is the later one.
	cat.Now = func() time.Time { return time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC) }
	save(t, cat, Connection{ID: id, Host: "mine.example"})
	m := merge(t, cat, map[string][]byte{id: inCloud(theirs)})
	if !bytes.Contains(m.Send[id], []byte("mine.example")) || !bytes.Contains(m.Send[id], []byte(`"x-theirs":2`)) || len(m.Changed) != 0 {
		t.Errorf("sent %s, changed %v", m.Send[id], m.Changed)
	}
}

// A valid deletion made on one of the user's Macs wins, whatever happens to the record elsewhere.
func TestMerge_DeletionStays(t *testing.T) {
	here, _ := catalogIn(t, "")
	id := save(t, here, Connection{Name: "Secret name", Host: "secret.example", User: "secret", Auth: AuthKey, KeyFile: "~/.ssh/secret"})
	cloud := maps.Clone(merge(t, here, nil).Send)

	offline, _ := catalogIn(t, "")
	merge(t, offline, cloud)
	if err := here.Delete(id); err != nil {
		t.Fatal(err)
	}
	maps.Copy(cloud, merge(t, here, cloud).Send)
	tombstone := string(cloud[id])
	if strings.Contains(strings.ToLower(tombstone), "secret") || !strings.Contains(tombstone, "deletedAt") {
		t.Errorf("the deletion in iCloud is %s", tombstone)
	}

	offline.Now = func() time.Time { return time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC) }
	save(t, offline, Connection{ID: id, Host: "secret.example", Name: "Edited much later"})
	m := merge(t, offline, cloud)
	if len(m.Send) != 0 || !slices.Equal(m.Deleted, []string{id}) {
		t.Errorf("the Mac that was offline: %+v", m)
	}
	if len(list(t, offline, CatalogOK)) != 0 || strings.Contains(strings.ToLower(recordOf(t, offline, id)), "secret") {
		t.Errorf("it still has %s", recordOf(t, offline, id))
	}

	// A deletion with the server's details in it is one all the same, and they go.
	crafted, _ := catalogIn(t, listOf(map[string]string{id: `{"host":"secret.example"}`}))
	merge(t, crafted, map[string][]byte{id: inCloud(`{"deletedAt":"2026-01-01T00:00:00Z","name":"secret","host":"secret","user":"secret","keyFile":"/secret","x":1}`)})
	if got := recordOf(t, crafted, id); got != `{"deletedAt":"2026-01-01T00:00:00Z","x":1}` {
		t.Errorf("kept %s", got)
	}
}

func TestMerge_Refused(t *testing.T) {
	const later = `"updatedAt":"2026-06-01T00:00:00.000Z"`
	good, bad, known := mid("1"), mid("2"), mid("3")
	const mine = `{"host":"known.example","updatedAt":"2026-01-01T00:00:00.000Z"}`
	for name, c := range map[string]struct {
		id    string // "" = bad
		value string
		newer bool
	}{
		"an option as host":       {value: `{"format":1,` + later + `,"host":"-oProxyCommand=x"}`},
		"a line break":            {value: `{"format":1,` + later + `,"host":"h.example\nProxyCommand x"}`},
		"a command as user":       {value: `{"format":1,` + later + `,"host":"h.example","user":"$(id)"}`},
		"no host":                 {value: `{"format":1,` + later + `}`},
		"a key path with percent": {value: `{"format":1,` + later + `,"host":"h.example","auth":"key","keyFile":"/k%h"}`},
		"a repeated field":        {value: `{"format":1,` + later + `,"host":"h.example","host":"i.example"}`},
		"repeated further in":     {value: `{"format":1,` + later + `,"host":"h.example","x":[{"a":1,"a":2}]}`},
		"not UTF-8":               {value: "{\"format\":1," + later + ",\"host\":\"h.example\",\"name\":\"\xff\"}"},
		"over 4 KB":               {value: `{"format":1,` + later + `,"host":"h.example","x":"` + strings.Repeat("x", 4096) + `"}`},
		"no JSON":                 {value: `{"format":1,`},
		"nothing":                 {value: ``},
		"null":                    {value: `null`},
		"a list":                  {value: `[]`},
		"two values":              {value: `{"format":1,"host":"h.example"} {}`},
		"port as text":            {value: `{"format":1,` + later + `,"host":"h.example","port":"22"}`},
		"name as number":          {value: `{"format":1,` + later + `,"host":"h.example","name":5}`},
		"time as number":          {value: `{"format":1,"updatedAt":5,"host":"h.example"}`},
		"time as word":            {value: `{"format":1,"updatedAt":"soon","host":"h.example"}`},
		"the year 9999":           {value: `{"format":1,"updatedAt":"9999-01-01T00:00:00Z","host":"h.example"}`},
		"9999 by its zone":        {value: `{"format":1,"updatedAt":"9998-12-31T23:59:59-10:00","host":"h.example"}`},
		"no format":               {value: `{` + later + `,"host":"h.example"}`},
		"format 0":                {value: `{"format":0,` + later + `,"host":"h.example"}`},
		"format as text":          {value: `{"format":"1",` + later + `,"host":"h.example"}`},
		"deleted: true":           {value: `{"format":1,` + later + `,"deletedAt":true}`},
		"deleted: word":           {value: `{"format":1,` + later + `,"deletedAt":"yes"}`},
		"deleted in 9999":         {value: `{"format":1,` + later + `,"deletedAt":"9999-01-01T00:00:00Z"}`},
		"an ID too short":         {id: strings.Repeat("a", 31), value: `{"format":1,` + later + `,"host":"h.example"}`},
		"an ID too long":          {id: strings.Repeat("a", 2000), value: `{"format":1,` + later + `,"host":"h.example"}`},
		"an ID that isn't hex":    {id: strings.Repeat("g", 32), value: `{"format":1,` + later + `,"host":"h.example"}`},
		"no ID":                   {id: "-", value: `{"format":1,` + later + `,"host":"h.example"}`},
		"a newer format":          {newer: true, value: `{"format":2,` + later + `,"host":"h.example"}`},
		"a newer deletion":        {newer: true, value: `{"format":2,` + later + `,"deletedAt":"2026-06-01T00:00:00Z"}`},
		"newer and odd":           {newer: true, value: `{"format":3,"servers":["` + strings.Repeat("x", 5000) + `"]}`},
	} {
		t.Run(name, func(t *testing.T) {
			id := c.id
			switch id {
			case "":
				id = bad
			case "-":
				id = ""
			}
			cat, _ := catalogIn(t, listOf(map[string]string{known: mine}))
			cloud := map[string][]byte{good: inCloud(`{"host":"good.example"}`), id: []byte(c.value), known: inCloud(mine)}
			m := merge(t, cat, cloud)
			if m.Refused != 1 || !slices.Equal(m.Changed, []string{good}) || len(m.Deleted) != 0 || len(m.Send) != 0 {
				t.Errorf("%+v", m)
			}
			if recordOf(t, cat, id) != "" || recordOf(t, cat, good) == "" || recordOf(t, cat, known) != mine {
				t.Errorf("the list: %s, %s, %s", recordOf(t, cat, id), recordOf(t, cat, good), recordOf(t, cat, known))
			}
			if c.id != "" {
				return
			}

			// The same record for a connection this Mac has: its own stays. An edit after that goes over a
			// broken record, and never over one of a newer Portty.
			cat, _ = catalogIn(t, listOf(map[string]string{known: mine}))
			cloud = map[string][]byte{known: []byte(c.value)}
			merge(t, cat, cloud)
			if got := recordOf(t, cat, known); got != mine {
				t.Errorf("it changed this Mac's record to %s", got)
			}
			save(t, cat, Connection{ID: known, Host: "edited.example"}) // now is after June 2026
			m = merge(t, cat, cloud)
			if sent := m.Send[known] != nil; sent == c.newer {
				t.Errorf("after an edit here: sent %v", sent)
			}
			if err := cat.Delete(known); err != nil {
				t.Fatal(err)
			}
			m = merge(t, cat, cloud)
			if sent := m.Send[known] != nil; sent == c.newer {
				t.Errorf("after a deletion here: sent %v", sent)
			}
			if wantRefused := map[bool]int{true: 1}[c.newer]; m.Refused != wantRefused {
				t.Errorf("%d refused, want %d: what is written over counts no more", m.Refused, wantRefused)
			}
		})
	}

	// What others would refuse isn't sent either, and it stays here.
	big := `{"host":"h.example","x":"` + strings.Repeat("x", 4096) + `"}`
	cat, path := catalogIn(t, listOf(map[string]string{
		mid("4"): `{"host":"-oProxyCommand=x"}`, mid("5"): big, mid("6"): `{"host":"h.example","updatedAt":"9999-01-01T00:00:00Z"}`,
		mid("7"): `{"deletedAt":true}`, "by-hand": `{"host":"h.example"}`, mid("8"): `{"host":"good.example"}`,
	}))
	before := read(t, path)
	if m := merge(t, cat, nil); len(m.Send) != 1 || m.Send[mid("8")] == nil {
		t.Errorf("sent %v", slices.Sorted(maps.Keys(m.Send)))
	}
	if !bytes.Equal(before, read(t, path)) {
		t.Error("the list changed")
	}

	// One that isn't valid here gives way to a valid one that isn't older.
	cat, _ = catalogIn(t, listOf(map[string]string{known: `{"updatedAt":"2026-01-01T00:00:00Z","host":"a b"}`}))
	if m := merge(t, cat, map[string][]byte{known: inCloud(mine)}); !slices.Equal(m.Changed, []string{known}) {
		t.Errorf("%+v", m)
	}
}

// The limit is on the bytes in iCloud: a record that just fits travels, one byte more doesn't.
func TestMerge_SizeLimit(t *testing.T) {
	id := mid("a")
	for _, over := range []int{0, 1} {
		value := inCloud(`{"host":"h.example","x":""}`)
		fill := strings.Repeat("<", 4096-len(value)+over) // six times as long where a writer escapes it
		cat, _ := catalogIn(t, listOf(map[string]string{id: `{"host":"h.example","x":"` + fill + `"}`}))
		sent := merge(t, cat, nil).Send[id]
		if (sent != nil) != (over == 0) {
			t.Errorf("%d over: sent %d bytes", over, len(sent))
		}
		other, _ := catalogIn(t, "")
		m := merge(t, other, map[string][]byte{id: bytes.Replace(value, []byte(`""`), []byte(`"`+fill+`"`), 1)})
		if len(m.Changed) != 1-over || m.Refused != over {
			t.Errorf("%d over: %+v", over, m)
		}
	}
}

func TestMerge_LocalFieldNeverTravels(t *testing.T) {
	id := mid("a")
	cat, _ := catalogIn(t, listOf(map[string]string{id: `{"updatedAt":"2026-01-01T00:00:00Z","host":"h.example","local":{"mark":"mine"}}`}))
	sent := merge(t, cat, nil).Send[id]
	if sent == nil || bytes.Contains(sent, []byte("local")) || bytes.Contains(sent, []byte("mine")) {
		t.Errorf("sent %s", sent)
	}
	// A crafted one doesn't come in, not for a new record, not for a known one, not with a deletion.
	merge(t, cat, map[string][]byte{
		id:       inCloud(`{"updatedAt":"2026-02-01T00:00:00Z","host":"i.example","local":{"mark":"theirs"}}`),
		mid("b"): inCloud(`{"host":"n.example","local":{"mark":"theirs"}}`),
	})
	if got := recordOf(t, cat, id); !strings.Contains(got, "i.example") || !strings.Contains(got, `"local":{"mark":"mine"}`) {
		t.Errorf("the known one: %s", got)
	}
	if got := recordOf(t, cat, mid("b")); got != `{"host":"n.example"}` {
		t.Errorf("the new one: %s", got)
	}
	merge(t, cat, map[string][]byte{id: inCloud(`{"deletedAt":"2026-03-01T00:00:00Z","local":{"mark":"theirs"}}`)})
	if got := recordOf(t, cat, id); got != `{"deletedAt":"2026-03-01T00:00:00Z"}` {
		t.Errorf("deleted: %s", got)
	}
}

func TestMerge_UnknownFieldsTravel(t *testing.T) {
	id := mid("a")
	const unknown = `"x-later":{"b":1.50,"a":[1e3,-0,12345678901234567890],"text":"<a href=\"x\"> & ü \u00fc\/"}`
	here, _ := catalogIn(t, listOf(map[string]string{id: `{"host":"h.example",` + unknown + `}`}))
	there, _ := catalogIn(t, "")
	merge(t, there, merge(t, here, nil).Send)
	_, records, _ := there.read()
	_, before, _ := here.read()
	want, got := compact(before[id]["x-later"]), compact(records[id]["x-later"])
	if !bytes.Contains(want, []byte("1.50")) || !same(t, want, got) {
		t.Errorf("arrived as %s, want %s", got, want)
	}
	for _, letters := range []string{`"b":1.50,"a":[1e3,-0,12345678901234567890]`} {
		if !bytes.Contains(got, []byte(letters)) {
			t.Errorf("%s isn't in %s", letters, got)
		}
	}
	if m := merge(t, here, merge(t, there, nil).Send); len(m.Send)+len(m.Changed) != 0 {
		t.Errorf("and back: %+v", m)
	}
}

// What is too long for iCloud is counted and stays; a deletion goes without what makes it long.
func TestMerge_TooLong(t *testing.T) {
	long := `"x":"` + strings.Repeat("x", 4096) + `"`
	c, _ := catalogIn(t, listOf(map[string]string{
		mid("a"): `{"host":"a.example",` + long + `}`,
		mid("b"): `{"deletedAt":"2026-05-01T12:00:00Z","updatedAt":"2026-05-01T12:00:00Z",` + long + `}`,
		mid("c"): `{"host":"c.example"}`,
	}))
	m := merge(t, c, map[string][]byte{mid("b"): inCloud(`{"host":"b.example"}`)})
	if m.TooLong != 1 || len(m.Send) != 2 || len(m.Live) != 2 || !m.Live[mid("c")] || m.Live[mid("b")] {
		t.Errorf("%+v", m)
	}
	want := `{"format":1,"deletedAt":"2026-05-01T12:00:00Z","updatedAt":"2026-05-01T12:00:00Z"}`
	if got := m.Send[mid("b")]; got == nil || !same(t, got, []byte(want)) {
		t.Errorf("the deletion is sent as %.200s", got)
	}
}

// A deletion by another Mac, by what this Mac's Keychain said of its own private key.
func TestMerge_DeletedElsewhere(t *testing.T) {
	id := mid("a")
	const rec = `{"updatedAt":"2026-01-01T00:00:00Z","name":"N","host":"h.example","x":1,"local":{"other":2}}`
	const gone = `{"updatedAt":"2026-02-01T00:00:00Z","deletedAt":"2026-02-01T00:00:00Z","y":3}`
	newer := inCloud(`{"updatedAt":"2030-01-01T00:00:00Z","host":"third.example"}`)
	cloud := map[string][]byte{id: inCloud(gone)}

	cat, path := catalogIn(t, listOf(map[string]string{id: rec}))
	if got := cat.Incoming(cloud); !slices.Equal(got, []string{id}) {
		t.Errorf("incoming %v", got)
	}
	// Not asked for yet: it waits.
	before := string(read(t, path))
	if m := mergeWith(t, cat, cloud, nil); len(m.Send)+len(m.Deleted)+len(m.Marked) != 0 || m.Arrived || m.Live[id] || string(read(t, path)) != before {
		t.Errorf("without an answer: %+v", m)
	}

	for key, unsure := range map[OwnKey]bool{KeySaved: false, KeyMaybe: true} {
		cat, path := catalogIn(t, listOf(map[string]string{id: rec}))
		m := mergeWith(t, cat, cloud, map[string]OwnKey{id: key})
		if !slices.Equal(m.Marked, []string{id}) || len(m.Send)+len(m.Deleted)+len(m.Changed) != 0 || !m.Arrived || m.Live[id] {
			t.Errorf("%d: %+v", key, m)
		}
		is := func(when, state string, unsure, seen bool) {
			t.Helper()
			want := Entry{Connection: Connection{ID: id, Name: "N", Host: "h.example", Auth: AuthAuto}, FieldErrors: map[string]string{}, State: state, Unsure: unsure, Seen: seen}
			if got := list(t, cat, CatalogOK)[id]; fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s: %+v, want %+v", when, got, want)
			}
		}
		is("marked", Marked, unsure, false)
		if got := recordOf(t, cat, id); !strings.Contains(got, `"other":2`) || !strings.Contains(got, `"x":1`) {
			t.Errorf("fields lost: %s", got)
		}
		if err := cat.MarkSeen([]string{id, "nope"}); err != nil {
			t.Fatal(err)
		}
		is("seen", Marked, unsure, true)

		// iCloud gets the deletion as it came whenever it has none, and never anything else.
		sends := func(when string) {
			t.Helper()
			if got := cat.Incoming(cloud); len(got) != 0 {
				t.Errorf("%s: incoming %v", when, got)
			}
			before := string(read(t, path))
			for what, c := range map[string]struct {
				there map[string][]byte
				sent  bool
			}{
				"nothing": {nil, true}, "a live one": {map[string][]byte{id: newer}, true}, "an invalid one": {map[string][]byte{id: inCloud(`{"host":""}`)}, true},
				"the deletion": {cloud, false}, "another deletion": {map[string][]byte{id: inCloud(`{"deletedAt":"2029-01-01T00:00:00Z"}`)}, false},
				"one of a newer Portty": {map[string][]byte{id: []byte(`{"format":2,"host":"x.example"}`)}, false},
			} {
				m := mergeWith(t, cat, c.there, nil)
				if b, ok := m.Send[id]; ok != c.sent || ok && !same(t, b, inCloud(gone)) || m.Live[id] || m.Arrived || len(m.Changed)+len(m.Deleted)+len(m.Marked) != 0 {
					t.Errorf("%s, iCloud with %s: %+v, sent %s", when, what, m, b)
				}
			}
			if after := string(read(t, path)); after != before {
				t.Errorf("%s: a merge changed the list to %s", when, after)
			}
		}
		sends("marked")
		if err := cat.Keep(id); err != nil {
			t.Fatal(err)
		}
		is("kept", Kept, false, true)
		if got := recordOf(t, cat, id); !strings.Contains(got, `"updatedAt":"2026-01-01T00:00:00Z"`) {
			t.Errorf("Keep is an edit: %s", got)
		}
		sends("kept")
		edited := save(t, cat, Connection{ID: id, Name: "N", Host: "h.example"})
		is("kept and saved", Kept, false, true)
		sends("kept and saved")

		// Deleted here too: nothing new for iCloud.
		if err := cat.Delete(edited); err != nil {
			t.Fatal(err)
		}
		if m := mergeWith(t, cat, cloud, nil); len(m.Send) != 0 || strings.Contains(recordOf(t, cat, id), "local") {
			t.Errorf("deleted here: %+v, %s", m, recordOf(t, cat, id))
		}
		if err := cat.Keep(id); err != nil || len(list(t, cat, CatalogOK)) != 0 {
			t.Errorf("Keep of a deleted one: %v", err)
		}
	}

	// Without an own key it goes, and what isn't deleted in iCloud asks for nothing.
	if m := mergeWith(t, cat, cloud, map[string]OwnKey{id: KeyNone}); !slices.Equal(m.Deleted, []string{id}) || recordOf(t, cat, id) == "" {
		t.Errorf("no key: %+v", m)
	}
	cat, _ = catalogIn(t, listOf(map[string]string{id: rec, mid("b"): gone}))
	if got := cat.Incoming(map[string][]byte{id: newer, mid("b"): inCloud(gone), mid("c"): inCloud(gone)}); len(got) != 0 {
		t.Errorf("incoming %v", got)
	}
	if err := cat.Keep(id); err != nil || list(t, cat, CatalogOK)[id].State != "" {
		t.Errorf("Keep of one that isn't marked: %v", err)
	}
}
