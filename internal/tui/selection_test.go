package tui_test

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/collie-agent/codex-tui/internal/tui"
)

func drag(t *testing.T, model tea.Model, from, to [2]int) tea.Model {
	t.Helper()
	before := model.View().Content
	if model.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatal("terminal mouse dragging is not enabled")
	}
	model = edit(t, model, tea.MouseClickMsg{X: from[0], Y: from[1], Button: tea.MouseLeft})
	model = edit(t, model, tea.MouseMotionMsg{X: to[0], Y: to[1], Button: tea.MouseLeft})
	if model.View().Content == before {
		t.Fatal("dragging did not visibly highlight the selection")
	}
	if ansi.Strip(model.View().Content) != ansi.Strip(before) {
		t.Fatal("highlighting changed visible text")
	}
	during := model.View().Content
	model = edit(t, model, tea.MouseReleaseMsg{X: to[0], Y: to[1], Button: tea.MouseLeft})
	if model.View().Content != during {
		t.Fatal("releasing the mouse lost the selection")
	}
	return model
}

func copySelection(t *testing.T, model tea.Model, want string) tea.Model {
	t.Helper()
	// Keep request-only tests isolated from the desktop clipboard.
	t.Setenv("PATH", t.TempDir())
	before := model.View().Content
	next, cmd := model.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("selection did not produce a clipboard request")
	}
	// Without clipboard helpers, the command falls back to the OSC 52 request.
	request := cmd()
	if !reflect.DeepEqual(request, tea.SetClipboard(want)()) {
		t.Fatalf("clipboard request = %q, want payload %q", request, want)
	}
	if !utf8.ValidString(want) || ansi.Strip(want) != want {
		t.Fatal("expected copy payload must be valid plain text")
	}
	if next.View().Content != before {
		t.Fatal("copy changed the selection or input")
	}
	return next
}

func TestSelectionCopyRegionsAndDirections(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to [2]int
		want     string
	}{
		{"input", [2]int{4, 7}, [2]int{12, 7}, "A中👩‍💻e\u0301B"},
		{"status", [2]int{2, 9}, [2]int{21, 9}, ""},
	} {
		for _, reverse := range []bool{false, true} {
			name := tc.name
			if reverse {
				name += " reverse"
			}
			t.Run(name, func(t *testing.T) {
				model := resize(t, tui.New("/项目"), 80, 10)
				model = edit(t, model, tea.PasteMsg{Content: "A中👩‍💻e\u0301B"})
				from, to := tc.from, tc.to
				if reverse {
					from, to = to, from
				}
				model = drag(t, model, from, to)
				model = copySelection(t, model, tc.want)
				// Hovering after release cannot change a committed selection.
				model = edit(t, model, tea.MouseMotionMsg{X: 50, Y: 5})
				copySelection(t, model, tc.want)
				_, cmd := model.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
				if cmd == nil {
					t.Fatal("Ctrl+D did not quit with selection")
				}
				if _, ok := cmd().(tea.QuitMsg); !ok {
					t.Fatal("Ctrl+D did not request exit")
				}
			})
		}
	}
}

func TestSelectionWideCellBoundaries(t *testing.T) {
	for _, tc := range []struct {
		text     string
		from, to int
		want     string
	}{
		{"A中B", 4, 5, "中B"}, // Starts on the second cell of 中.
		{"A中B", 2, 3, "A中"}, // Ends on the first cell of 中.
		{"A👩‍💻B", 4, 5, "👩‍💻B"},
		{"Ae\u0301B", 3, 4, "e\u0301B"},
		{"A🇨🇳B", 4, 5, "🇨🇳B"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			model := resize(t, tui.New("/workspace"), 40, 10)
			model = edit(t, model, tea.PasteMsg{Content: tc.text})
			model = drag(t, model, [2]int{tc.from + 2, 7}, [2]int{tc.to + 2, 7})
			copySelection(t, model, tc.want)
		})
	}
}

