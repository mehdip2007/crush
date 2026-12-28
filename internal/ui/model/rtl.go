package model

import (
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/rtl"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// editorPromptWidth is the width every editor prompt is padded to, so the
// text of every row starts at the same column.
const editorPromptWidth = 4

// applyRTLMode turns the ordering of right-to-left text on or off for the
// configured mode and the terminal. Auto mode leaves the text alone on a
// terminal known to order it itself, which would undo Crush's ordering; a
// terminal is told apart by its environment and, once it has answered, by
// its version. The chat is rendered again when the setting changes, as its
// cached text was laid out under the old one. The returned command tells the
// terminal about the change.
func (m *UI) applyRTLMode() tea.Cmd {
	mode := config.RTLAuto
	if opts := m.com.Config().Options; opts != nil {
		mode = opts.TUI.RTLModeValue()
	}
	on := mode == config.RTLOn
	if mode == config.RTLAuto {
		getenv := os.Getenv
		if len(m.caps.Env) > 0 {
			getenv = m.caps.Env.Getenv
		}
		on = !rtl.TerminalBidi(getenv, m.caps.TerminalVersion)
	}
	if on == rtl.Enabled() {
		return nil
	}
	rtl.SetEnabled(on)
	m.chat.Restyle()
	m.invalidateFrames()
	return rtlTerminalCmd()
}

// rtlReapplyMsg asks for the terminal's right-to-left mode to be set again,
// after another program has had the terminal.
type rtlReapplyMsg struct{}

// rtlTerminalCmd sets the terminal's right-to-left mode. The mode applies to
// lines as they are cleared, so the screen is drawn again.
func rtlTerminalCmd() tea.Cmd {
	return tea.Sequence(tea.Raw(rtl.TerminalMode(rtl.Enabled())), func() tea.Msg { return tea.ClearScreen() })
}

// lendTerminal runs cmd, which hands the terminal to another program or the
// shell, with the terminal ordering right-to-left text itself meanwhile.
func lendTerminal(cmd tea.Cmd) tea.Cmd {
	if !rtl.Enabled() {
		return cmd
	}
	return tea.Sequence(tea.Raw(rtl.TerminalMode(false)), cmd, func() tea.Msg { return rtlReapplyMsg{} })
}

// editorCursor returns the editor caret, placed where its row draws the text
// it stands before once right-to-left text is ordered for display.
func (m *UI) editorCursor() *tea.Cursor {
	cur := m.textarea.Cursor()
	if cur == nil || !rtl.Enabled() {
		return cur
	}
	cur.X = rtl.CaretColumn(m.editorRows(), cur.Y, cur.X, editorPromptWidth)
	return cur
}

// editorColumn returns the textarea column of the character drawn at column x
// of row y, for placing the caret where the mouse points.
func (m *UI) editorColumn(x, y int) int {
	if !rtl.Enabled() {
		return x
	}
	return rtl.LogicalColumn(m.editorRows(), y, x, editorPromptWidth)
}

// editorRows returns the textarea's rows as it lays them out.
func (m *UI) editorRows() []uv.Line {
	return uv.NewStyledString(common.TextareaView(m.textarea)).Lines(ansi.GraphemeWidth)
}
