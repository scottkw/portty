package sshconn

import (
	"strings"
	"testing"
)

func TestValidAlias(t *testing.T) {
	for _, s := range []string{"box", "office-mac", "web.example.com", "10.0.0.5", "a_b", "büro", "::1", strings.Repeat("a", 255)} {
		if !ValidAlias(s) {
			t.Errorf("ValidAlias(%q) = false", s)
		}
	}
	for _, s := range []string{
		"", "-oProxyCommand=x", "-x", "a b", "a\tb", "a\nb", "a\r", "a\x00b", "a\x1bb", "a\u00a0b",
		"a;b", "a@b", "ssh://a", "a*", "a?", "!a", `a"b`, "a'b", `a\b`, "a$b", "a`b", "a&b", "a|b",
		"a<b", "a>b", "a(b", "a)b", "a{b", "a}b", "a#b", "a%b", "a/b", "a\xffb",
		strings.Repeat("a", 256),
	} {
		if ValidAlias(s) {
			t.Errorf("ValidAlias(%q) = true", s)
		}
	}
}
