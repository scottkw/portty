package sftptab

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// usable reports whether name is one item of a folder. Anything else could lead
// out of the folder, or can't be sent to macOS or a server.
func usable(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}

// shown is name as the page shows it. exact is false when bytes that aren't
// text, control characters or marks that turn the text around are written out:
// then the shown form isn't the name.
func shown(name string) (s string, exact bool) {
	var b strings.Builder
	exact = true
	for i, size := 0, 0; i < len(name); i += size {
		var r rune
		r, size = utf8.DecodeRuneInString(name[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02X`, name[i])
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control):
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
			continue
		}
		exact = false
	}
	return b.String(), exact
}

func partName(name string) string { return "" }

func keepBoth(dst place, name string) (string, error) { return "", nil }
