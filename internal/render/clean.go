package render

import (
	"html"
	"regexp"
	"strings"
	"unicode"
)

// escapes are the terminal sequences with a text of their own: CSI (colours, cursor), and OSC and
// its kin (the window's title, the clipboard) up to where they end, on one line. charRef is a
// character written as HTML writes it.
var (
	escapes = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b[\\]PX^_][^\x07\x1b\n]*(?:\x07|\x1b\\\\)")
	charRef = regexp.MustCompile(`&(?:#[0-9]+|#[xX][0-9a-fA-F]+);`)
)

// Clean is s without escape sequences and control characters, line breaks and tabs kept, so text
// from a note, which another machine or an agent may have written, cannot drive the terminal.
func Clean(s string) string {
	if !strings.ContainsFunc(s, control) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if control(r) {
			return -1
		}
		return r
	}, escapes.ReplaceAllString(s, ""))
}

// cleanRefs leaves out the references to control characters in markdown, which Glamour would turn
// into them: "&#27;" is an escape character. A code block nt draws shows them as written.
func cleanRefs(md string) string {
	return charRef.ReplaceAllStringFunc(md, func(ref string) string {
		if strings.ContainsFunc(html.UnescapeString(ref), control) {
			return ""
		}
		return ref
	})
}

// control reports a control character other than a line break and a tab, C1 included.
func control(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' }
