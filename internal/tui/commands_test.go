package tui_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/collie-agent/codex-tui/internal/tui"
)

func TestSlashMenuNewConversationClearsScreen(t *testing.T) {
	requests := make(chan map[string]string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			requests <- body
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"task_id":"created"}`)
			return
		}
		info, _ := json.Marshal(map[string]string{"ID": "info", "Type": "task_info", "Delta": `{"conv_id":"conv-1"}`})
		answer, _ := json.Marshal(map[string]string{"ID": "a1", "Type": "answer_delta", "Delta": `{"text":"old answer"}`})
		fmt.Fprintf(w, "data: %s\n\ndata: %s\n\n%s", info, answer, event("task_completed", ""))
	}))
	defer server.Close()
	var model tea.Model = resize(t, tui.NewWithTask("/work", tui.TaskOptions{ServerURL: server.URL}), 120, 20)
	defer func() { model.(tui.Model).Close() }()
	model, _ = model.Update(tea.PasteMsg{Content: "old task"})
	model, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	model, cmd = model.Update(receive(t, cmd))
	if body := <-requests; body["input"] != "old task" {
		t.Fatalf("first request: %#v", body)
	}
	for range 4 {
		model, cmd = model.Update(receive(t, cmd))
	}
	view := ansi.Strip(model.View().Content)
	if !strings.Contains(view, "old answer") || !strings.Contains(view, "Conversation conv-1") {
		t.Fatalf("completed task missing from view: %s", view)
	}
	// Typing "/" opens the menu directly above the input row.
	model, _ = model.Update(tea.PasteMsg{Content: "/"})
	rows := strings.Split(ansi.Strip(model.View().Content), "\n")
	menuRow, inputRow := -1, -1
	for i, text := range rows {
		if strings.Contains(text, "/new") && strings.Contains(text, "start new conversation") {
			menuRow = i
		}
		if strings.Contains(text, "› /") {
			inputRow = i
		}
	}
	if menuRow < 0 || inputRow < 0 || menuRow != inputRow-1 {
		t.Fatalf("menu not directly above input (menu=%d input=%d): %s", menuRow, inputRow, strings.Join(rows, "\n"))
	}
	// Selecting the entry clears the screen without creating a task.
	model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("selecting /new issued a command")
	}
	select {
	case body := <-requests:
		t.Fatalf("/new submitted a task: %#v", body)
	default:
	}
	view = ansi.Strip(model.View().Content)
	if strings.Contains(view, "old answer") || strings.Contains(view, "old task") || strings.Contains(view, "Conversation conv-1") || !strings.Contains(view, "Ask Codex to do anything") {
		t.Fatalf("new conversation kept old screen: %s", view)
	}
	// The next submission starts a fresh conversation (no conv_id).
	model, _ = model.Update(tea.PasteMsg{Content: "fresh"})
	model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	model, _ = model.Update(receive(t, cmd))
	if body := <-requests; len(body) != 2 || body["input"] != "fresh" || body["workspace"] != "/work" {
		t.Fatalf("new conversation request: %#v", body)
	}
}
