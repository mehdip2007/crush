package rtl

import (
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/unicode/bidi"
)

// lineOf builds a line of one cell per grapheme.
func lineOf(t *testing.T, s string) uv.Line {
	t.Helper()
	if s == "" {
		return uv.Line{}
	}
	lines := uv.NewStyledString(s).Lines(ansi.GraphemeWidth)
	require.Len(t, lines, 1, "expected a single line")
	return lines[0]
}

// text concatenates the contents of a line.
func text(line uv.Line) string {
	var b strings.Builder
	for i := range line {
		b.WriteString(line[i].Content)
	}
	return b.String()
}

func classes(s string) []cellClass {
	out := make([]cellClass, 0, len(s))
	for _, r := range s {
		out = append(out, classify(r))
	}
	return out
}

// parity renders levels as one character per cell: o for an odd
// (right-to-left) level and e for an even one.
func parity(levels []uint8) string {
	var b strings.Builder
	for _, l := range levels {
		if l&1 == 1 {
			b.WriteByte('o')
		} else {
			b.WriteByte('e')
		}
	}
	return b.String()
}

// xTextRuns is the run structure golang.org/x/text computes for s with the
// given paragraph direction: alternating left-to-right and right-to-left
// runs of cells. The directional mark that forces the direction is removed
// from the runs, as it is not part of s.
func xTextRuns(t *testing.T, s string, base uint8) [][2]string {
	t.Helper()
	mark := "\u200e"
	dir := bidi.LeftToRight
	if base == 1 {
		mark, dir = "\u200f", bidi.RightToLeft
	}
	p := new(bidi.Paragraph)
	p.SetString(mark+s, bidi.DefaultDirection(dir))
	order, err := p.Order()
	require.NoError(t, err)
	var runs [][2]string
	for i := 0; i < order.NumRuns(); i++ {
		r := order.Run(i)
		d := "L"
		if r.Direction() == bidi.RightToLeft {
			d = "R"
		}
		t := strings.ReplaceAll(r.String(), mark, "")
		if t != "" {
			runs = append(runs, [2]string{d, t})
		}
	}
	return runs
}

// levelRuns groups the cells of s by the parity of their level.
func levelRuns(s string, levels []uint8) [][2]string {
	var runs [][2]string
	i := 0
	for _, r := range s {
		d := "L"
		if levels[i]&1 == 1 {
			d = "R"
		}
		i++
		if len(runs) > 0 && runs[len(runs)-1][0] == d {
			runs[len(runs)-1][1] += string(r)
			continue
		}
		runs = append(runs, [2]string{d, string(r)})
	}
	return runs
}

func TestLevelsMatchXText(t *testing.T) {
	// Strings without brackets, whose pairing x/text does not apply.
	cases := []string{
		"", " ", "a", "abc", "abc 123", "abc 123 سلام", "سلام 123 def", "abc \u0661\u0662\u0663 def سلام",
		"The quick brown fox", "hello سلام world", "می\u200cروم", "سلام، دنیا!", " Iran 1403",
		"تست \u0661", "abc 12.5 سلام", "a 1+2 b", "foo $12 bar", "foo $12 سلام", "سلام $12",
		"1 2 3 سلام 4 5 6", "abc DEF سلام ghi", "  سلام", "سلام  ", "ab \u0661\u0662 cd",
		"اب \u0661\u0662 cd", `او گفت "I think we should refactor" و سپس رفت`, "a-b", "1-2", "10:30",
		"رشته\u200cی آزمایشی", "שלום עולם", "abc שלום", "متن \u0661، \u0662 و \u0663", "a.ب", "1.سلام",
	}
	for _, s := range cases {
		for _, base := range []uint8{0, 1} {
			t.Run(s, func(t *testing.T) {
				levels := resolveLevels(classes(s), base)
				require.Equal(t, xTextRuns(t, s, base), levelRuns(s, levels), "base %d", base)
			})
		}
	}
}

