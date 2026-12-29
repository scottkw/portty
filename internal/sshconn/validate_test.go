package sshconn

import (
	"maps"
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

// UI-SPEC section 2, every message copied word for word.
const (
	msgName      = "Use up to 64 characters, on one line."
	msgHostEmpty = "Enter a host name or IP address."
	msgHostDash  = "A host can't start with a hyphen."
	msgHostAt    = "Put the user name in User."
	msgHost      = "Enter only a host name or IP address, without spaces, options or commands."
	msgUser      = "Use only letters, numbers and . _ - @ + (not starting with a hyphen)."
	msgPort      = "Enter a number from 1 to 65535."
	msgKeyEmpty  = "Choose a key file."
	msgKeyRoot   = "Enter the full path, starting with / or ~/."
	msgKey       = "A key file path can't contain %, $ or line breaks."
	// Not in UI-SPEC: only a hand-edited file can get it.
	msgAuth = "Choose Automatic, Key File or Password."
)

func TestValidate_Messages(t *testing.T) {
	for _, c := range []struct {
		field, value, want string
	}{
		{"name", strings.Repeat("é", 65), msgName},
		{"name", "a\nb", msgName},
		{"name", "a\x00b", msgName},
		{"name", "a\u2028b", msgName},
		{"host", "", msgHostEmpty},
		{"host", "   ", msgHostEmpty},
		{"host", "-oProxyCommand=x", msgHostDash},
		{"host", "tester@box", msgHostAt},
		{"host", "a b", msgHost},
		{"host", "a;b", msgHost},
		{"host", "$(id)", msgHost},
		{"host", "ssh://a", msgHost},
		{"host", "a\nb", msgHost},
		{"host", "box\n", msgHost},
		{"host", "a\x00b", msgHost},
		{"host", `a"b`, msgHost},
		{"host", "bücher.example", msgHost},
		{"host", strings.Repeat("a", 254), msgHost},
		{"host", "server:22", msgHost},
		{"host", "a%h", msgHost},
		{"host", "%h", msgHost},
		{"host", "fe80::1%en0/1", msgHost},
		{"host", "fe80::1%a:b", msgHost},
		{"host", "10.0.0.1%en0", msgHost},
		{"user", "-oProxyCommand=x", msgUser},
		{"user", "a b", msgUser},
		{"user", "a;b", msgUser},
		{"user", "$(id)", msgUser},
		{"user", "ssh://a", msgUser},
		{"user", "a\nb", msgUser},
		{"user", "a\x00b", msgUser},
		{"user", "a%u", msgUser},
		{"user", strings.Repeat("a", 256), msgUser},
		{"port", "22x", msgPort},
		{"port", "0", msgPort},
		{"port", "65536", msgPort},
		{"port", "-1", msgPort},
		{"port", "+22", msgPort},
		{"port", "22.5", msgPort},
		{"port", "99999999999999999999", msgPort},
		{"auth", "", msgAuth},
		{"auth", "publickey", msgAuth},
		{"keyFile", "", msgKeyEmpty},
		{"keyFile", "id_ed25519", msgKeyRoot},
		{"keyFile", "-oProxyCommand=x", msgKeyRoot},
		{"keyFile", "$HOME/id", msgKeyRoot},
		{"keyFile", "~other/id", msgKeyRoot},
		{"keyFile", "/keys/%h", msgKey},
		{"keyFile", "~/$HOME", msgKey},
		{"keyFile", "/keys/a\nb", msgKey},
		{"keyFile", "/keys/a\x00b", msgKey},
		{"keyFile", "/" + strings.Repeat("a", 1024), msgKey},
	} {
		conn := Connection{Host: "box", Auth: AuthKey, KeyFile: "/k"}
		switch c.field {
		case "name":
			conn.Name = c.value
		case "host":
			conn.Host = c.value
		case "user":
			conn.User = c.value
		case "port":
			conn.Port = c.value
		case "auth":
			conn.Auth = c.value
		case "keyFile":
			conn.KeyFile = c.value
		}
		if got, want := Validate(conn), map[string]string{c.field: c.want}; !maps.Equal(got, want) {
			t.Errorf("%s %q: %v, want %v", c.field, c.value, got, want)
		}
	}
}

func TestValidate_Accepts(t *testing.T) {
	for _, c := range []Connection{
		{Host: "server.example.com"},
		{Host: "my_alias-1"},
		{Host: "192.168.1.10", Port: "1"},
		{Host: "::1", Port: "65535"},
		{Host: "fe80::1%en0", Port: ""},
		{Host: "  box  ", User: "  me  ", Port: " 22 "},
		{Host: "box", User: "user@corp.example"},
		{Host: "box", User: "first.last+x_y-z"},
		{Host: "box", Name: "Büro server (main) $5; \"a\""},
		{Host: strings.Repeat("a", 253), Name: strings.Repeat("é", 64)},
		{Host: "box", Auth: AuthPassword},
		{Host: "box", Auth: AuthKey, KeyFile: "~/.ssh/id_ed25519"},
		{Host: "box", Auth: AuthKey, KeyFile: "/Volumes/My Keys/the key"},
		// A path left over from another choice is never used.
		{Host: "box", Auth: AuthAuto, KeyFile: "relative"},
	} {
		if c.Auth == "" {
			c.Auth = AuthAuto
		}
		if got := Validate(c); len(got) != 0 {
			t.Errorf("%+v: %v, want valid", c, got)
		}
	}
}

func TestValidate_OneMessagePerField(t *testing.T) {
	got := Validate(Connection{Name: "\n", Host: "-a b@c", User: "-", Port: "x", Auth: AuthKey})
	want := map[string]string{"name": msgName, "host": msgHostDash, "user": msgUser, "port": msgPort, "keyFile": msgKeyEmpty}
	if !maps.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
