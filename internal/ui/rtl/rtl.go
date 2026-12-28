// Package rtl renders right-to-left text for terminals that do not apply
// the Unicode bidirectional algorithm themselves.
//
// Most terminals join Arabic letters but lay every line out left to right,
// so Persian, Arabic and Hebrew text comes out with its runs in the wrong
// order. The transform here reorders each line's text into visual order
// before it reaches the terminal and replaces Arabic letters with their
// positional presentation forms, so the text reads correctly whether or not
// the terminal has a shaper. Terminals that do apply the algorithm would
// reverse it a second time; see [TerminalBidi].
//
// The layout of the interface around the text is left alone, the way
// terminal emulators treat full-screen programs: borders, indentation and
// list markers keep their columns and only the text between them is
// reordered in place, so a reordered line still lines up with its
// neighbours and keeps its width.
package rtl

import (
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/text/unicode/bidi"
)

var enabled atomic.Bool

// SetEnabled turns right-to-left rendering on or off.
func SetEnabled(on bool) {
	enabled.Store(on)
}

// Enabled reports whether right-to-left rendering is on.
func Enabled() bool {
	return enabled.Load()
}

// RenderAligned is [Render] for a block of prose padded to its width, such
// as rendered markdown: right-to-left rows are also set against the right
// edge, with their list and quote markers on that side.
func RenderAligned(s string) string {
	return render(s, 0, true)
}

// mirrorChrome moves what precedes the text of a row, its margin and marker,
// to the right of it, and the padding that follows to its left. A row with
// more than blanks after its text is framed and stays as it is.
func mirrorChrome(line uv.Line, c core) uv.Line {
	after := line[c.end:]
	if slices.ContainsFunc(after, func(cell uv.Cell) bool { return !isSpace(cell) }) {
		return line
	}
	before := slices.Clone(line[:c.start])
	slices.Reverse(before)
	// The digits of a list number keep their order.
	for i := 0; i < len(before); i++ {
		end := i
		for end < len(before) && isDigit(firstRune(before[end])) {
			end++
		}
		slices.Reverse(before[i:end])
		i = max(i, end-1)
	}
	out := make(uv.Line, 0, len(line))
	out = append(out, after...)
	out = append(out, line[c.start:c.end]...)
	return append(out, before...)
}

// RenderName is [Render] for file names and paths, which read left to right
// whatever script they are in, so that separators and extensions stay put.
func RenderName(s string) string {
	if !enabled.Load() || !containsRTL(s) {
		return s
	}
	lines := uv.NewStyledString(s).Lines(ansi.GraphemeWidth)
	out := make([]string, len(lines))
	var ltr uint8
	for y, line := range lines {
		classes, _ := classifyLine(line)
		reordered, _ := reorderMapped(line, classes, coresOf(line, 0), &ltr)
		out[y] = reordered.Render()
	}
	return strings.Join(out, "\n")
}

// TerminalMode returns the escape sequence that tells the terminal who
// orders right-to-left text. With on it selects explicit mode, so that the
// terminal draws cells as they are sent; otherwise it restores the implicit
// mode terminals start in. Terminals that do not know the mode ignore it.
func TerminalMode(on bool) string {
	if on {
		return ansi.ResetMode(ansi.ModeBiDirectionalSupport)
	}
	return ansi.SetMode(ansi.ModeBiDirectionalSupport)
}

// Render reorders every line of s, a string of ANSI-styled text, for
// display. Lines without right-to-left text are returned as they are.
//
// The lines of a paragraph are laid out in one direction, that of its
// first line, so a wrapped sentence keeps its flow even where a line opens
// with an English word or a code span. A line that starts with a list
// bullet or heading marker, or follows a blank line, starts a paragraph.
func Render(s string) string {
	return render(s, 0, false)
}

// RenderPrompted is [Render] for the rows of an editor whose prompt is
// prefix cells wide: the prompt keeps its column on every row, whatever it
// draws, and only the text after it is reordered.
func RenderPrompted(s string, prefix int) string {
	return render(s, prefix, false)
}

