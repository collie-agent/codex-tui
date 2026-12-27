package tui

import tea "charm.land/bubbletea/v2"

// Terminals report Command as Super (Kitty) or Meta (xterm). Strip Shift
// only for movement so the same destinations drive navigation and selection.
func keyBinding(msg tea.KeyPressMsg) string {
	if msg.Mod.Contains(tea.ModMeta) {
		msg.Mod = msg.Mod&^tea.ModMeta | tea.ModSuper
	}
	motion := msg
	motion.Mod &^= tea.ModShift
	switch key := motion.Keystroke(); key {
	case "left", "right", "up", "down", "home", "end", "ctrl+a", "ctrl+e":
		return key
	case "super+left":
		return "ctrl+a"
	case "super+right":
		return "ctrl+e"
	case "super+up":
		return "home"
	case "super+down":
		return "end"
	// macOS terminal profiles also send Esc b / Esc f for Option+arrows.
	case "alt+left", "alt+b", "ctrl+left":
		return "alt+left"
	case "alt+right", "alt+f", "ctrl+right":
		return "alt+right"
	}
	switch key := msg.Keystroke(); key {
	case "super+c":
		return "ctrl+c"
	case "super+backspace":
		return "ctrl+u"
	case "super+delete":
		return "ctrl+k"
	case "alt+d":
		return "alt+delete"
	case "shift+enter", "alt+enter":
		return "ctrl+j"
	default:
		return key
	}
}
