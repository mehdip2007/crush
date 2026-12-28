package rtl

import (
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/bidi"
)

// cellClass is what the bidi algorithm needs to know about a cell: the
// class of its first rune, whether that rune is one half of a bracket pair
// (rule N0), and whether it is punctuation that marks the text as code.
type cellClass struct {
	class   bidi.Class
	bracket int8 // 1 for an opening bracket, -1 for a closing one, 0 otherwise
	pair    rune // the opening bracket of the pair, on both halves
	code    bool
}

// codePunctuation is the ASCII punctuation code is written with, which
// prose rarely holds.
const codePunctuation = "=\"'()[]{}<>|\\`_+*%&~^@$;:"

func classify(r rune) cellClass {
	props, _ := bidi.LookupRune(r)
	c := cellClass{class: props.Class()}
	switch {
	case props.IsOpeningBracket():
		c.bracket, c.pair = 1, r
	case props.IsBracket():
		c.bracket, c.pair = -1, mirrored[r]
	}
	if r < utf8.RuneSelf {
		c.code = strings.ContainsRune(codePunctuation, r)
	}
	return c
}

// isRTL reports whether the class is right-to-left: Arabic and Hebrew
// letters, and the digits written with them.
func (c cellClass) isRTL() bool {
	return c.class == bidi.R || c.class == bidi.AL || c.class == bidi.AN
}

// isStrong reports whether the class is one a paragraph direction or a
// neutral run can be resolved from.
func (c cellClass) isStrong() bool {
	return c.class == bidi.L || c.isRTL()
}

// removed reports whether a class takes no part in the algorithm (rule X9):
// boundary neutrals and the explicit formatting characters, which are not
// supported.
func removed(c bidi.Class) bool {
	return c == bidi.BN || c == bidi.Control
}

// resolveLevels assigns an embedding level to every cell of a line whose
// paragraph level is base (0 for left-to-right, 1 for right-to-left),
// following the implicit rules of UAX #9: W1-W7, N0-N2 and I1-I2. A cell at
// an odd level is displayed right-to-left.
//
// Explicit embeddings, overrides and isolates are not supported; they are
// removed like boundary neutrals and take the level of the cell before
// them, so they stay attached to it.
func resolveLevels(cells []cellClass, base uint8) []uint8 {
	n := len(cells)
	levels := make([]uint8, n)
	var idx []int
	for i, c := range cells {
		if !removed(c.class) {
			idx = append(idx, i)
		}
	}
	for i := range levels {
		levels[i] = base
	}
	if len(idx) == 0 {
		return levels
	}

	types := make([]bidi.Class, len(idx))
	for k, i := range idx {
		types[k] = cells[i].class
	}
	// The start and end of the sequence resolve like the paragraph.
	sos := bidi.L
	if base&1 == 1 {
		sos = bidi.R
	}
	eos := sos

	// W1. A non-spacing mark takes the type of the previous character.
	prev := sos
	for k, t := range types {
		if t == bidi.NSM {
			types[k] = prev
		} else {
			prev = t
		}
	}

	// W2. A European number after an Arabic letter is an Arabic number.
	lastStrong := sos
	for k, t := range types {
		switch {
		case t == bidi.L || t == bidi.R || t == bidi.AL:
			lastStrong = t
		case t == bidi.EN && lastStrong == bidi.AL:
			types[k] = bidi.AN
		}
	}

	// W3. Arabic letters are right-to-left.
	for k, t := range types {
		if t == bidi.AL {
			types[k] = bidi.R
		}
	}

	// W4. A single separator between two numbers of one kind is a number
	// of that kind.
	for k := 1; k < len(types)-1; k++ {
		t := types[k]
		if t != bidi.ES && t != bidi.CS {
			continue
		}
		switch {
		case types[k-1] == bidi.EN && types[k+1] == bidi.EN:
			types[k] = bidi.EN
		case t == bidi.CS && types[k-1] == bidi.AN && types[k+1] == bidi.AN:
			types[k] = bidi.AN
		}
	}

	// W5. A run of European terminators next to a European number is a
	// European number too.
	for k := 0; k < len(types); k++ {
		if types[k] != bidi.ET {
			continue
		}
		end := k
		for end < len(types) && types[end] == bidi.ET {
			end++
		}
		t := sos
		if k > 0 {
			t = types[k-1]
		}
		if t != bidi.EN {
			t = eos
			if end < len(types) {
				t = types[end]
			}
		}
		if t == bidi.EN {
			for j := k; j < end; j++ {
				types[j] = bidi.EN
			}
		}
		k = end
	}

	// W6. The remaining separators and terminators are neutrals.
	for k, t := range types {
		if t == bidi.ES || t == bidi.ET || t == bidi.CS {
			types[k] = bidi.ON
		}
	}

	// W7. A European number that follows a left-to-right strong character
	// is left-to-right itself.
	prevStrong := sos
	for k, t := range types {
		switch {
		case t == bidi.L || t == bidi.R:
			prevStrong = t
		case t == bidi.EN && prevStrong == bidi.L:
			types[k] = bidi.L
		}
	}

	resolveBrackets(types, cells, idx, sos, dirEmbed(base))

	// N1 and N2. A run of neutrals takes the direction of the strong
	// characters around it when they agree, with numbers acting
	// right-to-left, and the paragraph direction otherwise.
	for k := 0; k < len(types); {
		if !isNeutral(types[k]) {
			k++
			continue
		}
		end := k
		for end < len(types) && isNeutral(types[end]) {
			end++
		}
		lead, trail := sos, eos
		if k > 0 {
			lead = types[k-1]
		}
		if end < len(types) {
			trail = types[end]
		}
		if lead == bidi.EN || lead == bidi.AN {
			lead = bidi.R
		}
		if trail == bidi.EN || trail == bidi.AN {
			trail = bidi.R
		}
		resolved := lead
		if lead != trail {
			resolved = sos
		}
		for j := k; j < end; j++ {
			types[j] = resolved
		}
		k = end
	}

	// I1 and I2. Right-to-left characters in a left-to-right paragraph go
	// up one level, left-to-right characters and numbers in a
	// right-to-left paragraph go up one level, and numbers in a
	// left-to-right paragraph go up two.
	lv := make([]uint8, len(types))
	for k, t := range types {
		l := base
		switch {
		case base&1 == 1:
			if t != bidi.R {
				l++
			}
		case t == bidi.R:
			l++
		case t == bidi.AN || t == bidi.EN:
			l += 2
		}
		lv[k] = l
	}

	// X9. A removed cell takes the level of the cell before it.
	level, k := base, 0
	for i := range levels {
		if k < len(idx) && idx[k] == i {
			level = lv[k]
			k++
		}
		levels[i] = level
	}
	return levels
}