// Logical returns the text a string rendered by [Render] holds, as far as
// can be recovered: it applies the reordering again, which undoes it, and
// replaces presentation forms with their letters. Use it on text copied
// from the screen.
func Logical(s string) string {
	if !enabled.Load() || !containsRTL(s) {
		return s
	}
	lines := strings.Split(s, "\n")
	for y, line := range lines {
		if !containsRTL(line) {
			continue
		}
		var out []string
		for _, cells := range uv.NewStyledString(line).Lines(ansi.GraphemeWidth) {
			cells = unorder(cells)
			for i := range cells {
				cells[i].Content = unshapeArabic(cells[i].Content)
			}
			out = append(out, cells.Render())
		}
		lines[y] = strings.Join(out, "\n")
	}
	return strings.Join(lines, "\n")
}

// unorder turns a line in visual order back into logical order. The text of
// a right-to-left line starts at its right end, so the paragraph direction
// is the one both ends agree on, and the more common one otherwise.
func unorder(line uv.Line) uv.Line {
	classes, hasRTL := classifyLine(line)
	if !hasRTL {
		return line
	}
	cores := coresOf(line, 0)
	var inherit *uint8
	if len(cores) == 1 {
		var first, last, seen bool
		nRTL, nLTR := 0, 0
		for _, c := range classes[cores[0].start:cores[0].end] {
			if !c.isStrong() {
				continue
			}
			if !seen {
				seen, first = true, c.isRTL()
			}
			last = c.isRTL()
			if last {
				nRTL++
			} else {
				nLTR++
			}
		}
		var dir uint8
		if first && last || first != last && nRTL > nLTR {
			dir = 1
		}
		inherit = &dir
	}
	out, _ := reorderMapped(line, classes, cores, inherit)
	// Blanks on the left of right-to-left text only align it.
	if inherit != nil && *inherit == 1 {
		for len(out) > 0 && isSpace(out[0]) {
			out = out[1:]
		}
	}
	return out
}

// Reorder reorders the cells of one screen line into visual order. Only
// the text between the line's chrome moves; see [Render].
func Reorder(line uv.Line) uv.Line {
	out, _ := ReorderMapped(line)
	return out
}

// ReorderMapped is [Reorder] that also returns, for each cell, the column
// it moved to, so a cursor at a logical column can follow its text. The
// mapping is nil when nothing moved.
func ReorderMapped(line uv.Line) (uv.Line, []int) {
	classes, hasRTL := classifyLine(line)
	if !hasRTL {
		return line, nil
	}
	out, m := reorderMapped(line, classes, coresOf(line, 0), nil)
	return out, m.pos
}

// CaretColumn returns the column a caret belongs at that stands before the
// logical column col of row y once rows are reordered as [RenderPrompted]
// does with the same prefix.
//
// A right-to-left run is drawn backwards, so the caret enters it on its
// right and leaves it on its left: the caret before the run's first letter
// is at the run's right edge, and the one after its last letter at its
// left edge. Inside the run the caret sits between the letters that are
// neighbours on screen.
func CaretColumn(rows []uv.Line, y, col, prefix int) int {
	if !enabled.Load() || y < 0 || y >= len(rows) {
		return col
	}
	line := rows[y]
	n := len(line)
	col = max(0, min(col, n))
	l := layout(rows, prefix)[y]
	if !l.hasRTL {
		return col
	}
	_, m := reorderMapped(line, l.classes, l.cores, l.inherit)
	if m.pos == nil {
		return col
	}
	pos, lv := m.pos, m.level
	odd := func(i int) bool { return lv[i]&1 == 1 }
	// extent returns the visual span of the run of one level holding i.
	extent := func(i int) (low, high int) {
		a, b := i, i+1
		for a > 0 && lv[a-1] == lv[i] {
			a--
		}
		for b < n && lv[b] == lv[i] {
			b++
		}
		low, high = pos[a], pos[a]
		for j := a + 1; j < b; j++ {
			low, high = min(low, pos[j]), max(high, pos[j])
		}
		return low, high
	}
	// The ends of the text are the ends of its cores, not of the row,
	// which an editor pads with blanks.
	for _, c := range l.cores {
		if col == c.start {
			if odd(col) {
				return pos[col] + 1
			}
			return pos[col]
		}
		if col < c.end || slices.ContainsFunc(line[c.end:col], func(cell uv.Cell) bool { return !isSpace(cell) }) {
			continue
		}
		// Blanks typed after right-to-left text have no room on its
		// left, so the caret waits at its end.
		rtlText := l.inherit != nil && *l.inherit == 1
		if col > c.end && !rtlText {
			continue
		}
		if odd(c.end - 1) {
			return pos[c.end-1]
		}
		return pos[c.end-1] + 1
	}
	switch {
	case col == 0 || col == n:
		return col
	case lv[col-1] == lv[col]:
		return max(pos[col-1], pos[col])
	case odd(col - 1):
		low, _ := extent(col - 1)
		return low
	case odd(col):
		_, high := extent(col)
		return high + 1
	default:
		// Two left-to-right runs: the caret is where the later one starts.
		low, _ := extent(col)
		return low
	}
}

