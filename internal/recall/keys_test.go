package recall

import (
	"reflect"
	"sort"
	"testing"
)

func keysOf(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestNormalizeUPC(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"0 12345-67890 5", "00012345678905", true}, // spaces and hyphens removed
		{"12345670", "00000012345670", true},        // 8 digits padded
		{"0123456789012", "00123456789012", true},   // 13 digits
		{" 012345678905 ", "00012345678905", true},  // outer spaces
		{"", "", false},
		{"12345", "", false},
		{"1234567890123456", "", false},
		{"01234567890A", "", false},
	}
	for _, c := range cases {
		got, ok := NormalizeUPC(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("NormalizeUPC(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestCheckDigit(t *testing.T) {
	cases := []struct {
		upc  string
		want bool
	}{
		{"012345678905", true},
		{"012345678906", false},
		{"099900000029", true},
		{"099900000051", false},
	}
	for _, c := range cases {
		code, _ := NormalizeUPC(c.upc)
		if got := CheckDigitOK(code); got != c.want {
			t.Errorf("CheckDigitOK(%s) = %v", c.upc, got)
		}
	}
}

func TestFindCodes(t *testing.T) {
	cases := []struct {
		name, text string
		want       []string
	}{
		{"spaced digits", "UPC 0 12345 67890 5; LOT X", []string{"00012345678905"}},
		{"12-digit code inside a 13-digit run", "UPC 1012345678905", []string{"01012345678905"}},
		{"16 digits give nothing", "1234567890123456", []string{}},
		{"run cut back to a separator", "UPC 09990000 0140567", []string{"00000009990000"}},
		{"two codes", "UPC 099900000029, 099900000036", []string{"00099900000029", "00099900000036"}},
		{"short number ignored", "LOT 1234567", []string{}},
	}
	for _, c := range cases {
		if got := keysOf(FindCodes(c.text)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestFindLotsSeparators(t *testing.T) {
	for _, sep := range []string{", ", "; ", "/", " AND "} {
		info := FindLots("LOT AB123" + sep + "CD456")
		if got := keysOf(info.Tokens); !reflect.DeepEqual(got, []string{"AB123", "CD456"}) {
			t.Errorf("separator %q: got %v", sep, got)
		}
	}
}

func TestFindLotsKeywords(t *testing.T) {
	cases := []struct {
		text    string
		tokens  []string
		display []string
		hasRng  bool
	}{
		{"BATCH B77. CODES: C88, C99. L#D55. LOT K11; UPC 012345678905",
			[]string{"B77", "C88", "C99", "D55", "K11"}, []string{"B77", "C88", "C99", "D55", "K11"}, false},
		{"LOT L100-L120", []string{"L100", "L120"}, []string{"L100-L120"}, true},
		{"LOT NO. R44; BATCH#77Z", []string{"77Z", "R44"}, []string{"R44", "77Z"}, false},
		{"LOT NUMBERS: AB123 AND BEST BY 2027", []string{"AB123"}, []string{"AB123"}, false},
		{"PILOT 999", []string{}, nil, false},
		{"CODES AB1-AND-CD2", []string{"AB1", "CD2"}, []string{"AB1-", "-CD2"}, false},
		{"LOT Q-77", []string{"Q77"}, []string{"Q-77"}, false},
	}
	for _, c := range cases {
		info := FindLots(c.text)
		if got := keysOf(info.Tokens); !reflect.DeepEqual(got, c.tokens) {
			t.Errorf("%q tokens: got %v, want %v", c.text, got, c.tokens)
		}
		if !reflect.DeepEqual(info.Display, c.display) {
			t.Errorf("%q display: got %v, want %v", c.text, info.Display, c.display)
		}
		if info.HasRange != c.hasRng {
			t.Errorf("%q range: got %v", c.text, info.HasRange)
		}
	}
}

func TestNormalizeLot(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"A1", "A1", false},
		{"a-1 b", "A1B", true},
		{"ef-789", "EF789", true},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := NormalizeLot(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("NormalizeLot(%q) = %q, %v", c.in, got, ok)
		}
	}
}

func TestFindDates(t *testing.T) {
	cases := []struct {
		text   string
		dates  []string
		months []MonthKey
	}{
		{"03/01/2027 AND 2027-04-02 AND MAR 15 2027 AND 11/30/27 AND SEPTEMBER 9, 2027",
			[]string{"2027-03-01", "2027-03-15", "2027-04-02", "2027-09-09", "2027-11-30"}, nil},
		{"BEST BY AUG 2027", []string{}, []MonthKey{{2027, 8}}},
		{"02/30/2027", []string{}, nil},
		{"SEPT. 9, 2027 OR 12/31/27 OR MAY 2028", []string{"2027-09-09", "2027-12-31"}, []MonthKey{{2028, 5}}},
		{"EXP MAR. 15TH, 2027", []string{"2027-03-15"}, nil},
		{"12/31/27/99 AND 1/2/20271", []string{}, nil},
		{"XMAR 2027", []string{}, nil},
	}
	for _, c := range cases {
		dates, months := FindDates(c.text)
		if got := sortedDates(dates); !reflect.DeepEqual(got, c.dates) {
			t.Errorf("%q dates: got %v, want %v", c.text, got, c.dates)
		}
		if len(months) != len(c.months) {
			t.Errorf("%q months: got %v, want %v", c.text, months, c.months)
		}
		for _, m := range c.months {
			if !months[m] {
				t.Errorf("%q: month %v missing", c.text, m)
			}
		}
	}
}

func TestParseBestBy(t *testing.T) {
	cases := []struct {
		in   string
		want Date
	}{
		{"2027-03-01", Date{2027, 3, 1}},
		{" 2027-03-01 ", Date{2027, 3, 1}},
		{"20270301", Date{2027, 3, 1}},
		{"03/01/2027", Date{}},
		{"2027-02-30", Date{}},
		{"", Date{}},
	}
	for _, c := range cases {
		if got := ParseBestBy(c.in); got != c.want {
			t.Errorf("ParseBestBy(%q) = %v", c.in, got)
		}
	}
}

func TestNameScore(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"Demo Alpha Beta", "Demo Alpha Gamma", true},            // 2 of 4 words = 0.5
		{"Demo Alpha Beta", "Demo Gamma Delta", false},           // 1 of 5 words
		{"Peanut Butter 16 oz", "peanut butter 16 OZ jar", true}, // 3 of 4 words
		{"", "", false},
	}
	for _, c := range cases {
		if got := NameScoreAtLeastHalf(Words(c.a), Words(c.b)); got != c.want {
			t.Errorf("%q vs %q = %v", c.a, c.b, got)
		}
	}
	if w := keysOf(Words("The Net Wt of 16 oz Can")); !reflect.DeepEqual(w, []string{"16"}) {
		t.Errorf("stop words kept: %v", w)
	}
}
