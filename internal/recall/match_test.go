package recall

import (
	"reflect"
	"strings"
	"testing"
)

const upcA = "012345678905" // valid UPC-A (check digit 5)

func donation(mod func(*Donation)) Donation {
	d := Donation{ItemID: "D-1", Brand: "Demo Farms", Description: "Peanut Butter Creamy 16 oz", UPC: upcA}
	if mod != nil {
		mod(&d)
	}
	return d
}

type fdaRec struct{ num, codeInfo, desc, status, firm, date string }

func fda(f fdaRec) *Recall {
	def := func(v, d string) string {
		if v == "" {
			return d
		}
		return v
	}
	return FDARecall(map[string]any{
		"recall_number": def(f.num, "F-1"), "status": def(f.status, "Ongoing"),
		"classification": "Class II", "recalling_firm": def(f.firm, "Demo Farms"),
		"product_description": def(f.desc, "Demo Farms Peanut Butter Creamy 16 oz"),
		"code_info":           f.codeInfo, "report_date": def(f.date, "20260515")})
}

func fsis(num, title, items, active string) *Recall {
	return FSISRecall(map[string]any{"field_recall_number": num, "field_title": title,
		"field_product_items": items, "field_active_notice": active,
		"field_recall_classification": "Class I", "field_recall_date": "2026-05-10"})
}

func levels(rs []Result) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Level)
	}
	return out
}

func TestHoldRule(t *testing.T) {
	cases := []struct {
		name     string
		item     Donation
		recall   *Recall
		wantKeys []string
	}{
		{"code and lot", donation(func(d *Donation) { d.Lot = "L2207" }),
			fda(fdaRec{codeInfo: "Lot L2207; UPC " + upcA}), []string{"U", "L", "N"}},
		{"code and date", donation(func(d *Donation) { d.Lot, d.BestBy = "Q555", "2027-03-01" }),
			fda(fdaRec{codeInfo: "Lot M1; UPC " + upcA + "; Best By 03/01/2027"}), []string{"U", "D", "N"}},
		{"code, recall names no lots or dates", donation(nil),
			fda(fdaRec{codeInfo: "UPC " + upcA}), []string{"U", "N"}},
		{"12-digit UPC equals 14-digit run", donation(nil),
			fda(fdaRec{codeInfo: "UPC 00" + upcA}), []string{"U", "N"}},
		{"month-only date", donation(func(d *Donation) { d.BestBy = "2027-08-20" }),
			fda(fdaRec{codeInfo: "UPC " + upcA + "; Best By AUG 2027"}), []string{"U", "D", "N"}},
	}
	for _, c := range cases {
		rs, _ := MatchItem(0, c.item, []*Recall{c.recall}, false)
		if len(rs) != 1 || rs[0].Level != Hold || !reflect.DeepEqual(rs[0].Keys, c.wantKeys) {
			t.Errorf("%s: got %+v", c.name, rs)
		}
	}
}

func TestCheckRule(t *testing.T) {
	rec := fda(fdaRec{codeInfo: "Lots L2207, L2208; UPC " + upcA})
	for _, lot := range []string{"L9999", ""} {
		rs, _ := MatchItem(0, donation(func(d *Donation) { d.Lot = lot }), []*Recall{rec}, false)
		if len(rs) != 1 || rs[0].Level != Check || !strings.Contains(rs[0].Message, "L2207, L2208") {
			t.Errorf("lot %q: got %+v", lot, rs)
		}
	}
	rs, _ := MatchItem(0, donation(nil), []*Recall{fda(fdaRec{codeInfo: "UPC " + upcA + " Best By 1/2/2027 or JANUARY 2028"})}, false)
	want := "for some dates. Read the lot and date on the package and compare: the recall lists dates 2027-01-02, 2028-01."
	if len(rs) != 1 || !strings.HasSuffix(rs[0].Message, want) {
		t.Errorf("dates message: %+v", rs)
	}
}

func TestReviewRule(t *testing.T) {
	rs, _ := MatchItem(0, donation(func(d *Donation) { d.UPC = "" }), []*Recall{fda(fdaRec{codeInfo: "UPC " + upcA})}, false)
	if len(rs) != 1 || rs[0].Level != Review || !reflect.DeepEqual(rs[0].Keys, []string{"N"}) ||
		!strings.Contains(rs[0].Message, "no product code matches") {
		t.Errorf("got %+v", rs)
	}
}

func TestLotAloneOrDateAloneGivesNothing(t *testing.T) {
	cases := []struct {
		name string
		item Donation
		rec  *Recall
	}{
		{"lot", Donation{ItemID: "D-1", Brand: "Other", Description: "Soup", Lot: "L2207"},
			fda(fdaRec{desc: "Demo Farms Jam", codeInfo: "Lot L2207"})},
		{"date", Donation{ItemID: "D-1", Brand: "Other", Description: "Soup", BestBy: "2027-03-01"},
			fda(fdaRec{desc: "Demo Farms Jam", codeInfo: "Best By 03/01/2027"})},
	}
	for _, c := range cases {
		if rs, _ := MatchItem(0, c.item, []*Recall{c.rec}, false); len(rs) != 0 {
			t.Errorf("%s alone: got %+v", c.name, rs)
		}
	}
}

