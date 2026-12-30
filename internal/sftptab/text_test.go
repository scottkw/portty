package sftptab

// Phase 31 (FILE-07): text that the built-in editor gives back as it was, byte for byte, or doesn't get.

import (
	"strings"
	"testing"
)

func TestText_Read(t *testing.T) {
	t.Parallel()
	const mark = "\uFEFF"
	for name, c := range map[string]struct {
		data, text string
		form       textForm
	}{
		"nothing":                {"", "", textForm{}},
		"LF":                     {"a\nb\n", "a\nb\n", textForm{}},
		"CRLF":                   {"a\r\nb\r\n", "a\nb\n", textForm{crlf: true}},
		"no final newline":       {"a\nb", "a\nb", textForm{}},
		"CRLF, no final newline": {"a\r\nb", "a\nb", textForm{crlf: true}},
		"only newlines":          {"\n\n\n", "\n\n\n", textForm{}},
		"only CRLF":              {"\r\n\r\n", "\n\n", textForm{crlf: true}},
		"a mark":                 {mark + "a\r\n", "a\n", textForm{crlf: true, bom: true}},
		"nothing but a mark":     {mark, "", textForm{bom: true}},
		"a second mark inside":   {mark + mark + "a" + mark, mark + "a" + mark, textForm{bom: true}},
		"a line separator":       {"a\u2028b\u2029c\u0085d\n", "a\u2028b\u2029c\u0085d\n", textForm{}},
		"at the limit":           {strings.Repeat("é\n", maxText/3) + "ab", strings.Repeat("é\n", maxText/3) + "ab", textForm{}},
		"100,000 emoji in line":  {strings.Repeat("😀", maxLine) + "\r\nb", strings.Repeat("😀", maxLine) + "\nb", textForm{crlf: true}},
	} {
		text, form, code := readText([]byte(c.data))
		if code != "" || text != c.text || form != c.form {
			t.Errorf("%s: %.20q, %+v, %q", name, text, form, code)
		}
		if back := string(form.bytes(text)); back != c.data {
			t.Errorf("%s: %.20q came back", name, back)
		}
	}
}

func TestText_Refuse(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", maxLine+1)
	for name, c := range map[string]struct{ data, code string }{
		"Latin-1":                       {"caf\xe9\n", "not_utf8"},
		"UTF-16 with a mark":            {"\xff\xfea\x00b\x00", "not_viewable"},
		"UTF-16 without":                {"a\x00b\x00", "not_viewable"},
		"half a surrogate pair":         {"\xed\xa0\x80", "not_utf8"},
		"old Mac line endings":          {"a\rb\r", "mixed_lines"},
		"a lone CR":                     {"a\nb\rc\n", "mixed_lines"},
		"a lone CR among CRLF":          {"a\r\nb\rc\r\n", "mixed_lines"},
		"LF and CRLF":                   {"a\nb\r\n", "mixed_lines"},
		"a CR too many":                 {"a\r\r\n", "mixed_lines"},
		"a long line":                   {long, "long_line"},
		"a long line in the middle":     {"a\r\n" + long + "\r\nb", "long_line"},
		"too large":                     {strings.Repeat("a\n", maxText/2) + "b", "text_too_large"},
		"too large, but no UTF-8 first": {strings.Repeat("a\n", maxText/2) + "\xe9", "not_utf8"},
		"too large before mixed lines":  {strings.Repeat("a\n", maxText/2) + "\r", "text_too_large"},
	} {
		if text, _, code := readText([]byte(c.data)); code != c.code || text != "" {
			t.Errorf("%s: %q, %.20q", name, code, text)
		}
	}
}

func FuzzText(f *testing.F) {
	for _, s := range []string{"", "a\r\nb", "a\nb\r\n", "\uFEFF\uFEFF\r\n", "\r", "a\u2028\r\n", "\xe9", "\x00"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		text, form, code := readText(data)
		if code != "" {
			return
		}
		if strings.Contains(text, "\r") {
			t.Errorf("the page gets a CR: %q", text)
		}
		if back := form.bytes(text); string(back) != string(data) {
			t.Errorf("%q came back as %q", data, back)
		}
	})
}
