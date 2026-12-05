package recall

import (
	"fmt"
	"sort"
	"strings"
)

// Note texts. The codes and words are the same as in the original.
const (
	msgKey001 = "the UPC is empty or is not 8, 12, 13, or 14 digits, so the tool cannot match it by product code. Compare the name by hand."
	msgKey002 = "the UPC check digit is wrong. Check that the UPC was typed correctly. The tool still used it."
	msgKey003 = "recall %s lists a lot range. The tool does not expand ranges. Check by hand."
)

func message(level string, item Donation, r *Recall) string {
	cls := ""
	if r.Classification != "" {
		cls = " (" + r.Classification + ")"
	}
	var text string
	switch level {
	case Hold:
		text = fmt.Sprintf("%s  %s: matches recall %s%s. Do not put it on the shelf. Ask the coordinator.",
			level, item.Label(), r.ID, cls)
	case Check:
		lots := r.Lots.Display
		dates := sortedDates(r.Dates)
		months := make([]MonthKey, 0, len(r.Months))
		for m := range r.Months {
			months = append(months, m)
		}
		sort.Slice(months, func(i, j int) bool {
			if months[i].Year != months[j].Year {
				return months[i].Year < months[j].Year
			}
			return months[i].Month < months[j].Month
		})
		for _, m := range months {
			dates = append(dates, fmt.Sprintf("%d-%02d", m.Year, m.Month))
		}
		var scope, tail string
		if len(lots) > 0 && len(dates) == 0 {
			scope = "lots"
			tail = "Read the lot on the package: the recall lists " + strings.Join(lots, ", ") + "."
		} else {
			var parts []string
			scope = "dates"
			if len(lots) > 0 {
				parts = append(parts, "lots "+strings.Join(lots, ", "))
				scope = "lots and dates"
			}
			if len(dates) > 0 {
				parts = append(parts, "dates "+strings.Join(dates, ", "))
			}
			tail = "Read the lot and date on the package and compare: the recall lists " +
				strings.Join(parts, "; ") + "."
		}
		text = fmt.Sprintf("%s %s: the product is on recall %s%s for some %s. %s",
			level, item.Label(), r.ID, cls, scope, tail)
	default:
		text = fmt.Sprintf("%s %s: the name looks like recall %s%s but no product code matches.",
			level, item.Label(), r.ID, cls)
	}
	if r.Closed {
		text += " This recall is closed."
	}
	return text
}

// MatchItem compares one donation with every recall.
// It gives the results (highest level first) and the notes for the item.
func MatchItem(row int, item Donation, recalls []*Recall, includeClosed bool) ([]Result, []Warning) {
	var warns []Warning
	note := func(code, msg string) { warns = append(warns, Warning{item.ItemID, code, msg}) }

	code, codeOK := NormalizeUPC(item.UPC)
	if !codeOK {
		note("KEY001", msgKey001)
	} else if !CheckDigitOK(code) {
		note("KEY002", msgKey002)
	}
	lot, lotOK := NormalizeLot(item.Lot)
	bestBy := ParseBestBy(item.BestBy)
	brand := collapse(strings.ToLower(item.Brand))
	itemWords := Words(item.Brand + " " + item.Description)

	var results []Result
	for _, r := range recalls {
		if r.Closed && !includeClosed {
			continue
		}
		u := codeOK && r.Codes[code]
		l := lotOK && r.Lots.Tokens[lot]
		d := !bestBy.IsZero() && (r.Dates[bestBy] || r.Months[MonthKey{bestBy.Year, bestBy.Month}])
		n := brand != "" && strings.Contains(r.BrandText, brand) && NameScoreAtLeastHalf(itemWords, r.NameWords)
		var level string
		switch {
		case u && (l || d || !r.NamesLotsOrDates()):
			level = Hold
		case u:
			level = Check
		case n:
			level = Review
		default:
			continue // a lot alone or a date alone never makes a result
		}
		var keys []string
		for _, k := range []struct {
			name string
			on   bool
		}{{"U", u}, {"L", l}, {"D", d}, {"N", n}} {
			if k.on {
				keys = append(keys, k.name)
			}
		}
		results = append(results, Result{row, item.ItemID, level, r.ID, r.Source, keys,
			message(level, item, r), r.Date, r.Closed})
		if r.Lots.HasRange {
			note("KEY003", fmt.Sprintf(msgKey003, r.ID))
		}
	}
	// highest level first, then newest recall, then recall number
	sort.SliceStable(results, func(i, j int) bool {
		a, b := results[i], results[j]
		if rank[a.Level] != rank[b.Level] {
			return rank[a.Level] < rank[b.Level]
		}
		if a.RecallDate.Ordinal() != b.RecallDate.Ordinal() {
			return a.RecallDate.Ordinal() > b.RecallDate.Ordinal()
		}
		return a.RecallID < b.RecallID
	})
	return results, warns
}

// CheckAll checks every donation against both snapshots.
// The snapshot details and age lines of the report stay empty.
func CheckAll(donations []Donation, fda, fsis Snapshot, includeClosed bool) Report {
	recalls := append(append([]*Recall{}, fda.Recalls...), fsis.Recalls...)
	rep := Report{Checked: len(donations), FDACount: len(fda.Recalls), FSISCount: len(fsis.Recalls),
		Results: []Result{}, Warnings: []Warning{}, Donations: donations}
	for row, item := range donations {
		results, warns := MatchItem(row, item, recalls, includeClosed)
		rep.Results = append(rep.Results, results...)
		rep.Warnings = append(rep.Warnings, warns...)
		if len(results) > 0 {
			switch results[0].Level {
			case Hold:
				rep.Counts.Hold++
			case Check:
				rep.Counts.Check++
			case Review:
				rep.Counts.Review++
			}
		}
	}
	sort.SliceStable(rep.Results, func(i, j int) bool {
		a, b := rep.Results[i], rep.Results[j]
		if rank[a.Level] != rank[b.Level] {
			return rank[a.Level] < rank[b.Level]
		}
		return a.ItemID < b.ItemID
	})
	rep.Counts.Clear = len(donations) - rep.Counts.Hold - rep.Counts.Check - rep.Counts.Review
	return rep
}