func dirEmbed(base uint8) bidi.Class {
	if base&1 == 1 {
		return bidi.R
	}
	return bidi.L
}

func isNeutral(t bidi.Class) bool {
	return t == bidi.B || t == bidi.S || t == bidi.WS || t == bidi.ON
}

// resolveBrackets applies rule N0 to types, the current types of the cells
// idx: both brackets of a pair take the direction of the strong character
// inside the pair when it matches the paragraph direction, the direction of
// the strong character before the pair when the pair holds the opposite
// one, and the paragraph direction otherwise. Numbers count as
// right-to-left here.
func resolveBrackets(types []bidi.Class, cells []cellClass, idx []int, sos, dirEmbed bidi.Class) {
	// BD16. Pair each closing bracket with the nearest unmatched opener of
	// its kind.
	var openers []int
	type pair struct{ opener, closer int }
	var pairs []pair
	for k := range types {
		c := &cells[idx[k]]
		if c.bracket == 0 || types[k] != bidi.ON {
			continue
		}
		if c.bracket > 0 {
			openers = append(openers, k)
			continue
		}
		for j := len(openers) - 1; j >= 0; j-- {
			if cells[idx[openers[j]]].pair == c.pair {
				pairs = append(pairs, pair{openers[j], k})
				openers = openers[:j]
				break
			}
		}
	}
	if len(pairs) == 0 {
		return
	}
	sort.Slice(pairs, func(a, b int) bool { return pairs[a].opener < pairs[b].opener })

	strong := func(k int) bidi.Class {
		switch types[k] {
		case bidi.EN, bidi.AN, bidi.AL, bidi.R:
			return bidi.R
		case bidi.L:
			return bidi.L
		}
		return bidi.ON
	}
	for _, p := range pairs {
		dirPair, opposite := bidi.ON, bidi.ON
		for k := p.opener + 1; k < p.closer; k++ {
			d := strong(k)
			if d == bidi.ON {
				continue
			}
			if d == dirEmbed {
				dirPair = d
				break
			}
			opposite = d
		}
		if dirPair == bidi.ON {
			dirPair = opposite
		}
		// No strong character inside: leave the brackets to N1 and N2.
		if dirPair == bidi.ON {
			continue
		}
		if dirPair != dirEmbed {
			before := sos
			for k := p.opener - 1; k >= 0; k-- {
				if d := strong(k); d != bidi.ON {
					before = d
					break
				}
			}
			if before == dirEmbed {
				dirPair = dirEmbed
			}
		}
		// Marks on a bracket follow it to its new direction.
		for _, b := range []int{p.opener, p.closer} {
			types[b] = dirPair
			for k := b + 1; k < len(types) && cells[idx[k]].class == bidi.NSM; k++ {
				types[k] = dirPair
			}
		}
	}
}

// visualOrder applies rule L2 to levels: it returns, for every column of
// the line, the index of the logical cell displayed there.
func visualOrder(levels []uint8) []int {
	order := make([]int, len(levels))
	for i := range order {
		order[i] = i
	}
	highest, lowestOdd := 0, 1<<8
	for _, l := range levels {
		highest = max(highest, int(l))
		if l&1 == 1 {
			lowestOdd = min(lowestOdd, int(l))
		}
	}
	for l := highest; l >= lowestOdd; l-- {
		for i := 0; i < len(levels); {
			if levels[i] < uint8(l) {
				i++
				continue
			}
			j := i + 1
			for j < len(levels) && levels[j] >= uint8(l) {
				j++
			}
			for a, b := i, j-1; a < b; a, b = a+1, b-1 {
				order[a], order[b] = order[b], order[a]
			}
			i = j
		}
	}
	return order
}