// LogicalColumn returns the logical column of the cell drawn at column x of
// row y once rows are reordered as [RenderPrompted] does with the same
// prefix. Use it to map a mouse position back onto the text.
func LogicalColumn(rows []uv.Line, y, x, prefix int) int {
	if !enabled.Load() || y < 0 || y >= len(rows) {
		return x
	}
	l := layout(rows, prefix)[y]
	if !l.hasRTL {
		return x
	}
	_, m := reorderMapped(rows[y], l.classes, l.cores, l.inherit)
	if i := slices.Index(m.pos, x); i >= 0 {
		return i
	}
	return x
}

// rowLayout is what reordering one row of a block takes.
type rowLayout struct {
	classes []cellClass
	cores   []core
	inherit *uint8
	hasRTL  bool
}

// layout settles the direction of every row of a block; see [Render].
func layout(lines []uv.Line, prefix int) []rowLayout {
	rows := make([]rowLayout, len(lines))
	var paraDir *uint8
	for y, line := range lines {
		r := &rows[y]
		r.classes, r.hasRTL = classifyLine(line)
		r.cores = coresOf(line, prefix)
		if len(r.cores) == 0 {
			// A blank line or a rule ends the paragraph.
			paraDir, r.hasRTL = nil, false
			continue
		}
		if paraDir == nil || r.cores[0].marked {
			dir := direction(r.classes, r.cores)
			paraDir = &dir
		}
		// The cells of a table row each have their own direction: their
		// columns already fix the order between them.
		if len(r.cores) == 1 {
			r.inherit = paraDir
		}
	}
	return rows
}

func render(s string, prefix int, align bool) string {
	if !enabled.Load() || !containsRTL(s) {
		return s
	}
	// Line breaks are kept as they are, a trailing one included: callers
	// join rendered pieces end to end.
	body := strings.TrimRight(s, "\n")
	trailing := s[len(body):]
	lines := uv.NewStyledString(body).Lines(ansi.GraphemeWidth)
	src := strings.Split(body, "\n")
	if len(src) != len(lines) {
		src = nil
	}
	out := make([]string, len(lines))
	for y, l := range layout(lines, prefix) {
		switch {
		case l.hasRTL:
			reordered, _ := reorderMapped(lines[y], l.classes, l.cores, l.inherit)
			if align && l.inherit != nil && *l.inherit == 1 {
				reordered = mirrorChrome(reordered, l.cores[0])
			}
			out[y] = reordered.Render()
		case src != nil:
			out[y] = src[y]
		default:
			out[y] = lines[y].Render()
		}
	}
	return strings.Join(out, "\n") + trailing
}

// mapping is where the cells of a reordered line ended up.
type mapping struct {
	// pos maps each cell to its column, and level holds the embedding
	// level it was laid out at, zero for chrome. Both are nil when no cell
	// is right-to-left.
	pos   []int
	level []uint8
}

