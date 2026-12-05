package recall

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// ---- product code (key U) ----------------------------------------------

// NormalizeUPC gives the 14-digit form of a product code.
// It is false when the code is not 8, 12, 13, or 14 digits.
func NormalizeUPC(text string) (string, bool) {
	s := strings.NewReplacer(" ", "", "-", "").Replace(strip(text))
	switch len(s) {
	case 8, 12, 13, 14:
	default:
		return "", false
	}
	for _, c := range s {
		if !isDigit(c) {
			return "", false
		}
	}
	return strings.Repeat("0", 14-len(s)) + s, true
}

// CheckDigitOK tests the GS1 mod-10 check digit of a 14-digit code.
func CheckDigitOK(code14 string) bool {
	total := 0
	for i := 0; i < len(code14)-1; i++ {
		w := 1
		if i%2 == 0 {
			w = 3
		}
		total += int(code14[len(code14)-2-i]-'0') * w
	}
	return (10-total%10)%10 == int(code14[len(code14)-1]-'0')
}

// FindCodes gives every product code (14-digit form) in a recall text.
// A code is a run of 8 to 14 digits; one space or hyphen may sit between
// two digits. Only whole runs count: a run never starts or ends next to a digit.
func FindCodes(text string) map[string]bool {
	r := []rune(text)
	found := map[string]bool{}
	for i := 0; i < len(r); {
		if !isDigit(r[i]) || (i > 0 && isDigit(r[i-1])) {
			i++
			continue
		}
		// positions of up to 14 digits that belong to this run
		pos := []int{i}
		for p := i; len(pos) < 14; pos = append(pos, p) {
			if p+1 < len(r) && isDigit(r[p+1]) {
				p++
			} else if p+2 < len(r) && (r[p+1] == ' ' || r[p+1] == '-') && isDigit(r[p+2]) {
				p += 2
			} else {
				break
			}
		}
		// the longest run (8 digits or more) that a digit does not follow
		end := -1
		for k := len(pos); k >= 8; k-- {
			if e := pos[k-1]; e+1 >= len(r) || !isDigit(r[e+1]) {
				end = e
				break
			}
		}
		if end < 0 {
			i++
			continue
		}
		if code, ok := NormalizeUPC(string(r[i : end+1])); ok {
			found[code] = true
		}
		i = end + 1
	}
	return found
}

// ---- lot (key L) ----------------------------------------------------------

// NormalizeLot keeps upper-case letters and digits. It is false below 3 characters.
func NormalizeLot(text string) (string, bool) {
	s := alnumOnly(strings.ToUpper(text))
	return s, len(s) >= 3
}

func alnumOnly(s string) string {
	return strings.Map(func(c rune) rune {
		if isAlnum(c) {
			return c
		}
		return -1
	}, s)
}

// LotInfo holds the lots that a recall text names.
type LotInfo struct {
	Tokens   map[string]bool // normalized lots, range ends included
	Display  []string        // lots as the recall writes them, first seen first
	HasRange bool
}

var lotKeywords = map[string]bool{"LOT": true, "LOTS": true, "BATCH": true, "CODE": true, "CODES": true}

// Words that end a lot list. They are not lot codes.
var lotStop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("UPC BEST BY EXP EXPIRES USE SELL DATE DATES NUMBER NUMBERS NO " +
		"SIZE PACKAGE PACKAGES CODE CODES LOT LOTS BATCH ALL SEE AS FOR ON WITH THE OF A IS ARE AND " +
		"PRODUCT PRODUCTS") {
		lotStop[w] = true
	}
}

// keywordEnd gives the end of a lot keyword (LOT, LOTS, BATCH, CODE, CODES, L#)
// that starts at i, with its optional "NO." or "NUMBER" and ":" or "#".
func keywordEnd(r []rune, i int) (int, bool) {
	if i > 0 && isAlnum(r[i-1]) {
		return 0, false
	}
	j := i
	for j < len(r) && isAlnum(r[j]) {
		j++
	}
	if lotKeywords[string(r[i:j])] {
		k := skipSpace(r, j)
		w := k
		for w < len(r) && isWord(r[w]) {
			w++
		}
		switch string(r[k:w]) {
		case "NO":
			j = w
			if j < len(r) && r[j] == '.' {
				j++
			}
		case "NUMBER", "NUMBERS":
			j = w
		}
		j = skipSpace(r, j)
		if j < len(r) && (r[j] == ':' || r[j] == '#') {
			j++
		}
		return skipSpace(r, j), true
	}
	if r[i] == 'L' && i+1 < len(r) && r[i+1] == '#' {
		return skipSpace(r, i+2), true
	}
	return 0, false
}

