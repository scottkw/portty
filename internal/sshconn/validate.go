package sshconn

import (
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
