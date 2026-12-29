package relay

// Phase 28 (SSHT-09): in a locked session no viewer's answer to a clipboard
// query (OSC 52) may carry content to the server, however it is cut into
// frames, and no key may be lost or delayed.

import (
	"strings"
	"testing"
)

// clipB64 stands for the clipboard's content.
const clipB64 = "U0VDUkVUQ09OVEVOVA=="

// clipFeed returns what a locked absorber lets out for frames, call by call.
func clipFeed(frames ...string) string {
	a := &InputAbsorber{dropClipboard: true}
	var out strings.Builder
	for _, f := range frames {
		out.Write(a.Filter([]byte(f)))
	}
	return out.String()
}

func byteFrames(s string) []string {
	f := make([]string, len(s))
	for i := range len(s) {
		f[i] = s[i : i+1]
	}
	return f
}

func TestClipboardReply_EverySplit(t *testing.T) {
	const before, after = "ls\r", "pwd\r"
	for _, end := range []string{"\x07", "\x1b\\"} {
		reply := "\x1b]52;c;" + clipB64 + end
		in := before + reply + after
		whole := before + after                  // ESC and ']' together: nothing
		cut := before + "\x1b]52;" + end + after // otherwise the empty answer
		for k := range len(in) + 1 {
			want := whole
			if k == len(before)+1 {
				want = cut
			}
			if got := clipFeed(in[:k], in[k:]); got != want {
				t.Errorf("end %q cut at %d: got %q, want %q", end, k, got, want)
			}
		}
		if got := clipFeed(byteFrames(in)...); got != cut {
			t.Errorf("end %q one byte per frame: got %q, want %q", end, got, cut)
		}
	}
}

// Every path gives want for one frame and byte by byte. A cut may also let the
// absorber see the reply whole, which gives whole. No path lets content out.
func TestClipboardReply_OtherPaths(t *testing.T) {
	reply := "\x1b]52;c;" + clipB64 + "\x07"
	for _, tc := range []struct{ name, in, want, whole string }{
		{"behind Alt+]", "\x1b]" + reply, "\x1b]\x1b]52;\x07", "\x1b]"},
		{"behind an unfinished CSI", "\x1b[" + reply, "\x1b[\x1b]52;\x07", "\x1b["},
		{"behind an unfinished private CSI", "\x1b[?1;" + reply, "\x1b[?1;\x1b]52;\x07", "\x1b[?1;"},
		{"behind an ESC inside Alt+]", "\x1b]ab\x1b" + reply, "\x1b]ab\x1b\x1b]52;\x07", "\x1b]ab\x1b"},
		{name: "8-bit", in: "\x9d52;c;" + clipB64 + "\x07", want: "\x9d52;\x07"},
		{name: "8-bit, 8-bit end", in: "\x9d52;c;" + clipB64 + "\x9c", want: "\x9d52;\x9c"},
		{name: "8-bit as UTF-8", in: "\xc2\x9d52;c;" + clipB64 + "\xc2\x9c", want: "\xc2\x9d52;\xc2\x9c"},
		{name: "8-bit after a typed é", in: "é\x9d52;c;" + clipB64 + "\x07", want: "é\x9d52;\x07"},
		{name: "8-bit behind Alt+]", in: "\x1b]\x9d52;c;" + clipB64 + "\x07", want: "\x1b]\x9d52;\x07"},
		// The selection name is the server's, and a viewer may echo it back.
		{name: "selection !", in: "\x9d52;!;" + clipB64 + "\x07", want: "\x9d52;!\x07"},
		{name: "selection space", in: "\x9d52; ;" + clipB64 + "\x07", want: "\x9d52; \x07"},
		{name: "selection é", in: "\x9d52;é;" + clipB64 + "\x07", want: "\x9d52;é\x07"},
		{name: "selection empty", in: "\x9d52;;" + clipB64 + "\x07", want: "\x9d52;\x07"},
		{name: "selection c!d", in: "\x9d52;c!d;" + clipB64 + "\x07", want: "\x9d52;!d\x07"},
	} {
		for _, frames := range [][]string{{tc.in}, byteFrames(tc.in)} {
			if got := clipFeed(frames...); got != tc.want {
				t.Errorf("%s, frames %q: got %q, want %q", tc.name, frames, got, tc.want)
			}
		}
		for k := range len(tc.in) {
			if got := clipFeed(tc.in[:k], tc.in[k:]); got != tc.want && (tc.whole == "" || got != tc.whole) {
				t.Errorf("%s cut at %d: got %q, want %q", tc.name, k, got, tc.want)
			}
		}
	}
}

// A selection name that is not base64 in a reply split after ESC, or too long
// for the buffer, takes the outgoing-bytes path.
func TestClipboardReply_SelectionOnRawPath(t *testing.T) {
	in := "\x1b]52;!;" + clipB64 + "\x07"
	if got, want := clipFeed(byteFrames(in)...), "\x1b]52;!\x07"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	long := "\x1b]52;!;" + strings.Repeat("QUJD", 2000) + "\x07"
	if got, want := clipFeed(long), "\x1b]52;!\x07"; got != want {
		t.Errorf("long: got %q, want %q", got, want)
	}
}