func TestSelectionClearingAndClamping(t *testing.T) {
	for _, change := range []tea.Msg{
		tea.MouseClickMsg{X: 4, Y: 1, Button: tea.MouseLeft},
		tea.KeyPressMsg{Code: 'x', Text: "x"},
		tea.KeyPressMsg{Code: tea.KeyLeft},
		tea.PasteMsg{Content: "new"},
		tea.WindowSizeMsg{Width: 20, Height: 5},
		tea.WindowSizeMsg{},
	} {
		model := resize(t, tui.New("/workspace"), 40, 10)
		model = drag(t, model, [2]int{3, 1}, [2]int{14, 1})
		model = edit(t, model, change)
		edit(t, model, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	}
	model := resize(t, tui.New("/workspace"), 20, 10)
	model = drag(t, model, [2]int{-10, -1}, [2]int{200, 100})
	copySelection(t, model, "\n\n\n\n\n\n\n› Ask Codex to d\n\n")
}

func TestSelectionCopiesVisibleScrolledInput(t *testing.T) {
	model := resize(t, tui.New("/workspace"), 20, 10)
	model = edit(t, model, tea.PasteMsg{Content: strings.Repeat("中文", 30) + "TAIL"})
	line := strings.Split(ansi.Strip(model.View().Content), "\n")[7]
	model = drag(t, model, [2]int{4, 7}, [2]int{17, 7})
	copySelection(t, model, strings.TrimRight(ansi.Cut(line, 4, 18), " "))
}

func TestCopyPreservesContentSpaces(t *testing.T) {
	for _, tc := range []struct {
		text string
		end  int
		want string
	}{
		{"A B", 3, "A "},
		{"A  ", 20, "A  "},
		{"  ", 20, "  "},
	} {
		for _, reverse := range []bool{false, true} {
			model := resize(t, tui.New("/workspace"), 40, 10)
			model = edit(t, model, tea.PasteMsg{Content: tc.text})
			from, to := [2]int{4, 7}, [2]int{tc.end + 2, 7}
			if reverse {
				from, to = to, from
			}
			model = drag(t, model, from, to)
			copySelection(t, model, tc.want)
		}
	}
}

func shiftClick(t *testing.T, model tea.Model, x, y int) tea.Model {
	t.Helper()
	model = edit(t, model, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: tea.ModShift})
	// Shift may be released before the mouse button.
	return edit(t, model, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestShiftClickExtendsMouseSelection(t *testing.T) {
	base, _ := toolModel(t, toolFrame("answer_delta", `{"text":"AB中CD\nE👩‍💻F"}`))
	const y = 2
	anchor := [2]int{3, y} // B
	model := drag(t, base, anchor, [2]int{4, y})
	for _, step := range []struct {
		x, y int
		want string
	}{
		{7, y, "B中CD"},
		{4, y + 1, "B中CD\nE👩‍💻"},
		{5, y, "B中"},
		{2, y, "AB"},
	} {
		model = shiftClick(t, model, step.x, step.y)
		want := drag(t, base, anchor, [2]int{step.x, step.y})
		if model.View().Content != want.View().Content {
			t.Fatalf("Shift+click at (%d,%d) did not highlight %q", step.x, step.y, step.want)
		}
		model = copySelection(t, model, step.want)
	}
}

func TestShiftClickRemembersAnchorUntilLayoutChanges(t *testing.T) {
	model := resize(t, tui.New("/workspace"), 40, 10)
	model = edit(t, model, tea.PasteMsg{Content: "ABCDE"})
	y := model.View().Cursor.Y
	model = drag(t, model, [2]int{6, y}, [2]int{4, y})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeftShift, Mod: tea.ModShift})
	model = copySelection(t, model, "ABC")
	model = shiftClick(t, model, 6, y)
	model = edit(t, model, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	model = shiftClick(t, model, 8, y)
	model = copySelection(t, model, "CDE")
	model = resize(t, model, 35, 10)
	model = shiftClick(t, model, 4, y)
	model = edit(t, model, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	model = shiftClick(t, model, 5, y)
	copySelection(t, model, "AB")
}

func TestShiftClickOnToolOnlyExtendsSelection(t *testing.T) {
	model, _ := toolModel(t,
		toolFrame("answer_delta", `{"text":"answer"}`),
		toolFrame("tool_call", `{"call_id":"a","name":"read_file","arguments":{"path":"a.txt"}}`),
	)
	before := visible(model)
	model = drag(t, model, [2]int{2, 2}, [2]int{4, 2})
	for y, row := range strings.Split(before, "\n") {
		if i := strings.Index(row, "+ expand"); i >= 0 {
			x := ansi.StringWidth(row[:i])
			model = shiftClick(t, model, x, y)
			if visible(model) != before {
				t.Fatal("Shift+click expanded a tool while selecting")
			}
			return
		}
	}
	t.Fatal("no tool toggle")
}
