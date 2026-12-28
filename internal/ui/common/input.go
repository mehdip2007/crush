package common

import (
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/rtl"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// TextareaView renders ta with its placeholder ellipsized to one line.
func TextareaView(ta textarea.Model) string {
	ta.Placeholder = ansi.Truncate(ta.Placeholder, ta.Width(), "…")
	return ta.View()
}

// OrderedTextareaView is [TextareaView] with right-to-left text ordered for
// display, for a textarea without a prompt. Place its caret with
// [TextareaCursor].
func OrderedTextareaView(ta textarea.Model) string {
	return rtl.Render(TextareaView(ta))
}

// TextareaCursor returns the caret of a textarea drawn with
// [OrderedTextareaView].
func TextareaCursor(ta textarea.Model) *tea.Cursor {
	cur := ta.Cursor()
	if cur != nil && rtl.Enabled() {
		cur.X = rtl.CaretColumn(viewRows(TextareaView(ta)), cur.Y, cur.X, 0)
	}
	return cur
}

// TextInputView renders in, which must be sized, with its placeholder
// ellipsized to its width and right-to-left text ordered for display. Place
// its caret with [TextInputCursor].
func TextInputView(in textinput.Model) string {
	return rtl.RenderPrompted(textInputLogicalView(in), textInputPromptWidth(in))
}

// TextInputCursor returns the caret of an input drawn with [TextInputView].
func TextInputCursor(in textinput.Model) *tea.Cursor {
	cur := in.Cursor()
	if cur != nil && rtl.Enabled() {
		rows := viewRows(textInputLogicalView(in))
		cur.X = rtl.CaretColumn(rows, cur.Y, cur.X, textInputPromptWidth(in))
	}
	return cur
}

func textInputLogicalView(in textinput.Model) string {
	in.Placeholder = ansi.Truncate(in.Placeholder, in.Width(), "…")
	return in.View()
}

func textInputPromptWidth(in textinput.Model) int {
	styles := in.Styles()
	state := styles.Blurred
	if in.Focused() {
		state = styles.Focused
	}
	return lipgloss.Width(state.Prompt.Render(in.Prompt))
}

func viewRows(view string) []uv.Line {
	return uv.NewStyledString(view).Lines(ansi.GraphemeWidth)
}
