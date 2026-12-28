package rtl

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Positional forms from the Arabic Presentation Forms-B block, by letter.
const (
	alefIso, alefFin               = "\uFE8D", "\uFE8E"
	behIso, behFin, behIni, behMed = "\uFE8F", "\uFE90", "\uFE91", "\uFE92"
	tehFin, tehIni, tehMed         = "\uFE96", "\uFE97", "\uFE98"
	khahIni                        = "\uFEA7"
	dalIso                         = "\uFEA9"
	rehIso, rehFin                 = "\uFEAD", "\uFEAE"
	zainIso                        = "\uFEAF"
	seenIni, seenMed               = "\uFEB3", "\uFEB4"
	wawIso, wawFin                 = "\uFEED", "\uFEEE"
	fehIni                         = "\uFED3"
	kafFin, kafIni                 = "\uFEDA", "\uFEDB"
	lamFin                         = "\uFEDE"
	meemIso, meemIni               = "\uFEE1", "\uFEE3"
	noonIni, noonFin, noonMed      = "\uFEE7", "\uFEE6", "\uFEE8"
	yehIni, yehMed                 = "\uFEF3", "\uFEF4"
	farsiYehFin                    = "\uFBFD"
)

func TestShapeArabic(t *testing.T) {
	cases := []struct{ name, in, want string }{
		// Seen, lam and alef join; alef does not join forward, so the
		// meem after it stands alone.
		{"word", "\u0633\u0644\u0627\u0645", seenIni + "\uFEE0" + alefFin + meemIso},
		{"beh after alef stands alone", "\u0627\u0628", alefIso + behIso},
		{"beh joins to alef", "\u0628\u0627", behIni + alefFin},
		{"space breaks joining", "\u0628 \u0628", behIso + " " + behIso},
		// The non-joiner blocks joining, the joiner causes it.
		{"non-joiner", "\u0645\u06CC\u200C\u0631\u0648\u0645", meemIni + farsiYehFin + "\u200C" + rehIso + wawIso + meemIso},
		{"joiner", "\u0628\u200D\u0628", behIni + "\u200D" + behFin},
		{"marks keep joining", "\u0628\u064E\u0628", behIni + "\u064E" + behFin},
		{"mark on an isolated letter", "\u0628\u064E", behIso + "\u064E"},
		{"lam alef stays two cells", "\u0644\u0627", "\uFEDF" + alefFin},
		{"right-joining letters do not join each other", "\u062F\u0648\u0633\u062A", dalIso + wawIso + seenIni + tehFin},
		{"latin untouched", "go build", "go build"},
		{"already presented", "\uFE8F", "\uFE8F"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := lineOf(t, tc.in)
			shaped := shapeArabic(line)
			var got string
			for i := range line {
				if shaped != nil && shaped[i] != "" {
					got += shaped[i]
				} else {
					got += line[i].Content
				}
			}
			require.Equal(t, tc.want, got)
		})
	}
}

func TestUnshapeArabic(t *testing.T) {
	require.Equal(t, "\u0633\u0644\u0627\u0645", unshapeArabic(seenIni+"\uFEE0"+alefFin+meemIso))
	require.Equal(t, "\u0645\u06CC\u200C\u0631\u0648\u0645", unshapeArabic(meemIni+farsiYehFin+"\u200C"+rehIso+wawIso+meemIso))
	require.Equal(t, "abc", unshapeArabic("abc"))
	require.Equal(t, "a\uFE70b", unshapeArabic("a\uFE70b"), "a tail fragment is not a letter form")
}

func TestMirror(t *testing.T) {
	require.Equal(t, ")", mirror("("))
	require.Equal(t, "(", mirror(")"))
	require.Equal(t, "]", mirror("["))
	require.Equal(t, "»", mirror("«"))
	require.Equal(t, "\uFF09", mirror("\uFF08"))
	require.Equal(t, "a", mirror("a"))
	require.Equal(t, "\uFEB1", mirror("\uFEB1"))
	require.Equal(t, ")\u0301", mirror("(\u0301"), "marks after the bracket stay")
}

func TestJoiningType(t *testing.T) {
	require.Equal(t, joinDual, joiningType('\u0628'))
	require.Equal(t, joinRight, joiningType('\u0627'))
	require.Equal(t, joinCausing, joiningType('\u200D'))
	require.Equal(t, joinCausing, joiningType('\u0640'))
	require.Equal(t, joinNonJoining, joiningType('\u200C'))
	require.Equal(t, joinTransparent, joiningType('\u064E'), "a mark is transparent")
	require.Equal(t, joinNonJoining, joiningType('a'))
	require.Equal(t, joinNonJoining, joiningType(' '))
}
