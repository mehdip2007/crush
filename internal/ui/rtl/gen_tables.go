//go:build ignore

// gen_tables.go writes tables.go from the Unicode Character Database:
// joining types from ArabicShaping.txt, mirroring glyphs from
// BidiMirroring.txt and the Arabic presentation forms from UnicodeData.txt.
//
// The files are downloaded from -url unless -dir names a directory that
// already holds them.
//
//go:generate go run gen_tables.go
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/format"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
)

const files = "UnicodeData.txt ArabicShaping.txt BidiMirroring.txt"

func main() {
	url := flag.String("url", "https://www.unicode.org/Public/16.0.0/ucd", "URL of the Unicode Character Database to download")
	dir := flag.String("dir", "", "directory holding the Unicode data files (downloads when empty)")
	out := flag.String("out", "tables.go", "output file")
	flag.Parse()
	if err := run(*url, *dir, *out); err != nil {
		fmt.Fprintln(os.Stderr, "gen_tables:", err)
		os.Exit(1)
	}
}

func run(url, dir, out string) error {
	if dir == "" {
		tmp, err := os.MkdirTemp("", "ucd")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		for _, name := range strings.Fields(files) {
			if err := download(url+"/"+name, tmp+"/"+name); err != nil {
				return err
			}
		}
		dir = tmp
	}

	gc, forms, err := readUnicodeData(dir + "/UnicodeData.txt")
	if err != nil {
		return err
	}
	joining, err := readArabicShaping(dir+"/ArabicShaping.txt", gc)
	if err != nil {
		return err
	}
	mirrors, err := readMirroring(dir + "/BidiMirroring.txt")
	if err != nil {
		return err
	}
	source, err := format.Source([]byte(render(joining, forms, mirrors)))
	if err != nil {
		return err
	}
	return os.WriteFile(out, source, 0o644)
}

func download(url, path string) error {
	res, err := http.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, res.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, res.Body)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// scan calls fn for every non-empty, non-comment line of a data file,
// split on semicolons with surrounding spaces trimmed.
func scan(path string, fn func(fields []string) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ";")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		if err := fn(parts); err != nil {
			return fmt.Errorf("%s: %q: %w", path, line, err)
		}
	}
	return sc.Err()
}

func hex(s string) (rune, error) {
	v, err := strconv.ParseInt(s, 16, 32)
	if err != nil {
		return 0, err
	}
	return rune(v), nil
}

// readUnicodeData returns the general category of every character and the
// presentation forms of every Arabic letter, indexed by isolated, final,
// initial and medial. A form the letter lacks is zero.
func readUnicodeData(path string) (map[rune]string, map[rune][4]rune, error) {
	gc := make(map[rune]string)
	forms := make(map[rune][4]rune)
	err := scan(path, func(f []string) error {
		if len(f) < 6 {
			return nil
		}
		cp, err := hex(f[0])
		if err != nil {
			return err
		}
		gc[cp] = f[2]
		tag, base, ok := strings.Cut(strings.TrimPrefix(f[5], "<"), "> ")
		if !ok || strings.ContainsAny(base, " ") {
			return nil
		}
		slot := -1
		switch tag {
		case "isolated":
			slot = 0
		case "final":
			slot = 1
		case "initial":
			slot = 2
		case "medial":
			slot = 3
		}
		if slot < 0 {
			return nil
		}
		letter, err := hex(base)
		if err != nil {
			return err
		}
		group := forms[letter]
		group[slot] = cp
		forms[letter] = group
		return nil
	})
	return gc, forms, err
}

// Joining types, as in tables.go.
const (
	joinNonJoining byte = iota
	joinDual
	joinRight
	joinLeft
	joinCausing
)