// itemEnd gives the end of one lot item (letters and digits, inner hyphens), or -1.
func itemEnd(r []rune, i int) int {
	if i >= len(r) || !isAlnum(r[i]) {
		return -1
	}
	j := i
	for j < len(r) && isAlnum(r[j]) {
		j++
	}
	for j+1 < len(r) && r[j] == '-' && isAlnum(r[j+1]) {
		for j++; j < len(r) && isAlnum(r[j]); j++ {
		}
	}
	return j
}

// sepEnd gives the end of a list separator (",", ";", "/", or the word AND)
// at i, spaces around it included, or -1.
func sepEnd(r []rune, i int) int {
	k := skipSpace(r, i)
	switch {
	case k < len(r) && strings.ContainsRune(",;/", r[k]):
		k++
	case k+3 <= len(r) && string(r[k:k+3]) == "AND" &&
		(k == 0 || !isWord(r[k-1])) && (k+3 == len(r) || !isWord(r[k+3])):
		k += 3
	default:
		return -1
	}
	return skipSpace(r, k)
}

// listAt gives the lot list that starts at i: items joined by separators.
func listAt(r []rune, i int) []rune {
	end := itemEnd(r, i)
	if end < 0 {
		return nil
	}
	for {
		s := sepEnd(r, end)
		if s < 0 {
			break
		}
		next := itemEnd(r, s)
		if next < 0 {
			break
		}
		end = next
	}
	return r[i:end]
}

// splitList cuts a list at each separator.
func splitList(r []rune) []string {
	var parts []string
	start := 0
	for i := 0; i < len(r); {
		if e := sepEnd(r, i); e >= 0 {
			parts = append(parts, string(r[start:i]))
			start, i = e, e
			continue
		}
		i++
	}
	return append(parts, string(r[start:]))
}

func hasDigit(s string) bool { return strings.ContainsAny(s, "0123456789") }