// reorderMapped reorders line, whose cells have been classified and cut
// into cores. A core takes the paragraph direction inherit when it is set
// and its own direction otherwise. classes and cores may be nil to compute
// them without a prefix.
func reorderMapped(line uv.Line, classes []cellClass, cores []core, inherit *uint8) (uv.Line, mapping) {
	if classes == nil {
		classes, _ = classifyLine(line)
	}
	if cores == nil {
		cores = coresOf(line, 0)
	}
	out := append(uv.Line(nil), line...)
	var m mapping
	for i, s := range shapeArabic(out) {
		if s != "" {
			out[i].Content = s
		}
	}
	for _, c := range cores {
		base := direction(classes, []core{c})
		if inherit != nil {
			base = *inherit
		}
		levels := resolveLevels(separateItems(line[c.start:c.end], classes[c.start:c.end]), base)
		if m.pos == nil {
			odd := false
			for _, l := range levels {
				odd = odd || l&1 == 1
			}
			if !odd {
				continue
			}
			m.pos = identity(len(out))
			m.level = make([]uint8, len(out))
		}
		copy(m.level[c.start:c.end], levels)
		order := visualOrder(levels)
		if isIdentity(order) {
			continue
		}
		src := append(uv.Line(nil), out[c.start:c.end]...)
		for v, l := range order {
			cell := src[l]
			if levels[l]&1 == 1 {
				cell.Content = mirror(cell.Content)
			}
			out[c.start+v] = cell
			m.pos[c.start+l] = c.start + v
		}
		leadWideCells(out, &m, c)
	}
	return out, m
}

// separateItems makes the Arabic comma a right-to-left character, so that
// left-to-right items listed with it keep the order of the sentence around
// them. The standard rules join them into one left-to-right phrase, which
// reads backwards there.
func separateItems(line uv.Line, classes []cellClass) []cellClass {
	out, copied := classes, false
	for i, cell := range line {
		// Between digits it separates thousands, not items.
		inNumber := i > 0 && i+1 < len(line) &&
			isDigit(firstRune(line[i-1])) && isDigit(firstRune(line[i+1]))
		if firstRune(cell) != '\u060c' || inNumber {
			continue
		}
		if !copied {
			out, copied = slices.Clone(classes), true
		}
		out[i].class = bidi.R
	}
	return out
}

// leadWideCells puts every wide character of a reordered core back before
// the empty cells it covers, which reversing a run leaves in front of it.
func leadWideCells(out uv.Line, m *mapping, c core) {
	for i := c.start; i < c.end; i++ {
		end := i
		for end < c.end && out[end].IsZero() {
			end++
		}
		if end == i || end >= c.end || out[end].Width != end-i+1 {
			continue
		}
		lead := slices.Index(m.pos, end)
		for k := c.start; k < c.end; k++ {
			if p := m.pos[k]; p >= i && p < end {
				m.pos[k] = p + 1
			}
		}
		m.pos[lead] = i
		wide := out[end]
		copy(out[i+1:end+1], out[i:end])
		out[i] = wide
		i = end
	}
}

func identity(n int) []int {
	pos := make([]int, n)
	for i := range pos {
		pos[i] = i
	}
	return pos
}

func isIdentity(order []int) bool {
	for i, o := range order {
		if i != o {
			return false
		}
	}
	return true
}

// classifyLine classifies every cell of line and reports whether any is
// right-to-left.
// endsWord reports whether cell is a blank, the non-breaking one that pads
// inline code included.
func endsWord(cell uv.Cell) bool {
	return isSpace(cell) || firstRune(cell) == '\u00a0'
}

