package rtl

import (
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

// enable turns rendering on for the test.
func enable(t *testing.T) {
	t.Helper()
	prev := enabled.Load()
	SetEnabled(true)
	t.Cleanup(func() { SetEnabled(prev) })
}

// Words in logical order, with their letters.
const (
	wSalam  = "\u0633\u0644\u0627\u0645" // سلام
	wDonya  = "\u062F\u0646\u064A\u0627" // دنیا
	wMatn   = "\u0645\u062A\u0646"       // متن
	wKardam = "\u0643\u0631\u062F\u0645" // کردم
	wKhob   = "\u062E\u0648\u0628"       // خوب
	wTest   = "\u062A\u0633\u062A"       // تست
	wFile   = "\u0641\u0627\u064A\u0644" // فایل
	wRa     = "\u0631\u0627"             // را
	wBaz    = "\u0628\u0627\u0632"       // باز
)

// The same words as they are displayed: shaped and reversed.
var (
	dSalam  = meemIso + alefFin + "\uFEE0" + seenIni
	dDonya  = alefFin + yehMed + noonIni + dalIso
	dMatn   = noonFin + tehMed + meemIni
	dKardam = meemIso + dalIso + rehFin + kafIni
	dKhob   = behIso + wawFin + khahIni
	dTest   = tehFin + seenMed + tehIni
	dFile   = lamFin + yehIni + alefFin + fehIni
	dRa     = alefIso + rehIso
	dBaz    = zainIso + alefFin + behIni
)

func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func TestReorderPersian(t *testing.T) {
	enable(t)
	// A Persian sentence reads right to left, so its second word comes
	// first on screen and every word is shaped.
	require.Equal(t, dDonya+" "+dSalam, text(Reorder(lineOf(t, wSalam+" "+wDonya))))
	// A Latin sentence keeps its flow and the Persian word is reordered
	// in place.
	require.Equal(t, "hello "+dSalam+" world", text(Reorder(lineOf(t, "hello "+wSalam+" world"))))
	// Code inside a Persian sentence stays left to right while the
	// sentence flows around it from the right.
	require.Equal(t, dKardam+" "+dBaz+" "+dRa+" main.go "+dFile,
		text(Reorder(lineOf(t, wFile+" main.go "+wRa+" "+wBaz+" "+wKardam))))
	// Numbers keep their digits in order. The lam after the alef stands
	// alone, as alef does not join forward.
	require.Equal(t, "1403 \uFEDD"+alefFin+seenIni, text(Reorder(lineOf(t, "\u0633\u0627\u0644 1403"))))
}

func TestReorderKeepsChrome(t *testing.T) {
	enable(t)
	// Indentation, bullets, numbers and heading markers keep their column.
	require.Equal(t, "  • "+dMatn, text(Reorder(lineOf(t, "  • "+wMatn))))
	require.Equal(t, "1. "+dSalam, text(Reorder(lineOf(t, "1. "+wSalam))))
	require.Equal(t, "## "+dSalam, text(Reorder(lineOf(t, "## "+wSalam))))
	// Borders stay put, and the text between them keeps its width.
	require.Equal(t, "│ "+dSalam+" │", text(Reorder(lineOf(t, "│ "+wSalam+" │"))))
	// The cells of a table row each keep their column.
	require.Equal(t, "│ "+dMatn+" │ 1403 │", text(Reorder(lineOf(t, "│ "+wMatn+" │ 1403 │"))))
	// A year at the start of a sentence is text, not a list number, and
	// being read first it ends up on the right.
	require.Equal(t, dSalam+" 1403", text(Reorder(lineOf(t, "1403 "+wSalam))))
	// A line that is only chrome does not change.
	for _, s := range []string{"", "   ", "│ ─── │ ─── │", "• • •"} {
		require.Equal(t, s, text(Reorder(lineOf(t, s))), "%q", s)
	}
}

func TestReorderByDirection(t *testing.T) {
	enable(t)
	// A comment in a line of code reads right to left, with the slashes
	// ending up last, as they are read last.
	comment := "// \u0627\u064A\u0646 \u06A9\u0627\u0645\u0646\u062A \u0627\u0633\u062A"
	shaped := "// " + alefIso + yehIni + noonFin + " " + "\uFB90" + alefFin + meemIni + noonMed + tehFin + " " + alefIso + seenIni + tehFin
	require.Equal(t, reverse(shaped), text(Reorder(lineOf(t, comment))))
	// A string in a line of code is laid out as the line is: left to
	// right, with the Persian reordered inside the quotes.
	require.Equal(t, `msg := "`+dSalam+`"`, text(Reorder(lineOf(t, `msg := "`+wSalam+`"`))))
	// A sentence that opens with a Persian word reads right to left, as
	// the first strong character decides: the Latin run comes first from
	// the right, in its own order.
	require.Equal(t, "means peace "+dSalam, text(Reorder(lineOf(t, wSalam+" means peace"))))
	// A Persian sentence that opens with an English word is laid out
	// around it, as most of its strong characters are right-to-left.
	require.Equal(t, dRa+" "+dDonya+" "+dSalam+" npm", text(Reorder(lineOf(t, "npm "+wSalam+" "+wDonya+" "+wRa))))
	// Code keeps its own order even when a literal in it is Persian: the
	// punctuation settles the line before any count of letters.
	require.Equal(t, `x := `+dSalam, text(Reorder(lineOf(t, `x := `+wSalam))))
}

func TestReorderBrackets(t *testing.T) {
	enable(t)
	// Brackets in a Persian sentence enclose Persian text: they stay with
	// the flow of the sentence and are mirrored.
	require.Equal(t, dKhob+" ("+dTest+") "+dSalam, text(Reorder(lineOf(t, wSalam+" ("+wTest+") "+wKhob))))
	// Brackets around Latin text in a Persian sentence wrap it.
	require.Equal(t, dKhob+" (abc) "+dSalam, text(Reorder(lineOf(t, wSalam+" (abc) "+wKhob))))
	// Brackets in an English sentence stay where they are.
	require.Equal(t, "abc ("+dSalam+") ghi", text(Reorder(lineOf(t, "abc ("+wSalam+") ghi"))))
}

func TestRenderParagraphDirection(t *testing.T) {
	enable(t)
	// Every line of a paragraph takes the direction of its first line:
	// the second line opens with a Latin run but still flows from the
	// right.
	in := wSalam + " " + wDonya + "\nnpm install " + wSalam
	require.Equal(t, dDonya+" "+dSalam+"\n"+dSalam+" npm install", ansi.Strip(Render(in)))
	// On its own the line reads left to right: it opens with a Latin
	// run and most of its strong characters are Latin.
	require.Equal(t, "npm install "+dSalam, text(Reorder(lineOf(t, "npm install "+wSalam))))
	// A bullet starts a paragraph, as does a blank line.
	in = wSalam + "\n• npm install " + wSalam
	require.Equal(t, dSalam+"\n• npm install "+dSalam, ansi.Strip(Render(in)))
	in = wSalam + "\n\nnpm install " + wSalam
	require.Equal(t, dSalam+"\n\nnpm install "+dSalam, ansi.Strip(Render(in)))
}

func TestRenderStyled(t *testing.T) {
	enable(t)
	in := "\x1b[31m" + wSalam + " \x1b[32m" + wDonya + "\x1b[0m"
	out := Render(in)
	require.Equal(t, dDonya+" "+dSalam, ansi.Strip(out))
	lines := uv.NewStyledString(out).Lines(ansi.GraphemeWidth)
	require.Len(t, lines, 1)
	cells := lines[0]
	// The green word now comes first and the red one last.
	green, red := cells[0].Style, cells[len(cells)-1].Style
	require.False(t, green.Equal(&red), "the words keep different colors")
	nGreen, nRed := 0, 0
	for i := range cells {
		if cells[i].Content == " " {
			continue
		}
		switch {
		case cells[i].Style.Equal(&green):
			nGreen++
		case cells[i].Style.Equal(&red):
			nRed++
		}
	}
	require.Equal(t, 4, nGreen, "the green word keeps its color")
	require.Equal(t, 4, nRed, "the red word keeps its color")
	// Lines without right-to-left text are returned untouched, escape
	// sequences included.
	in = "\x1b[1mhello\x1b[0m\nworld"
	require.Equal(t, in, Render(in))
}

func TestRenderDisabled(t *testing.T) {
	SetEnabled(false)
	t.Cleanup(func() { SetEnabled(false) })
	in := wSalam + " " + wDonya
	require.Equal(t, in, Render(in))
	require.Equal(t, in, Logical(in))
}

func TestReorderMapped(t *testing.T) {
	enable(t)
	line, pos := ReorderMapped(lineOf(t, "hello "+wSalam))
	require.Equal(t, "hello "+dSalam, text(line))
	require.Equal(t, []int{0, 1, 2, 3, 4, 5, 9, 8, 7, 6}, pos)
	// A line that does not move has no mapping.
	line, pos = ReorderMapped(lineOf(t, "abc"))
	require.Equal(t, "abc", text(line))
	require.Nil(t, pos)
}

func TestRenderPrompted(t *testing.T) {
	enable(t)
	// The prompt keeps its column whatever it draws; the dots of a
	// continuation row are not a bullet.
	view := "::: " + wSalam + "\n" + "::: " + wDonya
	require.Equal(t, "::: "+dSalam+"\n::: "+dDonya, ansi.Strip(RenderPrompted(view, 4)))
	// Without the prefix the colon run is text and moves with the flow.
	require.Equal(t, dSalam+" :::", ansi.Strip(Render("::: "+wSalam)))
}

func TestCaretColumn(t *testing.T) {
	enable(t)
	prompt := "❯   "
	// The caret enters a right-to-left word on its right, where the word
	// begins, and leaves it on its left, where it ends.
	line := lineOf(t, prompt+"abc "+wSalam)
	n := len(line)
	require.Equal(t, n, CaretColumn([]uv.Line{line}, 0, 8, 4), "before the word")
	require.Equal(t, n-4, CaretColumn([]uv.Line{line}, 0, n, 4), "after the last letter")
	// Inside the word the caret is between the letters that are
	// neighbours on screen.
	require.Equal(t, n-1, CaretColumn([]uv.Line{line}, 0, 9, 4), "before the second letter")
	require.Equal(t, n-2, CaretColumn([]uv.Line{line}, 0, 10, 4), "before the third letter")
	// The prompt and the Latin text keep their columns.
	require.Equal(t, 0, CaretColumn([]uv.Line{line}, 0, 0, 4))
	require.Equal(t, 4, CaretColumn([]uv.Line{line}, 0, 4, 4))
	require.Equal(t, 7, CaretColumn([]uv.Line{line}, 0, 7, 4), "before the space")
	// Columns beyond the line clamp to its ends.
	require.Equal(t, 0, CaretColumn([]uv.Line{line}, 0, -1, 4))
	require.Equal(t, n-4, CaretColumn([]uv.Line{line}, 0, n+3, 4))
	// A line without right-to-left text keeps its columns.
	require.Equal(t, 5, CaretColumn([]uv.Line{lineOf(t, prompt+"abc")}, 0, 5, 4))
	// In a Latin sentence the word is reordered in place: the caret
	// enters it on its right edge and leaves it on its left edge.
	ltr := lineOf(t, "hello "+wSalam+" world")
	require.Equal(t, 10, CaretColumn([]uv.Line{ltr}, 0, 6, 0), "before the word")
	require.Equal(t, 6, CaretColumn([]uv.Line{ltr}, 0, 10, 0), "after the word")
	require.Equal(t, 5, CaretColumn([]uv.Line{ltr}, 0, 5, 0))
	require.Equal(t, 11, CaretColumn([]uv.Line{ltr}, 0, 11, 0))
	require.Equal(t, 9, CaretColumn([]uv.Line{ltr}, 0, 7, 0), "between its first two letters")
}

func TestCaretColumnPaddedRow(t *testing.T) {
	enable(t)
	// An editor row is padded past its text.
	rows := []uv.Line{lineOf(t, "> "+wSalam+" abc      ")}
	end := 2 + 4 + 4
	require.Equal(t, 5, CaretColumn(rows, 0, end, 2), "after the Latin run")
	require.Equal(t, 5, CaretColumn(rows, 0, end+1, 2), "after a typed blank")
	require.Equal(t, end, CaretColumn(rows, 0, 2, 2), "before the first letter")
	// In a Latin sentence blanks move the caret on as usual.
	rows = []uv.Line{lineOf(t, "hello "+wSalam+"   ")}
	require.Equal(t, 6, CaretColumn(rows, 0, 10, 0))
	require.Equal(t, 11, CaretColumn(rows, 0, 11, 0))
}

func TestRenderKeepsLineBreaks(t *testing.T) {
	enable(t)
	for _, tail := range []string{"", "\n", "\n\n"} {
		require.Equal(t, dSalam+tail, ansi.Strip(Render(wSalam+tail)))
	}
}

func TestDirectionOfPersianLedEnglish(t *testing.T) {
	enable(t)
	// An English explanation that opens with the Persian phrase it is
	// about reads left to right.
	out := ansi.Strip(Render(wSalam + " means hello in Persian."))
	require.Equal(t, dSalam+" means hello in Persian.", out)
	// A long path is one word, so the Persian sentence around it keeps its
	// direction.
	out = ansi.Strip(Render(wFile + " internal/ui/model/rtl.go " + wRa + " " + wBaz + " " + wKardam))
	require.True(t, strings.HasSuffix(out, ansi.Strip(Render(wFile))), out)
}

func TestRenderAligned(t *testing.T) {
	enable(t)
	// The bullet moves to the right with the text, the padding to the left.
	out := ansi.Strip(RenderAligned("• " + wSalam + "    "))
	require.Equal(t, "    "+dSalam+" •", out)
	out = ansi.Strip(RenderAligned("12. " + wSalam + "  "))
	require.Equal(t, "  "+dSalam+" .12", out)
	// Left-to-right and framed rows stay put.
	require.Equal(t, "hello   ", ansi.Strip(RenderAligned("hello   ")))
	require.Equal(t, dSalam+" │ x  ", ansi.Strip(RenderAligned(wSalam+" │ x  ")))
	require.Equal(t, "• "+wSalam, ansi.Strip(Logical(RenderAligned("• "+wSalam+"    "))))
}

func TestRenderKeepsPathSlashes(t *testing.T) {
	enable(t)
	for _, path := range []string{"/tmp/rtl-test/", "~/.config", "./run.sh", "--version"} {
		out := ansi.Strip(Render(wFile + " " + path + " " + wRa))
		require.Contains(t, out, " "+path+" ")
	}
}

func TestRenderKeepsInlineCodePathSlashes(t *testing.T) {
	enable(t)
	// Inline code is padded with non-breaking spaces.
	pad := "\u00a0\ufe0e"
	out := ansi.Strip(Render(wFile + " " + pad + "/tmp/rtl-test" + pad + " " + wRa))
	require.Contains(t, out, "/tmp/rtl-test")
}

func TestRenderKeepsListOrderAtArabicComma(t *testing.T) {
	enable(t)
	in := wFile + " crushrc\u060c go.mod " + wRa
	out := ansi.Strip(Render(in))
	// The first item is read first, so it is the one on the right.
	require.Contains(t, out, "go.mod \u060ccrushrc")
	require.Equal(t, in, Logical(out))
	// A number keeps its order.
	require.Contains(t, ansi.Strip(Render(wFile+" 12\u060c345")), "12\u060c345")
}

func TestRenderKeepsTrailingFlagDashes(t *testing.T) {
	enable(t)
	// A command wrapped after its "--" keeps the dashes on its right.
	out := ansi.Strip(Render(wFile + " gnome-terminal --"))
	require.True(t, strings.HasPrefix(out, "gnome-terminal -- "), out)
}

func TestRenderName(t *testing.T) {
	enable(t)
	// The extension stays on the right of a right-to-left file name.
	out := ansi.Strip(RenderName("docs/" + wSalam + ".md"))
	require.Equal(t, "docs/"+dSalam+".md", out)
}

func TestLogicalColumn(t *testing.T) {
	enable(t)
	rows := []uv.Line{lineOf(t, "abc "+wSalam)}
	n := len(rows[0])
	// The rightmost cell holds the word's first letter.
	require.Equal(t, 4, LogicalColumn(rows, 0, n-1, 0))
	require.Equal(t, n-1, LogicalColumn(rows, 0, 4, 0))
	require.Equal(t, 1, LogicalColumn(rows, 0, 1, 0))
	require.Equal(t, n+2, LogicalColumn(rows, 0, n+2, 0))
}

func TestWideCharactersStayWhole(t *testing.T) {
	enable(t)
	for _, wide := range []string{"😀", "中文"} {
		in := wSalam + " " + wide + " " + wDonya
		out := ansi.Strip(Render(in))
		require.Contains(t, out, " "+wide+" ")
		require.Equal(t, ansi.StringWidth(in), ansi.StringWidth(out))
		require.Equal(t, in, Logical(out))
	}
}

func TestLogicalEndingInLatin(t *testing.T) {
	enable(t)
	in := wFile + " " + wRa + " " + wBaz + " Go"
	require.Equal(t, in, ansi.Strip(Logical(Render(in))))
}

func TestLogical(t *testing.T) {
	enable(t)
	for _, in := range []string{
		wSalam + " " + wDonya,
		"hello " + wSalam + " world",
		wFile + " main.go " + wRa + " " + wBaz + " " + wKardam,
		"abc (" + wSalam + ") ghi",
		"│ " + wSalam + " │",
	} {
		require.Equal(t, in, ansi.Strip(Logical(Render(in))), in)
	}
}

func TestContainsRTL(t *testing.T) {
	require.False(t, containsRTL(""))
	require.False(t, containsRTL("hello world 123 \x1b[31m!\x1b[0m"))
	require.True(t, containsRTL(wSalam))
	require.True(t, containsRTL("שלום"))
	require.True(t, containsRTL("\u0661"))
	require.False(t, containsRTL("→ ← ½ 日本語"))
}

func TestTerminalMode(t *testing.T) {
	require.Equal(t, "\x1b[8l", TerminalMode(true))
	require.Equal(t, "\x1b[8h", TerminalMode(false))
}

func TestTerminalBidi(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	require.True(t, TerminalBidi(env(map[string]string{"TERM": "foot-extra"}), ""))
	require.True(t, TerminalBidi(env(nil), "foot"))
	require.True(t, TerminalBidi(env(map[string]string{"TERM_PROGRAM": "WezTerm"}), ""))
	require.True(t, TerminalBidi(env(map[string]string{"WEZTERM_PANE": "1"}), "tmux"))
	require.True(t, TerminalBidi(env(map[string]string{"KONSOLE_VERSION": "230803"}), ""))
	require.True(t, TerminalBidi(env(nil), "Konsole 23.08.1"))
	require.False(t, TerminalBidi(env(map[string]string{"TERM": "xterm-256color"}), ""))
	require.False(t, TerminalBidi(env(map[string]string{"VTE_VERSION": "8400"}), "VTE(8400)"))
	require.False(t, TerminalBidi(env(map[string]string{"TERM": "xterm-kitty", "TERM_PROGRAM": "iTerm.app"}), "kitty(0.42.0)"))
}
