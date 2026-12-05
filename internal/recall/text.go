package recall

import (
	"html"
	"regexp"
	"strings"
	"unicode"
)

// isSpace follows the whitespace set of Python str.split and str.strip.
func isSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// isWord follows the \w class of Python regular expressions.
func isWord(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

// isAlnum is the ASCII class [A-Z0-9] for upper-case recall text.
func isAlnum(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func strip(s string) string { return strings.TrimFunc(s, isSpace) }

// collapse joins the words of s with single spaces.
func collapse(s string) string { return strings.Join(strings.FieldsFunc(s, isSpace), " ") }

var tagRE = regexp.MustCompile(`<[^>]+>`)

// clean drops HTML tags, decodes entities, and collapses spaces.
func clean(s string) string {
	return collapse(html.UnescapeString(tagRE.ReplaceAllString(s, " ")))
}

func skipSpace(r []rune, i int) int {
	for i < len(r) && isSpace(r[i]) {
		i++
	}
	return i
}
