package recall

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFDAShape(t *testing.T) {
	path := writeFile(t, "f.json", `{"meta": {"last_updated": "2026-05-28"}, "results": [
		{"recall_number": "F-0001-2026", "status": "Ongoing", "classification": "Class II",
		 "recalling_firm": "Demo Farms", "product_description": "Peanut Butter",
		 "code_info": "Lot L2207", "report_date": "20260515"}, 7]}`)
	snap, err := LoadFDA(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	r := snap.Recalls[0]
	if len(snap.Recalls) != 1 || r.ID != "F-0001-2026" || r.Classification != "Class II" ||
		r.Date != (Date{2026, 5, 15}) || r.Closed {
		t.Errorf("record: %+v", r)
	}
	if snap.Fetched != (Date{2026, 5, 28}) { // falls back to meta.last_updated
		t.Errorf("fetched: %v", snap.Fetched)
	}
}

func TestLoadFSISShapes(t *testing.T) {
	rec := `{"field_recall_number": "001-2026", "field_title": "Demo", "field_active_notice": "False"}`
	cases := []struct {
		name, body string
		fetched    Date
	}{
		{"bare list", "[" + rec + "]", Date{}},
		{"wrapped", `{"fetched": "2026-05-30", "results": [` + rec + `]}`, Date{2026, 5, 30}},
	}
	for _, c := range cases {
		snap, err := LoadFSIS(nil, writeFile(t, "s.json", c.body))
		if err != nil || len(snap.Recalls) != 1 || snap.Fetched != c.fetched || !snap.Recalls[0].Closed {
			t.Errorf("%s: %+v %v", c.name, snap, err)
		}
	}
}

func TestMissingKeysReadAsEmpty(t *testing.T) {
	snap, err := LoadFSIS(nil, writeFile(t, "m.json", `[{}]`))
	if err != nil || snap.Recalls[0].ID != "" || strings.TrimSpace(snap.Recalls[0].Text) != "" || snap.Recalls[0].Closed {
		t.Errorf("FSIS: %+v %v", snap, err)
	}
	fdaSnap, err := LoadFDA(nil, writeFile(t, "n.json", `{"results": [{}]}`))
	if err != nil || fdaSnap.Recalls[0].ID != "" {
		t.Errorf("FDA: %+v %v", fdaSnap, err)
	}
}

func TestHTMLAndValueTypes(t *testing.T) {
	r := FSISRecall(map[string]any{"field_recall_number": json.Number("9"), "field_title": "T &amp; U",
		"field_product_items": "<p>UPC 012345678905</p>", "field_active_notice": nil, "surprise": []any{1.0}})
	if r.ID != "9" || strings.Contains(r.Text, "<") || !r.Codes["00012345678905"] || !strings.HasPrefix(r.Text, "T & U") {
		t.Errorf("record: %+v", r)
	}
	if r := FSISRecall(map[string]any{"field_active_notice": false}); !r.Closed {
		t.Error("boolean false must close the recall")
	}
	cases := map[any]string{nil: "", true: "True", json.Number("20260515"): "20260515",
		json.Number("1.5"): "1.5", json.Number("2e3"): "2000.0", json.Number("-0"): "0"}
	for in, want := range cases {
		if got := pyStr(in); got != want {
			t.Errorf("pyStr(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestBadFiles(t *testing.T) {
	var de *DataError
	cases := []struct {
		name string
		load func() error
		msg  string
	}{
		{"bad JSON", func() error { _, err := LoadFDA(nil, writeFile(t, "b.json", "{not json")); return err }, "is not valid JSON."},
		{"not a list", func() error { _, err := LoadFSIS(nil, writeFile(t, "c.json", `{"results": 5}`)); return err }, "does not hold a list"},
		{"missing file", func() error { _, err := LoadFDA(nil, filepath.Join(t.TempDir(), "none.json")); return err }, "Cannot read"},
		{"missing columns", func() error {
			_, err := LoadDonations(nil, writeFile(t, "d.csv", "item_id,brand\nD-1,x\n"))
			return err
		},
			"lacks the column(s): description, upc, lot, best_by."},
		{"empty CSV", func() error { _, err := LoadDonations(nil, writeFile(t, "e.csv", "")); return err }, "lacks the column(s): item_id"},
		{"not text", func() error { _, err := LoadDonations(nil, writeFile(t, "f.csv", "item_id\xff\n")); return err }, "is not a text file."},
	}
	for _, c := range cases {
		err := c.load()
		if !errors.As(err, &de) || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestLoadDonations(t *testing.T) {
	body := "\xef\xbb\xbfitem_id,brand,description,upc,lot,best_by\n" +
		"D-1, Demo Farms ,\"Jam, Strawberry\",0 12345 67890 5,L1,2027-03-01\n" +
		",,,,,\n\n" +
		"D-2,Short\n"
	got, err := LoadDonations(nil, writeFile(t, "d.csv", body))
	if err != nil {
		t.Fatal(err)
	}
	want := []Donation{{"D-1", "Demo Farms", "Jam, Strawberry", "0 12345 67890 5", "L1", "2027-03-01"},
		{ItemID: "D-2", Brand: "Short"}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v", got)
	}
}
