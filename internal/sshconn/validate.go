package sshconn

import (
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxAlias bounds a config alias in bytes.
const maxAlias = 255

// ValidAlias reports whether s can be handed to ssh as a config alias. It is
// only a name in the user's file, so non-ASCII letters pass; anything ssh or a
// shell reads as an option, a user, a URL, a pattern or a command does not
// (CONN-05).
func ValidAlias(s string) bool {
	if s == "" || len(s) > maxAlias || s[0] == '-' || !utf8.ValidString(s) {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("@*?!\"'\\$`;&|<>(){}#%/", r)
	})
}

// fieldMessage is each field's general message (UI-SPEC "Validation"), also
// used for a field stored with a wrong type.
var fieldMessage = map[string]string{
	"name":    "Use up to 64 characters, on one line.",
	"host":    "Enter only a host name or IP address, without spaces, options or commands.",
	"port":    "Enter a number from 1 to 65535.",
	"user":    "Use only letters, numbers and . _ - @ + (not starting with a hyphen).",
	"auth":    "Choose Automatic, Key File or Password.",
	"keyFile": "A key file path can't contain %, $ or line breaks.",
}

// trimmed drops the spaces around host, user and port. Spaces only: a tab or a
// line break is refused, not cut off.
func (c Connection) trimmed() Connection {
	c.Host = strings.Trim(c.Host, " ")
	c.User = strings.Trim(c.User, " ")
	c.Port = strings.Trim(c.Port, " ")
	return c
}

// Validate returns the message for each field that is wrong, by the field's
// JSON name; empty means valid. It is the one rule set, used at save and again
// at connect (CONN-05). Every rule lists what is allowed.
func Validate(c Connection) map[string]string {
	c = c.trimmed()
	errs := map[string]string{}
	general := func(field string, ok bool) {
		if !ok {
			errs[field] = fieldMessage[field]
		}
	}
	general("name", utf8.ValidString(c.Name) && utf8.RuneCountInString(c.Name) <= 64 && oneLine(c.Name))

	switch {
	case c.Host == "":
		errs["host"] = "Enter a host name or IP address."
	case c.Host[0] == '-':
		errs["host"] = "A host can't start with a hyphen."
	case strings.Contains(c.Host, "@"):
		errs["host"] = "Put the user name in User."
	default:
		general("host", validHost(c.Host))
	}

	general("user", len(c.User) <= 255 && !strings.HasPrefix(c.User, "-") && only(c.User, "._-@+"))

	if c.Port != "" {
		n, err := strconv.Atoi(c.Port)
		general("port", err == nil && only(c.Port, "") && n >= 1 && n <= 65535)
	}

	general("auth", c.Auth == AuthAuto || c.Auth == AuthKey || c.Auth == AuthPassword)

	if c.Auth == AuthKey {
		switch {
		case c.KeyFile == "":
			errs["keyFile"] = "Choose a key file."
		case !strings.HasPrefix(c.KeyFile, "/") && !strings.HasPrefix(c.KeyFile, "~/"):
			errs["keyFile"] = "Enter the full path, starting with / or ~/."
		default:
			// ssh expands % and $ in an identity path.
			general("keyFile", len(c.KeyFile) <= 1024 && utf8.ValidString(c.KeyFile) && oneLine(c.KeyFile) && !strings.ContainsAny(c.KeyFile, "%$"))
		}
	}
	return errs
}

// validHost allows a host name, an IPv4 address or an IPv6 address. A colon or
// a percent sign is allowed only in a real address: "server:22" would reach ssh
// as a name, and ssh expands %h.
func validHost(host string) bool {
	if len(host) > 253 || !only(host, ".-_:%") {
		return false
	}
	if !strings.ContainsAny(host, ":%") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Is6() && only(addr.Zone(), ".-_")
}

// only reports whether s holds only ASCII letters, digits and the bytes in also.
func only(s, also string) bool {
	for i := range len(s) {
		b := s[i]
		if !('a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || '0' <= b && b <= '9' || strings.IndexByte(also, b) >= 0) {
			return false
		}
	}
	return true
}

// oneLine reports whether s has no control character or line break.
func oneLine(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' })
}
