package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Apply presentation after wrapping. Plain row text remains the source of
// truth for selection, scrolling and tool hit testing.
func styleOutput(row outputRow, text string) string {
	base := lipgloss.NewStyle().Background(lipgloss.Color(background)).Foreground(lipgloss.Color(foreground))
	if row.toggle != nil || strings.HasPrefix(text, "• Working (") || strings.HasPrefix(text, "Worked for ") || strings.HasPrefix(text, "Interrupted after ") {
		return base.Foreground(lipgloss.Color(muted)).Render(text)
	}
	if strings.HasPrefix(text, "Error:") {
		return base.Foreground(lipgloss.Color(errorRed)).Render(text)
	}
	prefix, rest := "", text
	if row.accentEnd > 0 {
		prefix = base.Foreground(lipgloss.Color(row.accentColor)).Render(text[:row.accentEnd])
		rest = text[row.accentEnd:]
	}
	rest = base.Render(rest)
	for _, status := range []struct{ label, color string }{{"[failed]", errorRed}, {"[running]", muted}, {"[completed]", commandGreen}} {
		rest = strings.ReplaceAll(rest, status.label, base.Foreground(lipgloss.Color(status.color)).Render(status.label))
	}
	return prefix + rest
}

func (in lineInput) renderRow(prefix string, row inputRow) string {
	style := lipgloss.NewStyle().Background(lipgloss.Color(inputBackground)).Foreground(lipgloss.Color(foreground))
	start, end := in.selection()
	// An explicit newline owns the spare cell after the last glyph. Soft
	// wraps have no corresponding character in the draft.
	newline := start <= row.end && row.end < end && in.text[row.end] == '\n'
	start, end = max(start, row.start), min(end, row.end)
	if start >= end && !newline {
		return style.Render(prefix + in.text[row.start:row.end])
	}
	selected := in.text[start:end]
	if newline {
		selected += " "
	}
	return style.Render(prefix+in.text[row.start:start]) +
		selectionStyle.Render(selected) + style.Render(in.text[end:row.end])
}
