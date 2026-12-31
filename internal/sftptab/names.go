package sftptab

import (
	"context"
	"crypto/rand"
	"fmt"
	"path"
	"strconv"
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

// maxName is the most bytes a name may have, here and on nearly every server.
const maxName = 255

// cut is as much of name as fits into n bytes, without half a character.
func cut(name string, n int) string {
	end := 0
	for end < len(name) {
		_, size := utf8.DecodeRuneInString(name[end:])
		if end+size > n {
			break
		}
		end += size
	}
	return name[:end]
}

// partName is a new name for the unfinished copy of name.
func partName(name string) string {
	var random [8]byte
	_, _ = rand.Read(random[:]) // never fails
	end := fmt.Sprintf(".%x.portty-part", random)
	return "." + cut(name, maxName-1-len(end)) + end
}

// partAt is the folder and the name of an unfinished copy with this full path; no other path is one.
func partAt(full []byte) (dir, name string, ok bool) {
	at := string(full)
	dir, name = path.Dir(at), path.Base(at)
	return dir, name, path.IsAbs(at) && path.Clean(at) == at && strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".portty-part")
}

// ownName is the name that an item has in the middle of a change of capitals. It is the
// user's only copy: the name shows in every list, and no cleanup may ever know it.
func ownName(name string) string {
	var random [8]byte
	_, _ = rand.Read(random[:]) // never fails
	end := fmt.Sprintf(".%x.portty-rename", random)
	return strings.TrimLeft(cut(name, maxName-len(end))+end, ".")
}

// besideName is name with more before its ending: nginx.conf and " (your version)" are
// "nginx (your version).conf". It is cut to what a name may have.
func besideName(name, more string) string {
	ext := path.Ext(name)
	if strings.Trim(strings.TrimSuffix(name, ext), ".") == "" || len(more)+len(ext) >= maxName {
		ext = "" // the dot of .env, or no room
	}
	return cut(strings.TrimSuffix(name, ext), maxName-len(more)-len(ext)) + more + ext
}

// keepBoth is name with a space and the lowest number from 2 that is free in dst.
func keepBoth(ctx context.Context, dst place, name string) (string, error) {
	for n := 2; ctx.Err() == nil; n++ { // a server can say that every name is taken
		free := besideName(name, " "+strconv.Itoa(n))
		if _, err := dst.lstat(free); gone(err) {
			return free, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", ctx.Err()
}
