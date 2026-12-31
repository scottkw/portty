package cloudsync

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// Portty's own limits on what it keeps in iCloud. Apple's are 1,024 keys and 1 MB, and past them macOS
// may drop writes without a word: a developer's 160 KB never synced (PHASE-32-FACTS, fact 8). Nobody
// has measured where that begins, so these stay far below. The third limit, 4 KB for one record, is
// sshconn's, because it also holds for what comes in.
const (
	maxKeys  = 1000
	maxTotal = 128 << 10 // the bytes of all keys and values
)

// room fits what this Mac wants to send into the limits. have is what iCloud holds of Portty's, want
// what is to be set there, and live are the keys of this Mac's connections among both. Room is given
// in one order on every Mac, so all leave out the same ones: markers, turn-on IDs, deletions,
// connections that are in iCloud, new ones, and among equals by key. A connection that is in iCloud
// and has no room any more is taken out; each Mac keeps it. left counts the connections without room.
//
// What iCloud holds beside those stays and takes its room first. A deletion that replaces a record
// always goes: without it the connection would come back.
func room(have, want map[string]string, live map[string]bool) (set map[string]string, remove []string, left int) {
	keys, total := 0, 0
	ask := slices.Collect(maps.Keys(want))
	for key, value := range have {
		if _, replaced := want[key]; replaced {
			continue
		}
		if live[key] {
			ask = append(ask, key)
			continue
		}
		if len(value) > maxMarker {
			continue // no Portty writes such a one, and it mustn't push the others out
		}
		keys++
		total += len(key) + len(value)
	}
	rank := func(key string) int {
		_, known := have[key]
		switch {
		case strings.HasPrefix(key, markerKey):
			return 0
		case strings.HasPrefix(key, turnOnKey):
			return 1
		case !live[key]:
			return 2
		case known:
			return 3
		}
		return 4
	}
	slices.SortFunc(ask, func(a, b string) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a, b)) })

	set = map[string]string{}
	for _, key := range ask {
		value, sent := want[key]
		_, known := have[key]
		if !sent {
			value = have[key]
		}
		size := len(key) + len(value)
		if (keys >= maxKeys || total+size > maxTotal) && !(known && !live[key]) {
			if live[key] {
				left++
			}
			if known {
				remove = append(remove, key)
			}
			continue
		}
		keys++
		total += size
		if sent {
			set[key] = value
		}
	}
	return set, remove, left
}
