package common

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"github.com/charmbracelet/crush/internal/ui/rtl"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

// The tests here are not parallel: ordering right-to-left text is a
// process-wide setting.

func enableRTL(t *testing.T) {
	t.Helper()
	rtl.SetEnabled(true)
	t.Cleanup(func() { rtl.SetEnabled(false) })
}

func TestTextInputRightToLeft(t *testing.T) {
	enableRTL(t)
	in := textinput.New()
	in.Prompt = "> "
	in.SetVirtualCursor(false)
	in.SetWidth(20)
	in.Focus()
	in.SetValue("سلام")

	// The prompt keeps its column and the word is drawn right to left.
	view := strings.TrimRight(ansi.Strip(TextInputView(in)), " ")
	require.Equal(t, "> ﻡﺎﻠﺳ", view)

	// The caret after the last letter is at the word's left end, and the
	// one before the first letter at its right end.
	require.Equal(t, 2, TextInputCursor(in).X)
	in.CursorStart()
	require.Equal(t, 2+ansi.StringWidth("ﻡﺎﻠﺳ"), TextInputCursor(in).X)
}

func TestTextareaRightToLeft(t *testing.T) {
	enableRTL(t)
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.SetPromptFunc(0, func(textarea.PromptInfo) string { return "" })
	ta.SetVirtualCursor(false)
	ta.SetWidth(20)
	ta.Focus()
	ta.SetValue("سلام")

	require.Contains(t, ansi.Strip(OrderedTextareaView(ta)), "ﻡﺎﻠﺳ")
	require.Zero(t, TextareaCursor(ta).X)
}
