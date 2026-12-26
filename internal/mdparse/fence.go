package mdparse

import "strings"

// Fence follows a note's fenced code blocks as its lines are read from the top. The zero value is
// ready to use, outside a block.
type Fence struct {
	mark byte // ` or ~, 0 outside a block
	n    int  // how many of them opened it
}

// Code reads the next line and says whether it belongs to a fenced code block, the fence lines
// included. A block ends, as on GitHub, only at a line of the character that opened it, at least
// as many of them, and nothing after them; so a shorter fence, or one that names a language, is
// code. A line that starts with ``` and has another backtick later is inline code, not a fence.
func (f *Fence) Code(line string) bool {
	t := strings.TrimSpace(line)
	n := 0
	for n < len(t) && (t[n] == '`' || t[n] == '~') && t[n] == t[0] {
		n++
	}
	if f.mark != 0 {
		if n >= f.n && t[0] == f.mark && n == len(t) {
			*f = Fence{}
		}
		return true
	}
	if n < 3 || t[0] == '`' && strings.Contains(t[n:], "`") {
		return false
	}
	*f = Fence{mark: t[0], n: n}
	return true
}

// Close is the line that ends the block the fence is in, "" outside one.
func (f *Fence) Close() string { return strings.Repeat(string(f.mark), f.n) }

// Code says for each line whether it belongs to a fenced code block. A fence that never closes
// is no fence here: a heading under it still starts its section, so what nt adds to a section
// lands in it, and not in a second one at the end of the file on every write.
func Code(lines []string) []bool {
	out := make([]bool, len(lines))
	var f Fence
	open := 0
	for i, l := range lines {
		was := f.mark
		if out[i] = f.Code(l); was == 0 && f.mark != 0 {
			open = i
		}
	}
	if f.mark != 0 {
		clear(out[open:])
	}
	return out
}