// FindLots reads the lot lists that follow a lot keyword in an upper-case text.
// A range such as L100-L120 is not expanded: only its two ends are kept.
func FindLots(text string) LotInfo {
	info := LotInfo{Tokens: map[string]bool{}}
	r := []rune(text)
	for i := 0; i < len(r); {
		end, ok := keywordEnd(r, i)
		if !ok {
			i++
			continue
		}
		for _, raw := range splitList(listAt(r, end)) {
			raw = strip(raw)
			if raw == "" {
				continue
			}
			if lotStop[raw] {
				break
			}
			ends := []string{raw}
			if parts := strings.Split(raw, "-"); len(parts) == 2 && hasDigit(parts[0]) && hasDigit(parts[1]) {
				info.HasRange = true
				ends = parts
			}
			for _, e := range ends {
				if norm := alnumOnly(e); norm != "" {
					info.Tokens[norm] = true
				}
			}
			if !contains(info.Display, raw) {
				info.Display = append(info.Display, raw)
			}
		}
		i = end
	}
	return info
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ---- date (key D) ---------------------------------------------------------

var monthNum = map[string]int{"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
	"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12}

const monthRE = `(JANUARY|JAN|FEBRUARY|FEB|MARCH|MAR|APRIL|APR|MAY|JUNE|JUN|JULY|JUL|` +
	`AUGUST|AUG|SEPTEMBER|SEPT|SEP|OCTOBER|OCT|NOVEMBER|NOV|DECEMBER|DEC)\.?`

// datePattern is a regular expression plus the rules for the character
// before and after a match (Go regular expressions have no look-around).
type datePattern struct {
	re            *regexp.Regexp
	before, after func(rune) bool // true when the neighbor is allowed
}

func notDigit(r rune) bool        { return !isDigit(r) }
func notUpper(r rune) bool        { return r < 'A' || r > 'Z' }
func notDigitOrSlash(r rune) bool { return !isDigit(r) && r != '/' }

var (
	dMDY4  = datePattern{regexp.MustCompile(`(\d{1,2})/(\d{1,2})/(\d{4})`), notDigit, notDigit}
	dISO   = datePattern{regexp.MustCompile(`(\d{4})-(\d{2})-(\d{2})`), notDigit, notDigit}
	dMonDY = datePattern{regexp.MustCompile(monthRE + `\s+(\d{1,2})(?:ST|ND|RD|TH)?,?\s+(\d{4})`), notUpper, notDigit}
	dMDY2  = datePattern{regexp.MustCompile(`(\d{1,2})/(\d{1,2})/(\d{2})`), notDigit, notDigitOrSlash}
	dMonY  = datePattern{regexp.MustCompile(monthRE + `\s+(\d{4})`), notUpper, notDigit}
)

// findAll gives the groups of each match whose neighbors pass the rules.
// When a match fails the rules, the search starts again one character later.
func (p datePattern) findAll(text string) [][]string {
	var out [][]string
	for pos := 0; pos < len(text); {
		loc := p.re.FindStringSubmatchIndex(text[pos:])
		if loc == nil {
			break
		}
		s, e := pos+loc[0], pos+loc[1]
		prev, _ := utf8.DecodeLastRuneInString(text[:s])
		next, _ := utf8.DecodeRuneInString(text[e:])
		if (s == 0 || p.before(prev)) && (e == len(text) || p.after(next)) {
			groups := make([]string, 0, len(loc)/2-1)
			for g := 2; g < len(loc); g += 2 {
				groups = append(groups, text[pos+loc[g]:pos+loc[g+1]])
			}
			out = append(out, groups)
			pos = e
		} else {
			_, size := utf8.DecodeRuneInString(text[s:])
			pos = s + size
		}
	}
	return out
}

// FindDates gives the full dates and the month-only values in an upper-case text.
// Forms: 03/01/2027, 2027-03-01, MAR 1 2027, 03/01/27, and MARCH 2027 (month only).
func FindDates(text string) (map[Date]bool, map[MonthKey]bool) {
	dates, months := map[Date]bool{}, map[MonthKey]bool{}
	add := func(y, m, d int) {
		if dt, ok := NewDate(y, m, d); ok {
			dates[dt] = true
		}
	}
	for _, g := range dMDY4.findAll(text) {
		add(atoi(g[2]), atoi(g[0]), atoi(g[1]))
	}
	for _, g := range dISO.findAll(text) {
		add(atoi(g[0]), atoi(g[1]), atoi(g[2]))
	}
	for _, g := range dMonDY.findAll(text) {
		add(atoi(g[2]), monthNum[g[0][:3]], atoi(g[1]))
	}
	for _, g := range dMDY2.findAll(text) {
		add(2000+atoi(g[2]), atoi(g[0]), atoi(g[1]))
	}
	for _, g := range dMonY.findAll(text) {
		months[MonthKey{atoi(g[1]), monthNum[g[0][:3]]}] = true
	}
	return dates, months
}

// ParseBestBy reads a donation best-by date (YYYY-MM-DD). Other text gives the zero Date.
func ParseBestBy(text string) Date {
	d, _ := ParseISODate(strip(text))
	return d
}

// ---- name (key N) ---------------------------------------------------------

var nameStop = map[string]bool{"oz": true, "lb": true, "the": true, "and": true, "of": true,
	"with": true, "net": true, "wt": true, "pack": true, "can": true}

var wordRE = regexp.MustCompile(`[a-z0-9]+`)

// Words gives the lower-case words of a text without the stop words.
func Words(text string) map[string]bool {
	set := map[string]bool{}
	for _, w := range wordRE.FindAllString(strings.ToLower(text), -1) {
		if !nameStop[w] {
			set[w] = true
		}
	}
	return set
}

// NameScoreAtLeastHalf is true when the Jaccard score of a and b is 0.5 or more.
// The test uses whole numbers, so no float rounding can change the result.
func NameScoreAtLeastHalf(a, b map[string]bool) bool {
	inter := 0
	for w := range a {
		if b[w] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	return union > 0 && 2*inter >= union
}

// sortedDates gives the dates in ISO form, oldest first.
func sortedDates(set map[Date]bool) []string {
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d.String())
	}
	sort.Strings(out)
	return out
}
