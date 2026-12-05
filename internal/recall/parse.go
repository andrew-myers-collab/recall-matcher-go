package recall

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DataError means a file cannot be read. The command line turns it into exit code 2.
type DataError struct{ Msg string }

func (e *DataError) Error() string { return e.Msg }

func dataErr(format string, a ...any) error { return &DataError{fmt.Sprintf(format, a...)} }

// DonationColumns are the columns that the donation CSV must have.
var DonationColumns = []string{"item_id", "brand", "description", "upc", "lot", "best_by"}

var bom = []byte("\xef\xbb\xbf")

// ReadFunc reads a whole file. Nil means os.ReadFile.
type ReadFunc func(path string) ([]byte, error)

func readFile(read ReadFunc, path string) ([]byte, error) {
	if read == nil {
		read = os.ReadFile
	}
	data, err := read(path)
	if err != nil {
		reason := err.Error()
		var pe *fs.PathError
		if errors.Is(err, fs.ErrNotExist) {
			reason = "No such file or directory"
		} else if errors.As(err, &pe) {
			reason = pe.Err.Error()
		}
		return nil, dataErr("Cannot read %s: %s", path, reason)
	}
	return bytes.TrimPrefix(data, bom), nil
}

// pyStr writes a JSON value as Python str() would: null is empty text,
// true is "True", and whole numbers keep their digits.
func pyStr(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return "False"
	case json.Number:
		s := x.String()
		if !strings.ContainsAny(s, ".eE") {
			if s == "-0" {
				return "0"
			}
			return s // JSON integers have no leading zeros
		}
		f, err := x.Float64()
		if err != nil {
			return s
		}
		return pyFloat(f)
	default:
		b, _ := json.Marshal(x) // lists and objects: plain JSON text
		return string(b)
	}
}

// pyFloat gives the shortest form of f, as Python repr does.
func pyFloat(f float64) string {
	if math.IsInf(f, 0) {
		if f > 0 {
			return "inf"
		}
		return "-inf"
	}
	exp := 0
	if f != 0 {
		exp = int(math.Floor(math.Log10(math.Abs(f))))
	}
	if exp >= -4 && exp < 16 {
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	return strconv.FormatFloat(f, 'e', -1, 64)
}

func field(rec map[string]any, key string) string { return clean(pyStr(rec[key])) }

func readJSON(read ReadFunc, path string) (any, error) {
	data, err := readFile(read, path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return nil, dataErr("%s is not valid JSON.", path)
	}
	return v, nil
}

// records accepts a bare list or an object with a "results" list.
func records(data any, path string) ([]map[string]any, error) {
	if obj, ok := data.(map[string]any); ok {
		res, found := obj["results"]
		if !found {
			res = []any{}
		}
		data = res
	}
	list, ok := data.([]any)
	if !ok {
		return nil, dataErr("%s does not hold a list of recalls.", path)
	}
	var out []map[string]any
	for _, item := range list {
		if rec, ok := item.(map[string]any); ok {
			out = append(out, rec)
		}
	}
	return out, nil
}

// fetchedDate reads the "fetched" date of a snapshot, or the fallback date.
func fetchedDate(data any, fallback string) Date {
	obj, ok := data.(map[string]any)
	if !ok {
		return Date{}
	}
	if d := ParseDate(pyStr(obj["fetched"])); !d.IsZero() {
		return d
	}
	return ParseDate(fallback)
}

// FDARecall reads one openFDA food enforcement record.
func FDARecall(rec map[string]any) *Recall {
	desc := field(rec, "product_description")
	return NewRecall("FDA", field(rec, "recall_number"), desc+" "+field(rec, "code_info"), desc,
		field(rec, "classification"), field(rec, "recalling_firm"),
		ParseDate(pyStr(rec["report_date"])),
		strings.ToLower(field(rec, "status")) == "terminated")
}

// FSISRecall reads one USDA FSIS recall record.
func FSISRecall(rec map[string]any) *Recall {
	text := field(rec, "field_title") + " " + field(rec, "field_product_items")
	active := strings.ToLower(field(rec, "field_active_notice"))
	closed := active == "false" || active == "0" || active == "no" || active == "n"
	return NewRecall("FSIS", field(rec, "field_recall_number"), text, text,
		field(rec, "field_recall_classification"), "", ParseDate(pyStr(rec["field_recall_date"])), closed)
}

// LoadFDA reads an FDA snapshot. The fetch date falls back to meta.last_updated.
func LoadFDA(read ReadFunc, path string) (Snapshot, error) {
	data, err := readJSON(read, path)
	if err != nil {
		return Snapshot{}, err
	}
	fallback := ""
	if obj, ok := data.(map[string]any); ok {
		if meta, ok := obj["meta"].(map[string]any); ok {
			fallback = pyStr(meta["last_updated"])
		}
	}
	recs, err := records(data, path)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Name: "FDA", Path: path, Fetched: fetchedDate(data, fallback)}
	for _, rec := range recs {
		snap.Recalls = append(snap.Recalls, FDARecall(rec))
	}
	return snap, nil
}

// LoadFSIS reads a USDA FSIS snapshot.
func LoadFSIS(read ReadFunc, path string) (Snapshot, error) {
	data, err := readJSON(read, path)
	if err != nil {
		return Snapshot{}, err
	}
	recs, err := records(data, path)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Name: "FSIS", Path: path, Fetched: fetchedDate(data, "")}
	for _, rec := range recs {
		snap.Recalls = append(snap.Recalls, FSISRecall(rec))
	}
	return snap, nil
}

// LoadDonations reads the donation CSV. Blank rows are skipped.
func LoadDonations(read ReadFunc, path string) ([]Donation, error) {
	data, err := readFile(read, path)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, dataErr("%s is not a text file.", path)
	}
	rd := csv.NewReader(bytes.NewReader(data))
	rd.FieldsPerRecord = -1
	rd.LazyQuotes = true
	rows, err := rd.ReadAll()
	if err != nil {
		return nil, dataErr("%s is not a valid CSV file: %v", path, err)
	}
	// A first line that is empty gives no column names, as in the original.
	var header []string
	if len(rows) > 0 && !bytes.HasPrefix(data, []byte("\n")) && !bytes.HasPrefix(data, []byte("\r\n")) {
		header, rows = rows[0], rows[1:]
	}
	col := map[string]int{}
	for i, name := range header {
		col[name] = i // a repeated name: the last one counts
	}
	var missing []string
	for _, c := range DonationColumns {
		if _, ok := col[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, dataErr("%s lacks the column(s): %s.", path, strings.Join(missing, ", "))
	}
	var out []Donation
	for _, row := range rows {
		v := make([]string, len(DonationColumns))
		blank := true
		for i, c := range DonationColumns {
			if j := col[c]; j < len(row) {
				v[i] = strip(row[j])
			}
		}
		for j := 0; j < len(row) && j < len(header); j++ {
			if strip(row[j]) != "" {
				blank = false
			}
		}
		if blank {
			continue
		}
		out = append(out, Donation{v[0], v[1], v[2], v[3], v[4], v[5]})
	}
	return out, nil
}
