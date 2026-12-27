package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// lineInput keeps the caret on a grapheme boundary, so deleting a character
// never leaves half a Chinese character, combining sequence, or emoji behind.
type lineInput struct {
	text               string
	caret              int // byte offset
	anchor             int // fixed byte offset while Shift moves the caret
	selecting          bool
	goalColumn         int
	vertical, atRowEnd bool
	pendingKillEnd     int // suffix end plus one, or zero when there is no pending suffix
}

// Draft offsets survive soft wrapping, resizing and scrolling off screen.
func (in lineInput) selection() (int, int) {
	if !in.selecting {
		return in.caret, in.caret
	}
	return min(in.anchor, in.caret), max(in.anchor, in.caret)
}

func (in lineInput) previous() int {
	for start := 0; start < in.caret; {
		cluster, _ := ansi.FirstGraphemeCluster(in.text[start:], ansi.GraphemeWidth)
		end := start + len(cluster)
		if end >= in.caret {
			return start
		}
		start = end
	}
	return 0
}

func (in lineInput) next() int {
	cluster, _ := ansi.FirstGraphemeCluster(in.text[in.caret:], ansi.GraphemeWidth)
	return in.caret + len(cluster)
}

// Scan graphemes once in either case. Walking backwards with previous()
// for each character would repeatedly rescan the entire prefix.
func (in lineInput) wordBoundary(backward bool) int {
	pos, limit := in.caret, len(in.text)
	if backward {
		pos, limit = 0, in.caret
	}
	start := 0
	inWord := false
	for pos < limit {
		cluster, _ := ansi.FirstGraphemeCluster(in.text[pos:limit], ansi.GraphemeWidth)
		r, _ := utf8.DecodeRuneInString(cluster)
		word := r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
		if !word && inWord && !backward {
			return pos
		}
		if !unicode.IsSpace(r) && (!inWord || !word) {
			start = pos
			if !word && !backward {
				return pos + len(cluster)
			}
		}
		inWord = word
		pos += len(cluster)
	}
	if backward {
		return start
	}
	return limit
}

func (in *lineInput) insert(text string) {
	in.pendingKillEnd = 0
	// Pasted line separators stay spaces, and terminal controls never reach rendering.
	text = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t', '\u2028', '\u2029':
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
	in.insertDraft(text)
}

func (in *lineInput) insertDraft(text string) {
	if text == "" {
		return
	}
	start, end := in.selection()
	in.replace(start, end, text)
}

func (in *lineInput) replace(start, end int, text string) {
	in.pendingKillEnd = 0
	in.selecting = false
	in.vertical, in.atRowEnd = false, false
	in.text = in.text[:start] + text + in.text[end:]
	in.caret = start + len(text)
	// Editing can join adjacent graphemes (for example a combining mark).
	in.alignCaret()
}

func (in *lineInput) deleteSelection() bool {
	start, end := in.selection()
	if start == end {
		return false
	}
	in.replace(start, end, "")
	return true
}

func (in *lineInput) alignCaret() {
	end := 0
	for end < in.caret {
		cluster, _ := ansi.FirstGraphemeCluster(in.text[end:], ansi.GraphemeWidth)
		end += len(cluster)
	}
	in.caret = end
}

type inputRow struct{ start, end int }

type wrappedInput struct {
	rows             []inputRow
	prefix           string
	caretRow, column int
}

func (in lineInput) wrap(width int) wrappedInput {
	// Drop the prompt before it crowds out a double-width grapheme.
	prefix := ansi.Truncate("› ", max(0, width-2), "")
	// Reserve an insertion cell so a caret at a soft line end is visible.
	available := width - ansi.StringWidth(prefix)
	limit := max(1, available-1)
	w := wrappedInput{prefix: prefix}
	start, col := 0, 0
	// Use the renderer's grapheme boundaries and cell widths throughout editing.
	for pos := 0; pos < len(in.text); {
		cluster, cells := ansi.FirstGraphemeCluster(in.text[pos:], ansi.GraphemeWidth)
		end := pos + len(cluster)
		// A glyph may consume every available cell on a tiny screen.
		// Its trailing insertion point belongs at column zero of the next row.
		if col > 0 && col >= available {
			w.rows = append(w.rows, inputRow{start, pos})
			start, col = pos, 0
		}
		if cluster == "\n" {
			w.rows = append(w.rows, inputRow{start, pos})
			start, col = end, 0
			pos = end
			continue
		}
		if col > 0 && col+cells > limit {
			w.rows = append(w.rows, inputRow{start, pos})
			start, col = pos, 0
		}
		col += cells
		pos = end
	}
	if col > 0 && col >= available {
		w.rows = append(w.rows, inputRow{start, len(in.text)})
		start = len(in.text)
	}
	w.rows = append(w.rows, inputRow{start, len(in.text)})
	for i, r := range w.rows {
		// Both sides of a soft break share a byte offset. Keep the side
		// chosen by line-end or vertical navigation until the next edit.
		if in.caret < r.end || i == len(w.rows)-1 || (in.caret == r.end && (in.atRowEnd || w.rows[i+1].start > r.end)) {
			column := ansi.StringWidth(in.text[r.start:in.caret])
			if column > 0 && column >= available && i+1 < len(w.rows) {
				continue
			}
			w.caretRow = i
			w.column = column
			break
		}
	}
	return w
}

