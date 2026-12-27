package tui_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/collie-agent/codex-tui/internal/tui"
)

func TestCtrlCCopiesSelectionToSystemClipboard(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux clipboard integration")
	}
	dir := t.TempDir()
	destination := filepath.Join(dir, "clipboard")
	// A controlled clipboard executable exercises the actual Ctrl+C command
	// without changing the developer's clipboard or requiring a display server.
	script := "#!/bin/sh\n[ \"$1 $2\" = \"-selection clipboard\" ] || exit 1\n/bin/cat > \"$COPY_TEST_DESTINATION\"\n"
	if err := os.WriteFile(filepath.Join(dir, "xclip"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", ":test")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("COPY_TEST_DESTINATION", destination)
	model := resize(t, tui.New("/项目"), 80, 10)
	model = edit(t, model, tea.PasteMsg{Content: "/项目"})
	model = drag(t, model, [2]int{4, 7}, [2]int{8, 7})
	_, cmd := model.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("missing copy command")
	}
	cmd()
	got, err := os.ReadFile(destination)
	if err != nil {
		t.Fatalf("Ctrl+C did not reach system clipboard: %v", err)
	}
	if string(got) != "/项目" {
		t.Fatalf("clipboard = %q", got)
	}
}

func TestCommandCopyAndCut(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	model := resize(t, tui.New("/workspace"), 40, 10)
	model = edit(t, model, tea.PasteMsg{Content: "A中B"})
	model = edit(t, model, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift})
	check := func(key rune, want string) {
		t.Helper()
		var cmd tea.Cmd
		model, cmd = model.Update(tea.KeyPressMsg{Code: key, Mod: tea.ModSuper})
		if cmd == nil || cmd() != tea.SetClipboard(want)() {
			t.Fatalf("Cmd+%c did not copy %q", key, want)
		}
	}
	check('c', "B")
	check('x', "B")
	if got := inputLine(t, model); got != "› A中" {
		t.Fatalf("after cutting got %q", got)
	}
	model = edit(t, model, tea.KeyPressMsg{Code: 'a', Mod: tea.ModSuper})
	model = drag(t, model, [2]int{5, 7}, [2]int{6, 7})
	check('c', "中")
}

func TestCommandPasteOnMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS clipboard integration")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pbpaste"), []byte("#!/bin/sh\nprintf 'a\\nb'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	model := resize(t, tui.New("/workspace"), 40, 10)
	model = edit(t, model, tea.PasteMsg{Content: "replace me"})
	model = edit(t, model, tea.KeyPressMsg{Code: 'a', Mod: tea.ModSuper})
	model, cmd := model.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModSuper})
	if cmd == nil {
		t.Fatal("Cmd+V did not request paste")
	}
	model = edit(t, model, cmd())
	if got := inputLine(t, model); got != "› a b" {
		t.Fatalf("after paste got %q", got)
	}
}