// attachPathPunctuation makes the punctuation that opens or closes a path or
// flag in a left-to-right word part of it, so that "/tmp/x/" is not broken
// up by the right-to-left text around it.
func attachPathPunctuation(line uv.Line, classes []cellClass) {
	afterLTR := false
	for start := 0; start < len(line); {
		end := start
		for end < len(line) && !endsWord(line[end]) {
			end++
		}
		word := classes[start:end]
		// A bare "--" goes with the command before it.
		if afterLTR && end-start == 2 && firstRune(line[start]) == '-' && firstRune(line[start+1]) == '-' {
			word[0].class, word[1].class = bidi.L, bidi.L
		}
		afterLTR = slices.ContainsFunc(word, func(c cellClass) bool { return c.class == bidi.L }) &&
			!slices.ContainsFunc(word, cellClass.isRTL)
		if slices.ContainsFunc(word, func(c cellClass) bool { return c.class == bidi.L }) &&
			!slices.ContainsFunc(word, cellClass.isRTL) {
			for i := start; i < end; i++ {
				r := firstRune(line[i])
				dotSlash := r == '.' && i+1 < end && firstRune(line[i+1]) == '/'
				if r != '/' && r != '~' && r != '-' && !dotSlash {
					break
				}
				classes[i].class = bidi.L
			}
			for i := end - 1; i >= start && firstRune(line[i]) == '/'; i-- {
				classes[i].class = bidi.L
			}
		}
		start = end + 1
	}
}

func classifyLine(line uv.Line) ([]cellClass, bool) {
	classes := make([]cellClass, len(line))
	hasRTL := false
	for i := range line {
		if line[i].IsZero() {
			// The rest of a wide character stays with it.
			classes[i] = cellClass{class: bidi.BN}
			continue
		}
		classes[i] = classify(firstRune(line[i]))
		hasRTL = hasRTL || classes[i].isRTL()
	}
	if hasRTL {
		attachPathPunctuation(line, classes)
	}
	return classes, hasRTL
}

// containsRTL reports whether s holds a right-to-left character.
func containsRTL(s string) bool {
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r >= 0x0590 && classify(r).isRTL() {
			return true
		}
	}
	return false
}

// core is a span of text between chrome, reordered in place. marked reports
// that a list bullet, number or heading marker precedes it, which makes it
// the start of a paragraph.
type core struct {
	start, end int
	marked     bool
}

// coresOf finds the text cores of line: everything that is neither
// whitespace nor line art, with the chrome trimmed off both ends. The
// first prefix cells are chrome whatever they hold.
func coresOf(line uv.Line, prefix int) []core {
	prefix = max(0, min(prefix, len(line)))
	var cores []core
	for i := prefix; i < len(line); {
		if isSeparator(line[i]) {
			i++
			continue
		}
		end := i
		for end < len(line) && !isSeparator(line[end]) {
			end++
		}
		start, marked := stripPrefix(line, i, end)
		stop := stripSuffix(line, start, end)
		if start < stop {
			cores = append(cores, core{start, stop, marked})
		}
		i = end
	}
	return cores
}

// stripPrefix returns the first cell of the text in [i, end) and whether a
// list or heading marker precedes it: indentation, bullets, numbers with a
// dot or paren, and the hashes of a heading are chrome and keep their
// columns.
func stripPrefix(line uv.Line, i, end int) (int, bool) {
	marked := false
	for i < end {
		r := firstRune(line[i])
		switch {
		case isSpace(line[i]):
			i++
		case r == '#':
			j := i
			for j < end && firstRune(line[j]) == '#' {
				j++
			}
			if j == end || !isSpace(line[j]) {
				return i, marked
			}
			marked, i = true, j+1
		case r >= '0' && r <= '9':
			j := i
			for j < end && isDigit(firstRune(line[j])) {
				j++
			}
			if j+1 >= end || !isSpace(line[j+1]) || (firstRune(line[j]) != '.' && firstRune(line[j]) != ')') {
				return i, marked
			}
			marked, i = true, j+2
		case isMarker(r):
			if i+1 >= end || !isSpace(line[i+1]) {
				return i, marked
			}
			marked, i = true, i+2
		default:
			return i, marked
		}
	}
	return i, marked
}

