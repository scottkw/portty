package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// maxSlot bounds a synced value: it comes from another machine and is untrusted text.
const maxSlot = 200

// slot is one synced value, written as "mac|mode|nonce|issued|echo". Echo is the last nonce
// this writer read from the other Mac's slot of the same mode.
type slot struct {
	Mac, Mode, Nonce string
	Issued           int64
	Echo             string
}

func (s slot) String() string {
	return fmt.Sprintf("%s|%s|%s|%d|%s", s.Mac, s.Mode, s.Nonce, s.Issued, s.Echo)
}

func isLabel(s string) bool { return s == "home" || s == "office" }

func isHex(s string) bool { return strings.Trim(s, "0123456789abcdef") == "" }

func parseSlot(text string) (slot, error) {
	f := strings.Split(text, "|")
	if len(text) > maxSlot || len(f) != 5 || !isLabel(f[0]) || (f[1] != "app" && f[1] != "daemon") ||
		f[2] == "" || !isHex(f[2]) || !isHex(f[4]) {
		return slot{}, errors.New("not a slot value")
	}
	issued, err := strconv.ParseInt(f[3], 10, 64)
	if err != nil {
		return slot{}, errors.New("not a slot value")
	}
	return slot{f[0], f[1], f[2], issued, f[4]}, nil
}

// answer returns own carrying the other Mac's current nonce as its echo. Own is rewritten only
// when that changes it, so two Macs stop writing once both echoes match.
func answer(own slot, peerText string) slot {
	if p, err := parseSlot(peerText); err == nil && p.Mac != own.Mac && p.Mode == own.Mode {
		own.Echo = p.Nonce
	}
	return own
}

// read is one look at the other Mac's slot.
type read struct {
	At         time.Time
	Slot       string // "" when absent
	Entitled   bool
	OSStatus   int  // Keychain only; 0 for key-value
	SyncFailed bool // key-value only
}

type result struct {
	State     string
	Seconds   int    // pass: from issuing the nonce to reading its echo
	Minutes   int    // not-arrived: minutes waited
	Nonce     string // pass: the echoed nonce
	StaleEcho bool   // one-way: the arriving value echoes an old or unknown nonce
}

const (
	errSecItemNotFound       = -25300
	errSecInteractionBlocked = -25308
	errSecMissingEntitlement = -34018
)

// verdict judges one route and mode. issued holds every nonce this Mac wrote there, reads are in
// time order and may start before the window. Only this Mac's own nonce, issued inside the window
// and echoed back under the other label, is a pass.
func verdict(issued map[string]time.Time, reads []read, mac string, start, now time.Time) result {
	firstSeen := map[string]time.Time{} // the other Mac's nonces
	var first, last *read
	var oneWay, staleEcho, stale, sameMac bool
	for i := range reads {
		r := &reads[i]
		p, err := parseSlot(r.Slot)
		if err == nil && p.Mac != mac {
			if _, seen := firstSeen[p.Nonce]; !seen {
				firstSeen[p.Nonce] = r.At
			}
		}
		if r.At.Before(start) {
			continue
		}
		if first == nil {
			first = r
		}
		last = r
		switch {
		case err != nil:
		case p.Mac == mac:
			sameMac = true
		default:
			if at, mine := issued[p.Echo]; mine && !at.Before(start) {
				return result{State: "pass", Seconds: int(r.At.Sub(at).Seconds()), Nonce: p.Echo}
			}
			if firstSeen[p.Nonce].Before(start) {
				stale = true
			} else {
				oneWay, staleEcho = true, p.Echo != ""
			}
		}
	}
	// The error states describe the latest look: an earlier locked tick is not today's answer.
	switch {
	case oneWay:
		return result{State: "one-way", StaleEcho: staleEcho}
	case last != nil && (!last.Entitled || last.OSStatus == errSecMissingEntitlement):
		return result{State: "not-entitled"}
	case last != nil && last.OSStatus == errSecInteractionBlocked:
		return result{State: "locked"}
	case last != nil && (last.SyncFailed || (last.OSStatus != 0 && last.OSStatus != errSecItemNotFound)):
		return result{State: "error"}
	case stale:
		return result{State: "stale"}
	case sameMac:
		return result{State: "same-mac"}
	}
	res := result{State: "not-arrived"}
	if first != nil {
		res.Minutes = int(now.Sub(first.At).Minutes())
	}
	return res
}
