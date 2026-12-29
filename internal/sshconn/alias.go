package sshconn

// The host names of ~/.ssh/config, for the sidebar. This is a lister, not an
// evaluator: ssh itself decides what a name means, so Match, tokens and
// environment variables are left alone and nothing is run. Files are only read.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The status of ListAliases.
const (
	ConfigOK         = "ok"
	ConfigNone       = "none"       // no config file
	ConfigUnreadable = "unreadable" // the main file can't be read
	ConfigPartial    = "partial"    // an Include can't be read
)

// maxIncludeDepth is ssh's own limit.
const maxIncludeDepth = 16

// ListAliases returns the host names in home/.ssh/config and the files it
// includes, in file order, and how much of them could be read.
func ListAliases(home string) (aliases []string, status string) {
	l := lister{home: home, aliases: []string{}, listed: map[string]bool{}, read: map[string]bool{}}
	switch err := l.file(filepath.Join(home, ".ssh", "config"), 0); {
	case errors.Is(err, os.ErrNotExist):
		return l.aliases, ConfigNone
	case err != nil:
		return l.aliases, ConfigUnreadable
	case l.partial:
		return l.aliases, ConfigPartial
	}
	return l.aliases, ConfigOK
}

type lister struct {
	home    string
	aliases []string
	listed  map[string]bool // names already in aliases
	read    map[string]bool // files already walked, which also ends a loop
	partial bool
}

// mayRead keeps a test binary off the developer's ssh files: it reads under the
// temp folder only. A product build reads what the config names.
func mayRead(path string) bool {
	if !testing.Testing() {
		return true
	}
	if !underTemp(path) { // refused by name, before anything looks at it
		return false
	}
	real, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	return err == nil && underTemp(real)
}

func (l *lister) file(path string, depth int) error {
	if !mayRead(path) {
		return errors.New("outside the temp folder")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	// Opening a named pipe would block the window.
	if !info.Mode().IsRegular() {
		return errors.New("not a file")
	}
	if l.read[path] {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	l.read[path] = true
	for _, line := range strings.Split(string(b), "\n") {
		keyword, args := splitLine(line)
		switch strings.ToLower(keyword) {
		case "host":
			for _, a := range args {
				if ValidAlias(a) && !l.listed[a] {
					l.listed[a] = true
					l.aliases = append(l.aliases, a)
				}
			}
		case "include":
			for _, a := range args {
				l.include(a, depth+1)
			}
		}
	}
	return nil
}

// include walks what an Include argument names, resolved as ssh does in a
// user's file.
func (l *lister) include(pattern string, depth int) {
	// Only ssh can expand a token or a variable.
	if depth > maxIncludeDepth || strings.Contains(pattern, "%") || strings.Contains(pattern, "${") {
		l.partial = true
		return
	}
	if rest, ok := strings.CutPrefix(pattern, "~/"); ok {
		pattern = filepath.Join(l.home, rest)
	} else if !filepath.IsAbs(pattern) {
		pattern = filepath.Join(l.home, ".ssh", pattern)
	}
	// A glob lists folders, so the guard comes first.
	if testing.Testing() && !underTemp(pattern) {
		l.partial = true
		return
	}
	matches, err := filepath.Glob(pattern)
	if err != nil {
		l.partial = true
	}
	hidden := strings.HasPrefix(filepath.Base(pattern), ".")
	for _, m := range matches {
		// Go's * matches a leading dot; ssh's doesn't.
		if !hidden && strings.HasPrefix(filepath.Base(m), ".") {
			continue
		}
		if err := l.file(m, depth); err != nil && !errors.Is(err, os.ErrNotExist) {
			l.partial = true
		}
	}
}

// splitLine cuts a config line into keyword and arguments as ssh does: "=" may
// follow the keyword, quotes group, a backslash escapes, and a "#" that starts
// a word ends the line.
func splitLine(line string) (keyword string, args []string) {
	const space = " \t\r\f"
	line = strings.Trim(line, space)
	if line == "" || line[0] == '#' {
		return "", nil
	}
	i := strings.IndexAny(line, space+"=")
	if i < 0 {
		return line, nil
	}
	keyword, rest := line[:i], strings.TrimLeft(line[i:], space)
	rest = strings.TrimLeft(strings.TrimPrefix(rest, "="), space)
	var word strings.Builder
	var quote byte
	started := false
	for i := 0; i < len(rest); i++ {
		switch c := rest[i]; {
		case c == '\\' && i+1 < len(rest) && (strings.IndexByte(`\"'`, rest[i+1]) >= 0 || quote == 0 && rest[i+1] == ' '):
			i++
			word.WriteByte(rest[i])
			started = true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case c == '"' || c == '\'':
			quote, started = c, true
		case strings.IndexByte(space, c) >= 0:
			if started {
				args = append(args, word.String())
				word.Reset()
				started = false
			}
		case c == '#' && !started:
			return keyword, args
		default:
			word.WriteByte(c)
			started = true
		}
	}
	if quote != 0 { // ssh rejects the line
		return keyword, nil
	}
	if started {
		args = append(args, word.String())
	}
	return keyword, args
}
