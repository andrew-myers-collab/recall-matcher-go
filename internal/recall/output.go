package recall

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Closing is the last line of the text report and the JSON note.
const Closing = "A clear result only means no match in the saved data."

// SummaryLine gives the one-line count of the report.
func SummaryLine(rep Report) string {
	c := rep.Counts
	return fmt.Sprintf("Checked %d items against %d FDA and %d USDA recalls. HOLD %d, CHECK %d, REVIEW %d, clear %d.",
		rep.Checked, rep.FDACount, rep.FSISCount, c.Hold, c.Check, c.Review, c.Clear)
}

func joinLines(lines []string) string { return strings.Join(lines, "\n") + "\n" }

// TextReport gives the plain-language report.
func TextReport(rep Report) string {
	lines := append([]string{}, rep.AgeLines...)
	lines = append(lines, SummaryLine(rep), "")
	for _, r := range rep.Results {
		lines = append(lines, r.Message)
	}
	if len(rep.Warnings) > 0 {
		lines = append(lines, "", "Notes:")
		for _, w := range rep.Warnings {
			lines = append(lines, fmt.Sprintf("NOTE %s %s: %s", w.ItemID, w.Code, w.Message))
		}
	}
	return joinLines(append(lines, "", Closing))
}

// CSVReport gives one row per result.
func CSVReport(rep Report) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"item_id", "level", "recall_id", "source", "keys", "message"})
	for _, r := range rep.Results {
		_ = w.Write([]string{r.ItemID, r.Level, r.RecallID, r.Source, strings.Join(r.Keys, ""), r.Message})
	}
	w.Flush()
	return buf.String()
}

type jsonResult struct {
	ItemID   string   `json:"item_id"`
	Level    string   `json:"level"`
	RecallID string   `json:"recall_id"`
	Source   string   `json:"source"`
	Keys     []string `json:"keys"`
	Message  string   `json:"message"`
}

type jsonReport struct {
	Checked   int `json:"checked"`
	Snapshots struct {
		FDA  SnapshotInfo `json:"fda"`
		FSIS SnapshotInfo `json:"fsis"`
	} `json:"snapshots"`
	Results  []jsonResult `json:"results"`
	Warnings []Warning    `json:"warnings"`
	Summary  Counts       `json:"summary"`
	Note     string       `json:"note"`
}

// JSONReport gives the report as JSON with two-space indent and ASCII-only text.
func JSONReport(rep Report) string {
	doc := jsonReport{Checked: rep.Checked, Results: []jsonResult{}, Warnings: rep.Warnings,
		Summary: rep.Counts, Note: Closing}
	if doc.Warnings == nil {
		doc.Warnings = []Warning{}
	}
	doc.Snapshots.FDA, doc.Snapshots.FSIS = rep.FDAInfo, rep.FSISInfo
	for _, r := range rep.Results {
		doc.Results = append(doc.Results, jsonResult{r.ItemID, r.Level, r.RecallID, r.Source, r.Keys, r.Message})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(doc) // plain structs: no error is possible
	return asciiOnly(buf.String())
}

// asciiOnly writes each non-ASCII character as a \u escape (UTF-16 pairs above U+FFFF).
func asciiOnly(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c < 0x80:
			b.WriteRune(c)
		case c > 0xFFFF:
			c -= 0x10000
			fmt.Fprintf(&b, `\u%04x\u%04x`, 0xD800+(c>>10), 0xDC00+(c&0x3FF))
		default:
			fmt.Fprintf(&b, `\u%04x`, c)
		}
	}
	return b.String()
}

// HoldList gives one page for the shelf team: HOLD items only, one entry per item.
func HoldList(rep Report) string {
	var rows []int
	byRow := map[int][]Result{}
	for _, r := range rep.Results {
		if r.Level != Hold {
			continue
		}
		if _, seen := byRow[r.Row]; !seen {
			rows = append(rows, r.Row)
		}
		byRow[r.Row] = append(byRow[r.Row], r)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rep.Donations[rows[i]].ItemID < rep.Donations[rows[j]].ItemID
	})
	lines := append([]string{}, rep.AgeLines...)
	lines = append(lines, "HOLD LIST: do not put these items on the shelf", "")
	if len(rows) == 0 {
		lines = append(lines, "No items to hold.")
	}
	for _, row := range rows {
		d := rep.Donations[row]
		var recalls []string
		for _, r := range byRow[row] {
			recalls = append(recalls, fmt.Sprintf("%s (%s)", r.RecallID, r.Source))
		}
		lines = append(lines,
			strings.TrimRightFunc(fmt.Sprintf("[ ] %s  %s %s", d.ItemID, d.Brand, d.Description), isSpace),
			fmt.Sprintf("    lot %s  best by %s  recall %s", orDash(d.Lot), orDash(d.BestBy), strings.Join(recalls, ", ")))
	}
	return joinLines(append(lines, "", "Ask the coordinator about every item on this list.", Closing))
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