func TestClosedRecalls(t *testing.T) {
	rec := fda(fdaRec{codeInfo: "UPC " + upcA, status: "Terminated"})
	if rs, _ := MatchItem(0, donation(nil), []*Recall{rec}, false); len(rs) != 0 {
		t.Errorf("closed recall used: %+v", rs)
	}
	rs, _ := MatchItem(0, donation(nil), []*Recall{rec}, true)
	if len(rs) != 1 || rs[0].Level != Hold || !strings.HasSuffix(rs[0].Message, " This recall is closed.") {
		t.Errorf("include closed: %+v", rs)
	}
	if rs, _ := MatchItem(0, donation(nil), []*Recall{fsis("1", "", "UPC "+upcA, "False")}, false); len(rs) != 0 {
		t.Errorf("inactive FSIS used: %+v", rs)
	}
}

func TestResultOrder(t *testing.T) {
	recs := []*Recall{
		fda(fdaRec{num: "F-2", codeInfo: "UPC " + upcA, date: "20260101"}),
		fda(fdaRec{num: "F-3", codeInfo: "Lots L2207; UPC " + upcA, date: "20260601"}),
		fda(fdaRec{num: "F-4", codeInfo: "UPC " + upcA, date: "20260301"}),
		fda(fdaRec{num: "F-1", codeInfo: "UPC " + upcA, date: "20260301"}),
	}
	rs, _ := MatchItem(0, donation(func(d *Donation) { d.Lot = "Z9999" }), recs, false)
	var ids []string
	for _, r := range rs {
		ids = append(ids, r.RecallID)
	}
	if !reflect.DeepEqual(ids, []string{"F-1", "F-4", "F-2", "F-3"}) ||
		!reflect.DeepEqual(levels(rs), []string{Hold, Hold, Hold, Check}) {
		t.Errorf("order: %v %v", ids, levels(rs))
	}
}

func TestNameKey(t *testing.T) {
	d := Donation{ItemID: "D-1", Brand: "Demo", Description: "Alpha Beta"}
	cases := []struct {
		name string
		item Donation
		rec  *Recall
		want []string
	}{
		{"score 0.5 fires", d, fda(fdaRec{desc: "Demo Alpha Gamma", firm: "Demo"}), []string{Review}},
		{"score below 0.5", d, fda(fdaRec{desc: "Demo Gamma Delta", firm: "Demo"}), []string{}},
		{"brand missing", Donation{ItemID: "D-1", Brand: "Other Brand", Description: "Peanut Butter Creamy 16 oz"},
			fda(fdaRec{codeInfo: "x"}), []string{}},
		{"empty FSIS items", Donation{ItemID: "D-1", Brand: "Demo Farms", Description: "Peanut Butter"},
			fsis("001-2026", "Demo Farms Recalls Peanut Butter", "", "True"), []string{Review}},
	}
	for _, c := range cases {
		rs, _ := MatchItem(0, c.item, []*Recall{c.rec}, false)
		if got := levels(rs); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestNotes(t *testing.T) {
	codes := func(ws []Warning) []string {
		out := []string{}
		for _, w := range ws {
			out = append(out, w.Code)
		}
		return out
	}
	cases := []struct {
		name string
		item Donation
		recs []*Recall
		want []string
	}{
		{"KEY001 bad length", donation(func(d *Donation) { d.UPC = "123" }), nil, []string{"KEY001"}},
		{"KEY001 empty", donation(func(d *Donation) { d.UPC = "" }), nil, []string{"KEY001"}},
		{"KEY002 check digit", donation(func(d *Donation) { d.UPC = "012345678906" }), nil, []string{"KEY002"}},
		{"KEY003 lot range", donation(func(d *Donation) { d.Lot = "L120" }),
			[]*Recall{fda(fdaRec{codeInfo: "Lot L100-L120; UPC " + upcA})}, []string{"KEY003"}},
		{"no note", donation(nil), nil, []string{}},
	}
	for _, c := range cases {
		_, ws := MatchItem(0, c.item, c.recs, false)
		if got := codes(ws); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestCheckAllCounts(t *testing.T) {
	donations := []Donation{donation(func(d *Donation) { d.ItemID, d.Lot = "D-1", "L2207" }),
		{ItemID: "D-2", Brand: "Other", Description: "Soup"}}
	fdaSnap := Snapshot{Name: "FDA", Recalls: []*Recall{fda(fdaRec{codeInfo: "Lot L2207; UPC " + upcA})}}
	rep := CheckAll(donations, fdaSnap, Snapshot{Name: "FSIS"}, false)
	if rep.Counts != (Counts{Hold: 1, Clear: 1}) || rep.Checked != 2 || rep.FDACount != 1 {
		t.Errorf("counts: %+v", rep)
	}
}