func TestLevelsBracketPairs(t *testing.T) {
	// Rule N0 with the worked examples of UAX #9, in a left-to-right
	// paragraph: a is a strong character in the paragraph direction, ب one
	// against it. The output shows the level of every character.
	cases := []struct{ in, want string }{
		// A strong character in the paragraph direction inside the pair
		// turns both brackets to that direction.
		{"ب(a)ب", "oeeeo"},
		{"ب(بa)", "oeoee"},
		{"ب( a)", "oeeee"},
		// A strong character against the paragraph direction inside the
		// pair turns the brackets to the strong character before the pair
		// when that one is against the paragraph direction too, and to
		// the paragraph direction otherwise.
		{"ب(ب)a", "ooooe"},
		{"ب(ب )ب", "oooooo"},
		{"a(ب)ب", "eeoeo"},
		{"a(ب)a", "eeoee"},
		{"a(ب(ب) a)a", "eeooooeeee"},
		// No strong character inside: N1 and N2 resolve the brackets.
		{"a( )ب", "eeeeo"},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			require.Equal(t, tc.want, parity(resolveLevels(classes(tc.in), 0)))
		})
	}
}

func TestLevelsRTLBase(t *testing.T) {
	// In a right-to-left paragraph the digits stay left-to-right at level
	// 2 and the Persian is at level 1.
	levels := resolveLevels(classes("سال 1403"), 1)
	require.Equal(t, "ooooeeee", parity(levels))
	require.Equal(t, uint8(2), levels[5])
	// Numbers after a Latin word are Latin themselves (W7), so nothing
	// moves around them in a left-to-right paragraph.
	levels = resolveLevels(classes("go 1403 سال"), 0)
	require.Equal(t, "eeeeeeeeooo", parity(levels))
	// Formatting characters take the level of the cell before them, so
	// they travel with it.
	levels = resolveLevels(classes("a\u200Cب"), 1)
	require.Equal(t, []uint8{2, 2, 1}, levels)
}

func TestVisualOrder(t *testing.T) {
	require.Equal(t, []int{0, 1, 2, 3}, visualOrder([]uint8{0, 0, 0, 0}))
	require.Equal(t, []int{3, 2, 1, 0}, visualOrder([]uint8{1, 1, 1, 1}))
	require.Equal(t, []int{0}, visualOrder([]uint8{2}))
	// A left-to-right run inside right-to-left text moves as a block and
	// keeps its order.
	require.Equal(t, []int{2, 0, 1, 3}, visualOrder([]uint8{2, 2, 1, 0}))
	require.Equal(t, []int{2, 0, 1}, visualOrder([]uint8{2, 2, 1}))
	// Deeper levels reverse as a block first, then the runs inside it
	// (UAX #9, section 3.5).
	require.Equal(t, []int{5, 1, 2, 3, 4, 0}, visualOrder([]uint8{1, 2, 2, 2, 2, 1}))
	require.Equal(t, []int{5, 4, 1, 0, 2, 3}, visualOrder([]uint8{3, 3, 2, 2, 1, 1}))
	// No odd level: nothing moves.
	require.Equal(t, []int{0, 1, 2}, visualOrder([]uint8{0, 2, 2}))
}

func TestClassify(t *testing.T) {
	require.Equal(t, bidi.AL, classify('ب').class)
	require.True(t, classify('ب').isRTL())
	require.Equal(t, bidi.L, classify('a').class)
	require.False(t, classify('a').isRTL())
	// Arabic-Indic digits are AN and the extended ones Persian uses are
	// EN: the former count as right-to-left here, the latter are numbers
	// that never need reordering on their own.
	require.Equal(t, bidi.AN, classify('\u0661').class)
	require.True(t, classify('\u0661').isRTL())
	require.Equal(t, bidi.EN, classify('\u06F1').class)
	require.Equal(t, bidi.BN, classify('\u200C').class, "ZWNJ is removed by X9")
	require.Equal(t, bidi.R, classify('\u200F').class, "RLM is a strong R")
	require.Equal(t, int8(1), classify('(').bracket)
	require.Equal(t, int8(-1), classify(')').bracket)
	require.Equal(t, '(', classify(')').pair, "a closing bracket pairs with its opener")
	require.Equal(t, int8(0), classify('a').bracket)
	require.True(t, removed(bidi.BN))
	require.True(t, removed(bidi.Control))
	require.False(t, removed(bidi.L))
}