// readArabicShaping returns the joining type of every Arabic-script
// character whose type differs from its default. Unlisted characters are
// transparent when their general category is a mark or format character and
// non-joining otherwise, so those are the only non-joining entries kept.
func readArabicShaping(path string, gc map[rune]string) (map[rune]byte, error) {
	types := make(map[rune]byte)
	err := scan(path, func(f []string) error {
		if len(f) < 3 {
			return nil
		}
		cp, err := hex(f[0])
		if err != nil {
			return err
		}
		if cp != 0x200C && cp != 0x200D && cp > 0x08FF {
			return nil
		}
		var t byte
		switch f[2] {
		case "D":
			t = joinDual
		case "R":
			t = joinRight
		case "L":
			t = joinLeft
		case "C":
			t = joinCausing
		case "U":
			switch gc[cp] {
			case "Mn", "Me", "Cf":
				t = joinNonJoining
			default:
				return nil
			}
		default:
			return nil
		}
		types[cp] = t
		return nil
	})
	return types, err
}

// readMirroring returns every mirroring pair in both directions.
func readMirroring(path string) (map[rune]rune, error) {
	mirrors := make(map[rune]rune)
	err := scan(path, func(f []string) error {
		if len(f) < 2 {
			return nil
		}
		a, err := hex(f[0])
		if err != nil {
			return err
		}
		b, err := hex(f[1])
		if err != nil {
			return err
		}
		mirrors[a] = b
		mirrors[b] = a
		return nil
	})
	return mirrors, err
}

func render(joining map[rune]byte, forms map[rune][4]rune, mirrors map[rune]rune) string {
	var b strings.Builder
	b.WriteString(`// Code generated by gen_tables.go; DO NOT EDIT.
//
// Generated from the Unicode 16.0.0 Character Database (ArabicShaping.txt,
// BidiMirroring.txt and UnicodeData.txt). Run go generate to refresh.
//
// The data is Copyright (c) 1991-2024 Unicode, Inc., used under the Unicode
// License v3: https://www.unicode.org/license.txt

package rtl

// Joining types, named as in ArabicShaping.txt.
const (
	joinNonJoining byte = iota
	joinDual
	joinRight
	joinLeft
	joinCausing
)

// joiningTypes lists every character whose joining type differs from its
// default: a joining or causing type, or non-joining where a mark or format
// character would otherwise be transparent. A character missing from the
// table is transparent when it is a mark or format character and
// non-joining otherwise.
var joiningTypes = map[rune]byte{
`)
	writeSorted(&b, joining, func(r rune, t byte) {
		fmt.Fprintf(&b, "\t0x%04X: join%s,\n", r, joiningName(t))
	})
	b.WriteString(`}

// arabicForms are the positional presentation forms of one Arabic letter.
// A form the letter lacks is zero: right-joining letters have no initial or
// medial form.
type arabicForms struct {
	isolated, final, initial, medial rune
}

// arabicLetters maps each Arabic letter that has presentation forms to
// them, so Arabic text can be shaped without a shaping engine.
var arabicLetters = map[rune]arabicForms{
`)
	writeSorted(&b, forms, func(r rune, f [4]rune) {
		fmt.Fprintf(&b, "\t0x%04X: {0x%04X, 0x%04X, 0x%04X, 0x%04X},\n", r, f[0], f[1], f[2], f[3])
	})
	b.WriteString(`}

// mirrored maps each character that has a mirroring glyph to that glyph.
var mirrored = map[rune]rune{
`)
	writeSorted(&b, mirrors, func(r, m rune) {
		fmt.Fprintf(&b, "\t0x%04X: 0x%04X,\n", r, m)
	})
	b.WriteString("}\n")
	return b.String()
}

func writeSorted[V any](b *strings.Builder, m map[rune]V, write func(rune, V)) {
	keys := make([]rune, 0, len(m))
	for r := range m {
		keys = append(keys, r)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, r := range keys {
		write(r, m[r])
	}
}

func joiningName(t byte) string {
	switch t {
	case joinDual:
		return "Dual"
	case joinRight:
		return "Right"
	case joinLeft:
		return "Left"
	case joinCausing:
		return "Causing"
	default:
		return "NonJoining"
	}
}
