package sftptab

import "testing"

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