func TestClipboardReply_Large(t *testing.T) {
	reply := "\x1b]52;c;" + strings.Repeat("QUJD", 50_000) + "\x07"
	const want = "\x1b]52;\x07"
	var chunks []string
	for s := reply; s != ""; s = s[min(len(s), MaxInputPayload):] {
		chunks = append(chunks, s[:min(len(s), MaxInputPayload)])
	}
	for name, frames := range map[string][]string{
		"one frame": {reply},
		"chunked":   chunks,
		"ESC cut":   {reply[:1], reply[1:]},
		"8-bit":     {"\x9d" + reply[2:]},
	} {
		w := want
		if name == "8-bit" {
			w = "\x9d52;\x07"
		}
		if got := clipFeed(frames...); got != w {
			t.Errorf("%s: %d bytes out, starting %.60q", name, len(got), got)
		}
	}
}

func TestClipboardReply_LoneEsc(t *testing.T) {
	a := &InputAbsorber{dropClipboard: true}
	for i := range 3 {
		if got := a.Filter([]byte("\x1b")); string(got) != "\x1b" {
			t.Errorf("call %d: got %q, want the Esc at once", i, got)
		}
	}
}

// A person typing the sequence by hand, key by key, loses letters, digits and
// + / = ; only, up to the first other key.
func TestClipboardReply_TypedText(t *testing.T) {
	const intro = "\x1b]52;"
	for _, tc := range []struct{ rest, want string }{
		{"abc+/=;9\recho; ls\r", "\recho; ls\r"},
		{"c;abc def; ghi\r", " def; ghi\r"},
		{"abc\x1b[Als;", "\x1b[Als;"},
		{"abc\x7fls;", "\x7fls;"},
		{"abc\tls;", "\tls;"},
		{"abc\x07ls -la; echo\r", "\x07ls -la; echo\r"},
		{"c;aGk=\x1b\\ls;", "\x1b\\ls;"},
		// Before the first ';' another byte may be a selection name, so a
		// later ';' starts the removal again.
		{" hello;world ok", " hello ok"},
	} {
		if got := clipFeed(byteFrames(intro + tc.rest)...); got != intro+tc.want {
			t.Errorf("typed %q: got %q, want %q", tc.rest, got, intro+tc.want)
		}
	}
	for _, s := range []string{
		"\xe2\x80\x9d52;abc",         // a typed closing quote
		"\xf0\x9f\x98\x9d52;abc",     // a 4-byte character that ends in 9D
		"\xc3\x9d52;abc",             // Ý
		"x52;abc", "]52;abc", "52;x", // no introducer
		"\x1b]520;abc\x07", "\x1b]5;abc\x07", "\x1b]8;;https://a.example\x07abc;",
	} {
		for _, frames := range [][]string{{s}, byteFrames(s)} {
			if got := clipFeed(frames...); got != s {
				t.Errorf("%q: got %q", s, got)
			}
		}
	}
}

// What a locked session absorbs, and that every other key arrives in the same
// call and byte for byte as in a shell session.
func TestClipboardReply_LockedKeysAsShell(t *testing.T) {
	for _, reply := range []string{
		"\x1b]10;rgb:cccc/cccc/cccc\x1b\\", "\x1b]11;rgb:1d1d/1f1f/2121\x07",
		"\x1b[?1;2c", "\x1b[?62;4;9;22c", "\x1b]52;c;" + clipB64 + "\x07", "\x1b]52\x07",
	} {
		if got := clipFeed(reply); got != "" {
			t.Errorf("reply %q: got %q, want nothing", reply, got)
		}
	}
	keys := []string{
		"ls -la\r", "é 漢 😀 “q” Ý 52;abc", "\x1b", "\x1ba", "\x1b5", "\x1b;", "\x1b\r", "\x1b\x1b",
		"\x1b[A", "\x1b[B", "\x1b[C", "\x1b[D", "\x1b[H", "\x1b[F", "\x1bOP", "\x1b[15~",
		"\x1b[1;5C", "\x1b[13;5u", "\x1b[<0;10;5M", "\x1b[M !!", "\x1b[12;40R", "\x1b[I", "\x1b[O",
		"\x1b[200~x=52; echo a;b ]52;c;dGV4dA==\x1b[201~", "\x1b[200~\x1b[31mred\x1b[0m\x1b[201~",
		"\x03\x04\x1a\x7f\t", "\x1b]", "typed after Alt+]\x07", "\x1b]8;;https://a.example\x1b\\", "\x1bP1$r\x1b\\",
	}
	run := func(name string, frames []string) {
		locked, shell := &InputAbsorber{dropClipboard: true}, &InputAbsorber{}
		for i, f := range frames {
			got, want := string(locked.Filter([]byte(f))), string(shell.Filter([]byte(f)))
			if got != want {
				t.Errorf("%s call %d %q: locked %q, shell %q", name, i, f, got, want)
				return
			}
		}
	}
	run("key by key", keys)
	all := strings.Join(keys, "")
	run("one frame", []string{all})
	run("byte by byte", byteFrames(all))
}
