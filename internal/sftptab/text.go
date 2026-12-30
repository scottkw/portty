package sftptab

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

const (
	maxText = 500_000 // bytes; typing gets slow beyond (31-RESULTS.md, fact big-text)
	maxLine = 100_000 // characters
	bom     = "\uFEFF"
)

// textForm is what of a text file the page doesn't get: it has LF alone, and no mark.
type textForm struct{ crlf, bom bool }

// bytes is text as it goes into the file.
func (f textForm) bytes(text string) []byte {
	if f.crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if f.bom {
		text = bom + text
	}
	return []byte(text)
}

// readText is data for the editor, or the code of why the editor doesn't get it: it could not give
// back the same bytes, or not keep up.
func readText(data []byte) (text string, form textForm, code string) {
	switch {
	case bytes.IndexByte(data, 0) >= 0:
		return "", form, "not_viewable"
	case !utf8.Valid(data):
		return "", form, "not_utf8"
	case len(data) > maxText:
		return "", form, "text_too_large"
	}
	text, form.bom = strings.CutPrefix(string(data), bom)
	pairs := strings.Count(text, "\r\n")
	if strings.Count(text, "\r") != pairs || pairs > 0 && strings.Count(text, "\n") != pairs {
		return "", form, "mixed_lines"
	}
	form.crlf = pairs > 0
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for line := range strings.SplitSeq(text, "\n") {
		if utf8.RuneCountInString(line) > maxLine {
			return "", form, "long_line"
		}
	}
	if !bytes.Equal(form.bytes(text), data) {
		return "", form, "not_utf8"
	}
	return text, form, ""
}
