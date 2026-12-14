package ugc

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const PathEnv = "UGC_DENY_LIST_PATH"

// swaps are the characters commonly typed in place of a letter to slip past a
// filter ("sh1t", "a$$").
var swaps = map[rune]string{
	'a': "@4", 'b': "8", 'e': "3", 'g': "9", 'i': "1!|", 'l': "1|", 'o': "0", 's': "$5", 't': "7+",
}

var digitRun = regexp.MustCompile(`\pN{3}`)

type Filter struct {
	patterns []*regexp.Regexp
}

func LoadFromEnv() (*Filter, error) {
	path := strings.TrimSpace(os.Getenv(PathEnv))
	if path == "" {
		return nil, fmt.Errorf("missing required env var: %s", PathEnv)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", PathEnv, err)
	}
	if !utf8.Valid(b) {
		return nil, errors.New("UGC deny list is not valid UTF-8")
	}
	var terms []string
	scanner := bufio.NewScanner(strings.NewReader(string(b)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		terms = append(terms, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("parse UGC deny list: %w", err)
	}
	return New(terms)
}

// New compiles one pattern per term. A term matches as a whole word (or
// phrase), plus an optional plural "s", through case, repeated letters
// ("fuuuck"), character swaps ("sh1t"), and punctuation or spacing between
// its letters ("f.u.c.k", "f u c k"). A term ending in "*" is a stem and
// also matches any word it begins ("fuck*" matches "fucking").
func New(terms []string) (*Filter, error) {
	f := &Filter{}
	for _, term := range terms {
		pattern, ok := termPattern(term)
		if !ok {
			continue
		}
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("compile deny term: %w", err)
		}
		f.patterns = append(f.patterns, compiled)
	}
	if len(f.patterns) == 0 {
		return nil, errors.New("UGC deny list is empty")
	}
	return f, nil
}

func termPattern(term string) (string, bool) {
	stem := strings.HasSuffix(term, "*")
	words := strings.FieldsFunc(normalize(strings.TrimSuffix(term, "*")), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(words) == 0 {
		return "", false
	}
	// Compact: each letter may repeat, and punctuation (not spaces) may sit
	// between the letters of a word; anything may sit between its words.
	// Spaced: every letter stands apart ("f u c k"), which keeps a short term
	// from matching across ordinary words ("an al"). It takes no swaps, which
	// would find terms in lists of numbers.
	var compact, spaced []string
	for _, word := range words {
		var letters []string
		for _, r := range word {
			letters = append(letters, letterClass(r)+"+")
			spaced = append(spaced, regexp.QuoteMeta(string(r)))
		}
		compact = append(compact, strings.Join(letters, `[^\pL\pN\s]*`))
	}
	suffix := letterClass('s') + "*"
	if stem {
		suffix = `[\pL\pN]*`
	}
	return `[^\pL\pN](?:` + strings.Join(compact, `[^\pL\pN]*`) + suffix + `|` +
		strings.Join(spaced, `[^\pL\pN]+`) + `)[^\pL\pN]`, true
}

func letterClass(r rune) string {
	return "[" + regexp.QuoteMeta(string(r)+swaps[r]) + "]"
}

func (f *Filter) Rejects(text string) bool {
	padded := " " + normalize(text) + " "
	for _, pattern := range f.patterns {
		for start := 0; ; {
			loc := pattern.FindStringIndex(padded[start:])
			if loc == nil {
				break
			}
			// A match with no letters, or with three digits in a row, is a
			// number ("455 lb" is not "ass", "t:117" is not "tit"), so look
			// again from its last boundary.
			match := padded[start+loc[0] : start+loc[1]]
			if strings.IndexFunc(match, unicode.IsLetter) >= 0 && !digitRun.MatchString(match) {
				return true
			}
			_, size := utf8.DecodeLastRuneInString(match)
			start += loc[1] - size
		}
	}
	return false
}

func normalize(s string) string {
	return norm.NFKC.String(cases.Fold().String(norm.NFKC.String(s)))
}
