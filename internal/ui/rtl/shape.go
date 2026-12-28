package rtl

import (
	"unicode"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
)

// joinTransparent marks a mark or format character that joining looks
// through. It is not in the generated table, which only lists characters
// whose type differs from their default.
const joinTransparent = joinCausing + 1

// joiningType returns the joining type of r: a character missing from the
// table is transparent when it is a mark or format character and
// non-joining otherwise.
func joiningType(r rune) byte {
	if t, ok := joiningTypes[r]; ok {
		return t
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return joinTransparent
	}
	return joinNonJoining
}

// shapeArabic returns the content each cell of line takes when its Arabic
// letters are replaced by the positional form their neighbours call for,
// and "" for a cell that keeps its content. A letter joins to the letter
// before it when that is dual- or left-joining, and to the one after it
// when that is dual- or right-joining, looking through marks and the zero
// width joiner, which joins both ways; the zero width non-joiner stops the
// search. Letters without presentation forms keep their content.
func shapeArabic(line uv.Line) []string {
	var shaped []string
	for i := range line {
		base, _ := utf8.DecodeRuneInString(line[i].Content)
		forms, ok := arabicLetters[base]
		if !ok {
			continue
		}
		before, after := joinsBefore(line, i), joinsAfter(line, i)
		var form rune
		switch {
		case before && after && forms.medial != 0:
			form = forms.medial
		case before && forms.final != 0:
			form = forms.final
		case after && forms.initial != 0:
			form = forms.initial
		default:
			form = forms.isolated
		}
		if form == base {
			continue
		}
		if shaped == nil {
			shaped = make([]string, len(line))
		}
		shaped[i] = string(form) + line[i].Content[utf8.RuneLen(base):]
	}
	return shaped
}

// joinsBefore reports whether the letter in cell i joins to the character
// before it: the last non-transparent rune of the cells before it is
// dual-, left- or join-causing.
func joinsBefore(line uv.Line, i int) bool {
	for j := i - 1; j >= 0; j-- {
		content := line[j].Content
		for len(content) > 0 {
			r, _ := utf8.DecodeLastRuneInString(content)
			if t := joiningType(r); t != joinTransparent {
				return t == joinDual || t == joinLeft || t == joinCausing
			}
			content = content[:len(content)-utf8.RuneLen(r)]
		}
	}
	return false
}

// joinsAfter reports whether the letter in cell i joins to the character
// after it: the first non-transparent rune of the rest of its own cell and
// then of the following cells is dual-, right- or join-causing. A zero
// width non-joiner ends a cluster, so it is found in the letter's own cell.
func joinsAfter(line uv.Line, i int) bool {
	_, size := utf8.DecodeRuneInString(line[i].Content)
	rest := line[i].Content[size:]
	for j := i; ; j++ {
		for len(rest) > 0 {
			r, size := utf8.DecodeRuneInString(rest)
			if t := joiningType(r); t != joinTransparent {
				return t == joinDual || t == joinRight || t == joinCausing
			}
			rest = rest[size:]
		}
		if j+1 >= len(line) {
			return false
		}
		rest = line[j+1].Content
	}
}

// baseLetter maps a presentation form back to its letter.
var baseLetter = func() map[rune]rune {
	m := make(map[rune]rune)
	for base, forms := range arabicLetters {
		for _, form := range []rune{forms.isolated, forms.final, forms.initial, forms.medial} {
			if form != 0 {
				m[form] = base
			}
		}
	}
	return m
}()

// unshapeArabic returns content with every Arabic presentation form
// replaced by its letter.
func unshapeArabic(content string) string {
	var out []rune
	for i, r := range content {
		if base, ok := baseLetter[r]; ok {
			if out == nil {
				out = []rune(content[:i])
			}
			r = base
		}
		if out != nil {
			out = append(out, r)
		}
	}
	if out == nil {
		return content
	}
	return string(out)
}

// mirror returns content with its first rune replaced by the rune whose
// glyph is that rune's mirror image, or content unchanged. Rule L4 mirrors
// brackets and other paired symbols displayed right-to-left, so a bracket
// that opens toward the text on one side keeps opening toward it.
func mirror(content string) string {
	r, size := utf8.DecodeRuneInString(content)
	if m, ok := mirrored[r]; ok {
		return string(m) + content[size:]
	}
	return content
}
