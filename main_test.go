package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/recall-matcher-go/internal/recall"
)

const (
	sample = "samples/donation_sample.csv"
	fdaArg = "snapshots/fda_food_enforcement.json"
	fsArg  = "snapshots/fsis_recalls.json"
)

// call runs the program with a fixed "today".
func call(today recall.Date, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb, func() recall.Date { return today })
	return code, out.String(), errb.String()
}

var snapDay = recall.Date{Year: 2026, Month: 5, Day: 30}

func normalize(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return normalize(string(b))
}

// goldenCase runs every command that the original ran for one case and
// compares stdout, stderr, and the exit code with the saved files.
func goldenCase(t *testing.T, name string) {
	dir := filepath.Join("golden", name)
	var meta struct {
		Today string `json:"today"`
		Runs  map[string]struct {
			Args   []string `json:"args"`
			Exit   int      `json:"exit"`
			Stderr string   `json:"stderr"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(dir, "case.json"))), &meta); err != nil {
		t.Fatal(err)
	}
	today, ok := recall.ParseISODate(meta.Today)
	if !ok || len(meta.Runs) < 5 {
		t.Fatalf("bad case.json in %s", dir)
	}
	for file, r := range meta.Runs {
		code, out, errText := call(today, r.Args...)
		if want := readText(t, filepath.Join(dir, file)); normalize(out) != want {
			t.Errorf("%s/%s: output differs\n--- got\n%s\n--- want\n%s", name, file, out, want)
		}
		if code != r.Exit {
			t.Errorf("%s/%s: exit %d, want %d", name, file, code, r.Exit)
		}
		if normalize(errText) != normalize(r.Stderr) {
			t.Errorf("%s/%s: stderr %q, want %q", name, file, errText, r.Stderr)
		}
	}
}

func TestGoldenClean(t *testing.T)       { goldenCase(t, "clean") }
func TestGoldenPlanted(t *testing.T)     { goldenCase(t, "planted") }
func TestGoldenClosedStale(t *testing.T) { goldenCase(t, "closed-stale") }
func TestGoldenEdgeParsing(t *testing.T) { goldenCase(t, "edge-parsing") }

func TestDemoMatchesOriginal(t *testing.T) {
	code, out, _ := call(recall.Date{Year: 2030, Month: 1, Day: 1}, "demo")
	if code != 0 {
		t.Errorf("demo exit %d, want 0", code)
	}
	if want := readText(t, "golden/demo.txt"); normalize(out) != want {
		t.Errorf("demo output differs\n--- got\n%s\n--- want\n%s", out, want)
	}
	if !strings.Contains(out, "HOLD 3, CHECK 2, REVIEW 1, clear 14.") || strings.Contains(out, "days old") {
		t.Errorf("demo summary: %s", out)
	}
}

func TestUsageErrorsExit2(t *testing.T) {
	cases := [][]string{
		{},
		{"nosuch"},
		{"check"},
		{"check", sample, "--format", "xml"},
		{"check", sample, "--colour"},
		{"check", sample, "--f", "x"}, // ambiguous: --fda, --fsis, --format
		{"check", sample, "--out"},
		{"check", sample, "extra.csv"},
		{"age"},
		{"demo", "now"},
		{"fetch"},
	}
	for _, args := range cases {
		if code, _, errText := call(snapDay, args...); code != 2 || !strings.Contains(errText, "error:") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errText)
		}
	}
}

func TestInputErrorsExit2(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.csv")
	badJSON := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(empty, nil, 0o644)
	_ = os.WriteFile(badJSON, []byte("{not json"), 0o644)
	cases := []struct {
		name string
		args []string
	}{
		{"missing donation file", []string{"check", filepath.Join(dir, "none.csv"), "--fda", fdaArg, "--fsis", fsArg}},
		{"empty donation file", []string{"check", empty, "--fda", fdaArg, "--fsis", fsArg}},
		{"bad JSON snapshot", []string{"holdlist", sample, "--fda", badJSON, "--fsis", fsArg}},
		{"bad today value", []string{"age", "--fda", fdaArg, "--fsis", fsArg, "--today", "2026-13-01"}},
		{"bad JSON in age", []string{"age", "--fda", badJSON, "--fsis", badJSON, "--today", "2026-06-01"}},
	}
	for _, c := range cases {
		if code, _, errText := call(snapDay, c.args...); code != 2 || !strings.HasPrefix(errText, "Error: ") {
			t.Errorf("%s: exit %d, stderr %q", c.name, code, errText)
		}
	}
}

func TestExitCodes(t *testing.T) {
	if code, _, _ := call(snapDay, "check", sample, "--fda", fdaArg, "--fsis", fsArg); code != 1 {
		t.Errorf("findings: exit %d, want 1", code)
	}
	clearCSV := filepath.Join(t.TempDir(), "clear.csv")
	_ = os.WriteFile(clearCSV, []byte("item_id,brand,description,upc,lot,best_by\nC-1,Acme Pantry,Honey 12 oz,099980000200,,\n"), 0o644)
	if code, _, _ := call(snapDay, "check", clearCSV, "--fda", fdaArg, "--fsis", fsArg); code != 0 {
		t.Errorf("clear: exit %d, want 0", code)
	}
	if code, out, _ := call(snapDay, "--help"); code != 0 || !strings.Contains(out, "usage:") {
		t.Errorf("help: exit %d", code)
	}
}

func TestAgeWarningAt8DaysNot7(t *testing.T) {
	line := "The recall data is 8 days old. Refresh it before you rely on this check."
	code, out, _ := call(recall.Date{Year: 2026, Month: 6, Day: 7}, "check", sample, "--fda", fdaArg, "--fsis", fsArg)
	if !strings.Contains(out, line) || code != 1 {
		t.Errorf("8 days: exit %d\n%s", code, out)
	}
	if _, out, _ := call(recall.Date{Year: 2026, Month: 6, Day: 6}, "check", sample, "--fda", fdaArg, "--fsis", fsArg); strings.Contains(out, "days old") {
		t.Errorf("7 days must not warn:\n%s", out)
	}
}

func TestOutOptionAndAbbreviation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.csv")
	code, out, _ := call(snapDay, "check", sample, "--fda="+fdaArg, "--fsis", fsArg, "--form", "csv", "--out", path)
	if code != 1 || !strings.HasPrefix(out, "Report written to "+path+".\nChecked 20 items") {
		t.Errorf("exit %d, stdout %q", code, out)
	}
	if !strings.HasPrefix(readText(t, path), "item_id,level") {
		t.Error("CSV file not written")
	}
}

func TestDefaultSnapshotPaths(t *testing.T) {
	code, out, _ := call(snapDay, "holdlist", sample, "--include-closed")
	if code != 1 || !strings.Contains(out, "[ ] D-007  Demo Farms Granola Bars 8 ct") {
		t.Errorf("exit %d\n%s", code, out)
	}
}
