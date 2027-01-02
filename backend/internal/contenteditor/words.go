package contenteditor

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The editor counts words the same way
// (frontend/src/client/features/content-editor/scoring-text.ts). Both read
// the cases in sitepublish/testdata/stuffing.json; change them together.

// unspacedScripts are written without spaces between words.
var unspacedScripts = []*unicode.RangeTable{
	unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar,
}

// Marks (\p{M}) keep Devanagari and other vowel signs inside their word.
var wordPattern = regexp.MustCompile(`[\p{L}\p{M}\p{N}]+(?:['’-][\p{L}\p{M}\p{N}]+)*`)

// isUnspaced reports whether r belongs to a script without spaces. "ー"
// lengthens a katakana vowel but belongs to no single script.
func isUnspaced(r rune) bool { return r == 'ー' || unicode.In(r, unspacedScripts...) }

// Tokens splits text into lowercase words. Each character of a script
// without spaces is its own token.
func Tokens(text string) []string {
	var tokens []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			tokens = append(tokens, word.String())
			word.Reset()
		}
	}
	for _, r := range strings.ToLower(norm.NFKC.String(text)) {
		switch {
		case isUnspaced(r):
			flush()
			tokens = append(tokens, string(r))
		case unicode.In(r, unicode.L, unicode.M, unicode.N):
			word.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return tokens
}

// CountWords counts the words in text. In scripts without spaces two
// characters count as one word, close to their average word length.
func CountWords(text string) int {
	unspaced := 0
	spaced := strings.Map(func(r rune) rune {
		if isUnspaced(r) {
			unspaced++
			return ' '
		}
		return r
	}, text)
	return len(wordPattern.FindAllString(spaced, -1)) + (unspaced+1)/2
}
