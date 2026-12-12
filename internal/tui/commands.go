package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// slashCommand is one entry of the command menu shown above the input.
type slashCommand struct{ name, description string }

// The catalogue is shared by rendering and selection, so both always agree
// on which commands exist and how they are filtered.
var slashCommands = []slashCommand{{"/new", "start new conversation"}}

// commandMatches filters the catalogue by the current slash draft. A non-slash
// draft (or a read-only reader) never opens the menu.
func (m Model) commandMatches() []slashCommand {
	draft := m.input.text
	if m.readOnly || !strings.HasPrefix(draft, "/") {
		return nil
	}
	var matches []slashCommand
	for _, command := range slashCommands {
		if strings.HasPrefix(command.name, draft) {
			matches = append(matches, command)
		}
	}
	return matches
}

// startNewConversation cancels in-flight work and rebuilds the reading state
// through the constructor, so no task output or conversation identity can
// leak into the new conversation. Connection settings survive the reset.
func (m Model) startNewConversation() (tea.Model, tea.Cmd) {
	m.Close()
	fresh := New(m.workspace)
	fresh.width, fresh.height = m.width, m.height
	fresh.options = m.options
	fresh.options.TaskID, fresh.options.ConversationID = "", ""
	return fresh, nil
}
