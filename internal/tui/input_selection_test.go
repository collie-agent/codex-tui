package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/collie-agent/codex-tui/internal/tui"
)

func TestShiftSelectionReversesAcrossAnchor(t *testing.T) {
	model := resize(t, tui.New("/workspace"), 40, 10)
	model = edit(t, model, tea.PasteMsg{Content: "中e\u0301👩‍💻B"})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft})
	before := model.View().Content
	for _, step := range []struct {
		code rune
		want string
	}{
		{tea.KeyLeft, "👩‍💻"},
		{tea.KeyLeft, "e\u0301👩‍💻"},
		{tea.KeyRight, "👩‍💻"},
		{tea.KeyRight, ""},
		{tea.KeyRight, "B"},
	} {
		model = edit(t, model, tea.KeyPressMsg{Code: step.code, Mod: tea.ModShift})
		after := model.View().Content
		if (after == before) != (step.want == "") || ansi.Strip(after) != ansi.Strip(before) {
			t.Fatalf("unexpected highlighting for %q", step.want)
		}
		if step.want == "" {
			model = edit(t, model, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		} else {
			model = copySelection(t, model, step.want)
		}
	}
}

func TestDraftSelectionEditing(t *testing.T) {
	base := resize(t, tui.New("/workspace"), 40, 10)
	base = edit(t, base, tea.PasteMsg{Content: "A中👩‍💻B"})
	base = edit(t, base, tea.KeyPressMsg{Code: tea.KeyLeft})
	for range 2 {
		base = edit(t, base, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift})
	}
	for _, tc := range []struct {
		msg  tea.Msg
		want string
		x    int
	}{
		{tea.KeyPressMsg{Code: 'x', Text: "x"}, "AxB", 6},
		{tea.PasteMsg{Content: "a\nb"}, "Aa bB", 8},
		{tea.KeyPressMsg{Code: tea.KeyBackspace}, "AB", 5},
		{tea.KeyPressMsg{Code: tea.KeyDelete}, "AB", 5},
		{tea.KeyPressMsg{Code: tea.KeyLeft}, "A中👩‍💻B", 5},
		{tea.KeyPressMsg{Code: tea.KeyRight}, "A中👩‍💻B", 9},
		{tea.KeyPressMsg{Code: tea.KeyEscape}, "A中👩‍💻B", 5},
	} {
		model := edit(t, base, tc.msg)
		if got := inputLine(t, model); got != "› "+tc.want || model.View().Cursor.X != tc.x {
			t.Fatalf("after %v got %q at %d, want %q at %d", tc.msg, got, model.View().Cursor.X, tc.want, tc.x)
		}
		edit(t, model, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	}
}

func TestShiftSelectionAcrossWrappedAndExplicitLines(t *testing.T) {
	model := resize(t, tui.New("/workspace"), 14, 6)
	model = edit(t, model, tea.PasteMsg{Content: "abcdefgABCDEFG"})
	model = edit(t, model, tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	model = edit(t, model, tea.PasteMsg{Content: "中"})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift})
	model = copySelection(t, model, "CDEFG\n中")
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift})
	model = copySelection(t, model, "cdefgABCDEFG\n中")
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift})
	model = resize(t, model, 50, 10)
	model = copySelection(t, model, "CDEFG\n中")
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if got := inputLine(t, model); got != "› abcdefgAB" {
		t.Fatalf("after deleting across rows got %q", got)
	}
}

func TestCommandNavigationAndSelection(t *testing.T) {
	for _, cmd := range []tea.KeyMod{tea.ModSuper, tea.ModMeta} {
		model := resize(t, tui.New("/workspace"), 14, 12)
		model = edit(t, model, tea.PasteMsg{Content: "abcdefgABCDEFG12"})
		model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyUp})
		model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: cmd})
		model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyRight, Mod: cmd | tea.ModShift})
		model = copySelection(t, model, "ABCDEFG")
		model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyDown, Mod: cmd | tea.ModShift})
		model = copySelection(t, model, "ABCDEFG12")
		model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyUp, Mod: cmd | tea.ModShift})
		model = copySelection(t, model, "abcdefg")
		model = edit(t, model, tea.KeyPressMsg{Code: 'a', Mod: cmd})
		model = copySelection(t, model, "abcdefgABCDEFG12")
		model = edit(t, model, tea.KeyPressMsg{Code: 'Z', Text: "Z", Mod: tea.ModShift})
		if got := inputLine(t, model); got != "› Z" {
			t.Fatalf("typing over Cmd+A got %q", got)
		}
	}
}

func TestMacLineEditing(t *testing.T) {
	model := resize(t, tui.New("/workspace"), 40, 10)
	model = edit(t, model, tea.PasteMsg{Content: "first"})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	model = edit(t, model, tea.PasteMsg{Content: "second!"})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyBackspace, Mod: tea.ModSuper})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyHome, Mod: tea.ModShift})
	copySelection(t, model, "first\n")
}

func TestOptionWordEditing(t *testing.T) {
	model := resize(t, tui.New("/workspace"), 40, 10)
	model = edit(t, model, tea.PasteMsg{Content: "one  cafe\u0301 中文"})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt | tea.ModShift})
	model = copySelection(t, model, "cafe\u0301 ")
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt | tea.ModShift})
	model = copySelection(t, model, "one  cafe\u0301 ")
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModAlt | tea.ModShift})
	model = copySelection(t, model, "  cafe\u0301 ")
	model = edit(t, model, tea.KeyPressMsg{Code: 'f', Mod: tea.ModAlt})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyDelete, Mod: tea.ModAlt})
	if got := inputLine(t, model); got != "› one  cafe\u0301" {
		t.Fatalf("Option+Delete got %q", got)
	}
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyBackspace, Mod: tea.ModAlt})
	model = edit(t, model, tea.KeyPressMsg{Code: 'b', Mod: tea.ModAlt})
	model = edit(t, model, tea.KeyPressMsg{Code: '!', Text: "!"})
	if got := inputLine(t, model); got != "› !one" {
		t.Fatalf("Option+Backspace and Esc b got %q", got)
	}
}

func TestShiftSelectionHighlightsExplicitBreak(t *testing.T) {
	model := resize(t, tui.New("/workspace"), 40, 10)
	model = edit(t, model, tea.PasteMsg{Content: "one"})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	before := model.View().Content
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift})
	after := model.View().Content
	if before == after || ansi.Strip(before) != ansi.Strip(after) {
		t.Fatal("selecting only a newline should highlight the end of the row")
	}
	copySelection(t, model, "\n")
}

func TestShiftVerticalSelectionReachesDraftEdges(t *testing.T) {
	model := resize(t, tui.New("/workspace"), 40, 10)
	model = edit(t, model, tea.PasteMsg{Content: "A中B"})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift})
	model = copySelection(t, model, "A中")
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift})
	copySelection(t, model, "B")
}
