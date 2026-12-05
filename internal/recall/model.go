// Package recall compares donated food with saved public recall data.
package recall

import "strings"

// Result levels, highest first.
const (
	Hold   = "HOLD"
	Check  = "CHECK"
	Review = "REVIEW"
)

var rank = map[string]int{Hold: 0, Check: 1, Review: 2}

// Donation is one row of the donation CSV.
type Donation struct {
	ItemID, Brand, Description, UPC, Lot, BestBy string
}

// Label is the item ID, brand, and description with single spaces.
func (d Donation) Label() string {
	return collapse(d.ItemID + " " + d.Brand + " " + d.Description)
}

// Recall is one recall record with its keys worked out once.
type Recall struct {
	Source, ID, Classification, Firm string
	Date                             Date
	Closed                           bool
	Text                             string // upper case
	Codes                            map[string]bool
	Lots                             LotInfo
	Dates                            map[Date]bool
	Months                           map[MonthKey]bool
	NameWords                        map[string]bool
	BrandText                        string // lower case, single spaces
}

// NewRecall reads the keys of one recall. text is searched for codes, lots,
// and dates; nameText gives the name words.
func NewRecall(source, id, text, nameText, classification, firm string, date Date, closed bool) *Recall {
	r := &Recall{Source: source, ID: id, Classification: classification, Firm: firm,
		Date: date, Closed: closed, Text: strings.ToUpper(text)}
	r.Codes = FindCodes(r.Text)
	r.Lots = FindLots(r.Text)
	r.Dates, r.Months = FindDates(r.Text)
	r.NameWords = Words(nameText)
	r.BrandText = collapse(strings.ToLower(firm + " " + nameText + " " + text))
	return r
}

// NamesLotsOrDates is true when the recall text names lots or dates.
func (r *Recall) NamesLotsOrDates() bool {
	return len(r.Lots.Display) > 0 || len(r.Dates) > 0 || len(r.Months) > 0
}

// Snapshot is one saved recall file.
type Snapshot struct {
	Name    string // "FDA" or "FSIS"
	Path    string
	Recalls []*Recall
	Fetched Date // zero when unknown
}

// Result is one donation-recall match.
type Result struct {
	Row        int
	ItemID     string
	Level      string
	RecallID   string
	Source     string
	Keys       []string
	Message    string
	RecallDate Date
	Closed     bool
}

// Warning is one note about a donation (KEY001, KEY002, KEY003).
type Warning struct {
	ItemID  string `json:"item_id"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Counts gives the number of items per highest level.
type Counts struct {
	Hold   int `json:"HOLD"`
	Check  int `json:"CHECK"`
	Review int `json:"REVIEW"`
	Clear  int `json:"clear"`
}

// SnapshotInfo describes a snapshot in the JSON report.
type SnapshotInfo struct {
	File    string  `json:"file"`
	Fetched *string `json:"fetched"`
	Records int     `json:"records"`
	AgeDays *int    `json:"age_days"`
}

// Report is the result of one check.
type Report struct {
	Checked   int
	FDACount  int
	FSISCount int
	Results   []Result
	Warnings  []Warning
	Counts    Counts
	FDAInfo   SnapshotInfo
	FSISInfo  SnapshotInfo
	AgeLines  []string
	Donations []Donation
}