func stripSuffix(line uv.Line, start, end int) int {
	for end > start && isSpace(line[end-1]) {
		end--
	}
	return end
}

func firstRune(cell uv.Cell) rune {
	r, _ := utf8.DecodeRuneInString(cell.Content)
	return r
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

func isSpace(cell uv.Cell) bool {
	return cell.Content == " " || cell.Content == "\t"
}

// isSeparator reports whether the cell draws part of a border or other
// line art, which the text on either side of it is laid out independently
// of: the cells of a table row each keep their column.
func isSeparator(cell uv.Cell) bool {
	r := firstRune(cell)
	return r >= 0x2500 && r <= 0x259F
}

// markerRunes are the glyphs renderers put before list items, quotes and
// prompts.
const markerRunes = "•◦▪▫●○■□‣⁃·►▸▻-*+.>»›❯→"

func isMarker(r rune) bool {
	return strings.ContainsRune(markerRunes, r)
}

// direction returns the paragraph level of the first core in cores, or of
// all of classes without cores: 1 when the text reads right-to-left and 0
// when it reads left-to-right.
//
// The first strong character decides, as the dir attribute does in HTML,
// with two exceptions for prose. Text that opens with a right-to-left word
// but is mostly left-to-right words reads left-to-right, as in an English
// explanation of a Persian phrase. And text that opens with a left-to-right run
// still reads right-to-left when right-to-left letters outnumber the
// left-to-right ones clearly, so a Persian sentence that starts with an
// English word or a code span is laid out around it rather than after it.
// A line with code in it is left to the first character, as code keeps its
// own order even when a string literal in it is Persian.
func direction(classes []cellClass, cores []core) uint8 {
	span := core{0, len(classes), false}
	if len(cores) > 0 {
		span = cores[0]
	}
	seen, firstRTL := false, false
	nRTL, nLTR := 0, 0
	code := false
	for _, c := range classes[span.start:span.end] {
		code = code || c.code
		if !c.isStrong() {
			continue
		}
		if !seen {
			seen, firstRTL = true, c.isRTL()
		}
		if c.isRTL() {
			nRTL++
		} else {
			nLTR++
		}
	}
	switch {
	case !seen, !firstRTL && (code || 2*nRTL <= 3*nLTR):
		return 0
	case firstRTL && mostlyLTRWords(classes[span.start:span.end]):
		return 0
	default:
		return 1
	}
}

// mostlyLTRWords reports whether the left-to-right words of classes are
// more than twice the right-to-left ones. It counts words, not letters, so
// that a long file path or identifier weighs no more than any other word.
func mostlyLTRWords(classes []cellClass) bool {
	nRTL, nLTR := 0, 0
	counted := false
	for _, c := range classes {
		switch {
		case c.class == bidi.WS || c.class == bidi.S:
			counted = false
		case !counted && c.isStrong():
			counted = true
			if c.isRTL() {
				nRTL++
			} else {
				nLTR++
			}
		}
	}
	return nLTR > 2*nRTL
}

// TerminalBidi reports whether the terminal a program runs in is one known
// to apply the bidirectional algorithm itself, which would reverse the
// reordering here a second time. VTE orders text too but is not listed, as
// it stops when asked to with [TerminalMode]. getenv reads the environment and version
// is the terminal's reply to XTVERSION, when it gave one. Terminals that do
// not identify themselves are assumed to need the reordering.
func TerminalBidi(getenv func(string) string, version string) bool {
	term := getenv("TERM")
	program := getenv("TERM_PROGRAM")
	v := strings.ToLower(version)
	switch {
	case strings.HasPrefix(term, "foot"),
		strings.HasPrefix(v, "foot"),
		strings.EqualFold(program, "wezterm"),
		strings.Contains(v, "wezterm"),
		getenv("WEZTERM_PANE") != "",
		getenv("WEZTERM_EXECUTABLE") != "",
		strings.EqualFold(program, "konsole"),
		strings.Contains(v, "konsole"),
		getenv("KONSOLE_VERSION") != "":
		return true
	}
	return false
}
