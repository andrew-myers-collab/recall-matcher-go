package recall

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// Date is a calendar date. The zero value means "no date".
type Date struct{ Year, Month, Day int }

// MonthKey is a month-only value such as MARCH 2027.
type MonthKey struct{ Year, Month int }

// NewDate returns a valid date in the years 1 to 9999, or false.
func NewDate(y, m, d int) (Date, bool) {
	if y < 1 || y > 9999 || m < 1 || m > 12 || d < 1 {
		return Date{}, false
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Day() != d || int(t.Month()) != m {
		return Date{}, false
	}
	return Date{y, m, d}, true
}

// IsZero is true when no date is set.
func (d Date) IsZero() bool { return d.Year == 0 }

// String gives the ISO form YYYY-MM-DD.
func (d Date) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day) }

// Ordinal counts days from 0001-01-01 (day 1). The zero date gives 0.
func (d Date) Ordinal() int {
	if d.IsZero() {
		return 0
	}
	t := time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC)
	return int(t.Unix()/86400) + 719163
}

// DaysSince gives d minus earlier in whole days.
func (d Date) DaysSince(earlier Date) int { return d.Ordinal() - earlier.Ordinal() }

// FromTime takes the calendar date of t.
func FromTime(t time.Time) Date { return Date{t.Year(), int(t.Month()), t.Day()} }

var (
	isoFull  = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})`)
	isoBasic = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})`)
)

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// ParseDate reads YYYY-MM-DD or YYYYMMDD at the start of the text.
// Text after the date is ignored. A bad date gives the zero Date.
func ParseDate(text string) Date {
	t := strip(text)
	for _, re := range []*regexp.Regexp{isoFull, isoBasic} {
		if m := re.FindStringSubmatch(t); m != nil {
			d, _ := NewDate(atoi(m[1]), atoi(m[2]), atoi(m[3]))
			return d
		}
	}
	return Date{}
}

// ParseISODate reads the whole text as YYYY-MM-DD or YYYYMMDD.
func ParseISODate(text string) (Date, bool) {
	if (len(text) == 10 && isoFull.MatchString(text)) || (len(text) == 8 && isoBasic.MatchString(text)) {
		d := ParseDate(text)
		return d, !d.IsZero()
	}
	return Date{}, false
}
