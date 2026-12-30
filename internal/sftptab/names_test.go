package sftptab

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNames_Shown(t *testing.T) {
	for _, c := range []struct {
		name, want string
		exact      bool
	}{
		{"index.html", "index.html", true},
		{"caf\xE9.txt", `caf\xE9.txt`, false}, // Latin-1 bytes
		{"a\nb", `a\nb`, false},
		{"a\tb\rc", `a\tb\rc`, false},
		{"a\x1b[2J", `a\u001B[2J`, false},
		{"a\x00b", `a\u0000b`, false},
		{"gpj\u202Eexe", `gpj\u202Eexe`, false},
		{"a\u200Fb\u2066c\u2028d", `a\u200Fb\u2066c\u2028d`, false},
		{`it's "here"`, `it's "here"`, true},
		{"👩‍💻 über.txt", "👩‍💻 über.txt", true},
		{`a\nb`, `a\nb`, true}, // a real backslash
		{" two  spaces ", " two  spaces ", true},
		{"<img onerror=x>", "<img onerror=x>", true},
	} {
		if got, exact := shown(c.name); got != c.want || exact != c.exact {
			t.Errorf("shown(%q) = %q, %v; want %q, %v", c.name, got, exact, c.want, c.exact)
		}
	}
}

func TestNames_Usable(t *testing.T) {
	for name, want := range map[string]bool{
		"": false, ".": false, "..": false, "a/b": false, "/": false, "a\x00": false,
		"...": true, "-rf": true, ".x": true, "a b": true, "\xE9": true,
	} {
		if got := usable(name); got != want {
			t.Errorf("usable(%q) = %v", name, got)
		}
	}
}

func TestNames_KeepBoth(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dst, err := openMacPlace(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.close()
	for _, taken := range []string{"docs 2", "docs 3", "docs 5", "Notes 2.TXT"} {
		write(t, filepath.Join(dir, taken), "")
	}
	if err := os.Symlink("nowhere", filepath.Join(dir, "link 2")); err != nil {
		t.Fatal(err)
	}
	ext := "." + strings.Repeat("x", 254)
	for name, want := range map[string]string{
		"report.pdf":                      "report 2.pdf",
		"docs":                            "docs 4",
		"notes.txt":                       "notes 3.txt", // this disk doesn't tell capitals apart
		"link":                            "link 3",      // it leads nowhere, but it is there
		".env":                            ".env 2",
		"site.tar.gz":                     "site.tar 2.gz",
		"end.":                            "end 2.",
		"...":                             "... 2",
		"..a":                             "..a 2",
		"a 2.txt":                         "a 2 2.txt",
		strings.Repeat("a", 251) + ".txt": strings.Repeat("a", 249) + " 2.txt",
		strings.Repeat("é", 125) + ".txt": strings.Repeat("é", 124) + " 2.txt",
		strings.Repeat("日", 85):           strings.Repeat("日", 84) + " 2",
		strings.Repeat("👩", 63):           strings.Repeat("👩", 63) + " 2",
		ext:                               ext[:253] + " 2",
		"a" + ext[:254]:                   ("a" + ext)[:253] + " 2",
	} {
		if got, err := keepBoth(t.Context(), dst, name); err != nil || got != want {
			t.Errorf("%.20q (%d): %q, %v; want %q", name, len(name), got, err, want)
		}
	}
	if _, err := keepBoth(t.Context(), dst, "../x"); err == nil {
		t.Error("a name that leads out of the folder")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := keepBoth(ctx, dst, "x"); !errors.Is(err, context.Canceled) { // a server can say that all are taken
		t.Error(err)
	}
}

func TestBesideName(t *testing.T) {
	t.Parallel()
	const more = " (your version)"
	for name, want := range map[string]string{
		"nginx.conf":                       "nginx (your version).conf",
		"Makefile":                         "Makefile (your version)",
		"site.tar.gz":                      "site.tar (your version).gz",
		".env":                             ".env (your version)",
		"..a":                              "..a (your version)",
		strings.Repeat("a", 250) + ".conf": strings.Repeat("a", 235) + " (your version).conf",
		strings.Repeat("é", 125) + ".txt":  strings.Repeat("é", 118) + " (your version).txt",
		"a." + strings.Repeat("x", 250):    ("a." + strings.Repeat("x", 250))[:240] + " (your version)",
	} {
		if got := besideName(name, more); got != want || len(got) > maxName {
			t.Errorf("%.20q (%d): %q, want %q", name, len(name), got, want)
		}
	}
}

func TestNames_Part(t *testing.T) {
	t.Parallel()
	form := regexp.MustCompile(`(?s)^\.(.*)\.[0-9a-f]{16}\.portty-part$`)
	for name, want := range map[string]string{
		"index.html":                "index.html",
		".env":                      ".env",
		strings.Repeat("a", 255):    strings.Repeat("a", 225),
		strings.Repeat("é", 127):    strings.Repeat("é", 112),
		strings.Repeat("日", 85):     strings.Repeat("日", 75),
		strings.Repeat("👩", 63):     strings.Repeat("👩", 56),
		"caf\xE9":                   "caf\xE9",
		strings.Repeat("\xE9", 255): strings.Repeat("\xE9", 225),
	} {
		part := partName(name)
		m := form.FindStringSubmatch(part)
		if m == nil || m[1] != want || len(part) > 255 || !usable(part) || utf8.ValidString(name) != utf8.ValidString(part) {
			t.Errorf("%.20q (%d): %q (%d)", name, len(name), part, len(part))
		}
		if partName(name) == part {
			t.Error("the same name twice")
		}
	}
}