// Keep one layout for the current draft and width. Rendering, viewport geometry
// and the terminal cursor all read the same immutable rows.
type inputLayoutCache struct {
	input   lineInput
	width   int
	wrapped wrappedInput
}

func (m Model) wrappedInput() wrappedInput {
	width := m.contentWidth()
	cache := m.inputCache
	if cache == nil {
		return m.input.wrap(width)
	}
	if cache.wrapped.rows == nil || cache.width != width || cache.input != m.input {
		*cache = inputLayoutCache{input: m.input, width: width, wrapped: m.input.wrap(width)}
	}
	return cache.wrapped
}

func (in *lineInput) resetVertical() { in.vertical = false }

func (in *lineInput) delete(key string) {
	if in.deleteSelection() {
		return
	}
	switch key {
	case "backspace":
		in.replace(in.previous(), in.caret, "")
	case "delete":
		in.replace(in.caret, in.next(), "")
	case "alt+backspace":
		in.replace(in.wordBoundary(true), in.caret, "")
	case "alt+delete":
		in.replace(in.caret, in.wordBoundary(false), "")
	}
}

func (in *lineInput) selectAll() {
	in.pendingKillEnd = 0
	in.vertical, in.atRowEnd = false, false
	in.anchor, in.caret = 0, len(in.text)
	in.selecting = in.caret != 0
}

func (in *lineInput) move(key string, extend bool, w wrappedInput) {
	in.pendingKillEnd = 0
	start, end := in.selection()
	if extend && !in.selecting {
		in.anchor = in.caret
	}
	if key != "up" && key != "down" {
		in.vertical, in.atRowEnd = false, false
	}
	switch key {
	case "left":
		if !extend && start < end {
			in.caret = start
		} else {
			in.caret = in.previous()
		}
	case "right":
		if !extend && start < end {
			in.caret = end
		} else {
			in.caret = in.next()
		}
	case "alt+left", "alt+right":
		in.caret = in.wordBoundary(key == "alt+left")
	case "home":
		in.caret = 0
	case "end":
		in.caret = len(in.text)
	case "ctrl+a":
		in.caret = w.rows[w.caretRow].start
	case "ctrl+e":
		in.caret = w.rows[w.caretRow].end
		in.atRowEnd = true
	case "up", "down":
		if !in.vertical {
			in.goalColumn = w.column
		}
		in.vertical = true
		target := w.caretRow + 1
		if key == "up" {
			target = w.caretRow - 1
		}
		if target < 0 || target >= len(w.rows) {
			// Shift+Up/Down can still select the remaining partial row.
			if extend {
				in.caret = 0
				if target >= len(w.rows) {
					in.caret = len(in.text)
				}
				in.atRowEnd = false
			}
			break
		}
		row := w.rows[target]
		in.caret = row.start
		col := 0
		for in.caret < row.end {
			cluster, cells := ansi.FirstGraphemeCluster(in.text[in.caret:row.end], ansi.GraphemeWidth)
			col += cells
			if col > in.goalColumn {
				break
			}
			in.caret += len(cluster)
		}
		in.atRowEnd = in.caret == row.end
	}
	in.selecting = extend && in.anchor != in.caret
}

func (in *lineInput) killLine(key string, w wrappedInput) {
	if in.deleteSelection() {
		return
	}
	row := w.rows[w.caretRow]
	pendingKillEnd := in.pendingKillEnd - 1
	in.pendingKillEnd = 0
	switch key {
	case "ctrl+u":
		if row.start == in.caret {
			return
		}
		// Keep the original suffix boundary for an immediate Ctrl+K.
		// Reflow can pull unrelated text into the current row.
		suffixEnd := row.end - (in.caret - row.start)
		in.replace(row.start, in.caret, "")
		in.pendingKillEnd = suffixEnd + 1
	case "ctrl+k":
		end := row.end
		if pendingKillEnd >= 0 {
			// The first deletion can join graphemes across the splice.
			// Stop at the last whole grapheme within the original suffix.
			end = in.caret
			for end < pendingKillEnd {
				cluster, _ := ansi.FirstGraphemeCluster(in.text[end:], ansi.GraphemeWidth)
				if end+len(cluster) > pendingKillEnd {
					break
				}
				end += len(cluster)
			}
		}
		if in.caret == end {
			return
		}
		// An emptied row still owns its leading insertion point when
		// the next row reflows into that position.
		atRowEnd := in.caret != row.start
		in.replace(in.caret, end, "")
		in.atRowEnd = atRowEnd
	}
}

func (w wrappedInput) window(height int) (first, end, padding int) {
	// On short terminals, trade padding for a second editing row where possible.
	capacity := min(len(w.rows), max(min(2, height), height-2))
	first = max(0, w.caretRow-capacity+1)
	return first, first + capacity, (height - capacity) / 2
}
