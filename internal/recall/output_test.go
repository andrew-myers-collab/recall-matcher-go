package recall

import (
	"encoding/csv"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func sampleReport() Report {
	donations := []Donation{donation(func(d *Donation) { d.ItemID, d.Lot = "D-1", "L2207" }),
		{ItemID: "D-2", Brand: "Other", Description: "Soup"}}
	fdaSnap := Snapshot{Name: "FDA", Recalls: []*Recall{fda(fdaRec{codeInfo: "Lot L2207; UPC " + upcA})}}
	return CheckAll(donations, fdaSnap, Snapshot{Name: "FSIS"}, false)
}

func TestTextReport(t *testing.T) {
	text := TextReport(sampleReport())
	for _, want := range []string{
		"HOLD  D-1 Demo Farms Peanut Butter Creamy 16 oz: matches recall F-1 (Class II). Do not put it on the shelf. Ask the coordinator.",
		"Checked 2 items against 1 FDA and 0 USDA recalls. HOLD 1, CHECK 0, REVIEW 0, clear 1.",
		"NOTE D-2 KEY001: ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if !strings.HasSuffix(text, Closing+"\n") {
		t.Error("closing line missing")
	}
}

func TestCSVReport(t *testing.T) {
	rows, err := csv.NewReader(strings.NewReader(CSVReport(sampleReport()))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rows[0], []string{"item_id", "level", "recall_id", "source", "keys", "message"}) ||
		!reflect.DeepEqual(rows[1][:5], []string{"D-1", "HOLD", "F-1", "FDA", "ULN"}) {
		t.Errorf("rows: %v", rows)
	}
}

func TestJSONReport(t *testing.T) {
	rep := sampleReport()
	rep.Results[0].Message = "caf\u00e9 <&> \U0001F600"
	out := JSONReport(rep)
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["checked"].(float64) != 2 || doc["note"] != Closing {
		t.Errorf("doc: %v", doc)
	}
	if !strings.Contains(out, `"caf\u00e9 <&> \ud83d\ude00"`) {
		t.Errorf("text must be ASCII with Python-style escapes:\n%s", out)
	}
	order := []string{`"checked"`, `"snapshots"`, `"results"`, `"warnings"`, `"summary"`, `"note"`}
	last := -1
	for _, k := range order {
		i := strings.Index(out, k)
		if i < last {
			t.Errorf("key %s out of order", k)
		}
		last = i
	}
}

func TestHoldList(t *testing.T) {
	text := HoldList(sampleReport())
	if !strings.Contains(text, "[ ] D-1  Demo Farms Peanut Butter Creamy 16 oz\n    lot L2207  best by -  recall F-1 (FDA)") ||
		strings.Contains(text, "D-2") {
		t.Errorf("hold list:\n%s", text)
	}
	empty := HoldList(Report{})
	if !strings.Contains(empty, "No items to hold.") {
		t.Errorf("empty hold list:\n%s", empty)
	}
}

func TestStaleLines(t *testing.T) {
	fetched := Snapshot{Fetched: Date{2026, 5, 30}}
	unknown := Snapshot{}
	cases := []struct {
		name  string
		snaps []Snapshot
		now   Date
		want  string
	}{
		{"7 days: no line", []Snapshot{fetched, fetched}, Date{2026, 6, 6}, ""},
		{"8 days", []Snapshot{fetched, fetched}, Date{2026, 6, 7}, "The recall data is 8 days old. Refresh it before you rely on this check."},
		{"unknown", []Snapshot{fetched, unknown}, Date{2026, 6, 1}, "The age of the recall data is unknown. Refresh it before you rely on this check."},
		{"old wins over unknown", []Snapshot{unknown, fetched}, Date{2026, 7, 1}, "The recall data is 32 days old. Refresh it before you rely on this check."},
	}
	for _, c := range cases {
		if got := strings.Join(StaleLines(c.snaps, c.now), ""); got != c.want {
			t.Errorf("%s: got %q", c.name, got)
		}
	}
}
