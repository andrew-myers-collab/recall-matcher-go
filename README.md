# recall-matcher-go

[![ci](https://github.com/andrew-myers-collab/recall-matcher-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/recall-matcher-go/actions/workflows/ci.yml)

A Go port of the Python tool `recall-matcher`.

Donated food can be under a public recall, and a volunteer cannot read every recall notice.
`recallmatch` compares a donation list (CSV) with saved copies of public FDA and USDA recall data.
It tells the volunteer, in plain words, which items to hold back and which to check by hand.
This port gives the same rules, the same rule IDs, and the same output as the original, so that a
reader can compare the two implementations.

**This tool compares codes. It does not say that food is safe.**

## Quick start

Go 1.22 or newer. Standard library only.

```
go run . demo
go run . check samples/donation_sample.csv
go run . holdlist samples/donation_sample.csv
go test ./...
```

The default snapshot paths are the same as in the original: `snapshots/fda_food_enforcement.json`
and `snapshots/fsis_recalls.json`. The demo data is embedded in the binary, so `demo` runs from any folder.

## Sample output

Output of `go run . demo` (the notes section is shortened here):

```
Demo: bundled synthetic data. Real recalls are not used.

Checked 20 items against 12 FDA and 6 USDA recalls. HOLD 3, CHECK 2, REVIEW 1, clear 14.

HOLD  D-001 Demo Farms Peanut Butter Creamy 16 oz: matches recall F-0001-2026 (Class II). Do not put it on the shelf. Ask the coordinator.
HOLD  D-002 Sample Mills Whole Wheat Flour 5 lb: matches recall F-0002-2026 (Class II). Do not put it on the shelf. Ask the coordinator.
HOLD  D-003 Demo Farms Chicken Noodle Soup 14 oz: matches recall 001-2026 (Class I). Do not put it on the shelf. Ask the coordinator.
CHECK D-004 Demo Farms Strawberry Jam 12 oz: the product is on recall F-0003-2026 (Class II) for some lots. Read the lot on the package: the recall lists L3301, L3302.
CHECK D-005 Sample Mills Pancake Mix 32 oz: the product is on recall F-0004-2026 (Class I) for some lots. Read the lot on the package: the recall lists L100-L120.
REVIEW D-006 Sample Mills Frozen Beef Dumplings 10 oz: the name looks like recall 002-2026 (Class II) but no product code matches.

Notes:
NOTE D-003 KEY002: the UPC check digit is wrong. Check that the UPC was typed correctly. The tool still used it.
NOTE D-005 KEY003: recall F-0004-2026 lists a lot range. The tool does not expand ranges. Check by hand.

A clear result only means no match in the saved data.
```

## The four matching keys

- **U, product code.** The donation UPC (spaces and hyphens removed, padded to 14 digits) equals a
  product code in the recall text. Whole digit runs only: a 12-digit UPC is not matched inside a longer number.
- **L, lot.** The donation lot equals a lot after `LOT`, `LOTS`, `BATCH`, `CODE`, `CODES`, or `L#`.
  The lot needs 3 or more letters and digits. A range such as `L100-L120` is not expanded.
- **D, date.** The best-by date equals a date in the recall text (`03/01/2027`, `2027-03-01`,
  `MAR 1 2027`, `03/01/27`) or falls in a month-only value such as `MARCH 2027`.
- **N, name.** Brand plus description share half or more of their words with the recall product
  text (Jaccard score 0.5 or more), and the brand appears in the recall.

A lot alone or a date alone never makes a result.

- **HOLD**: the product code matches, and the lot or date also matches, or the recall names no lots and no dates.
- **CHECK**: the product code matches, the recall lists lots or dates, and the donation has none or none match.
- **REVIEW**: only the name looks like a recall. A person decides.
- **Clear**: no match in the saved data. Clear does not mean safe.

Notes: `KEY001` the UPC has a wrong length; `KEY002` the UPC check digit is wrong; `KEY003` the recall lists a lot range.

Exit codes: 0 = no HOLD, CHECK, or REVIEW; 1 = at least one; 2 = usage error or unreadable file.

## Commands

```
check DONATION.csv [--fda FILE] [--fsis FILE] [--format text|csv|json] [--out FILE] [--include-closed]
holdlist DONATION.csv [--fda FILE] [--fsis FILE] [--out FILE] [--include-closed]
age [--fda FILE] [--fsis FILE] --today YYYY-MM-DD
demo
```

Donation CSV columns: `item_id,brand,description,upc,lot,best_by`. If a snapshot is more than 7 days
old, `check` prints `The recall data is N days old. Refresh it before you rely on this check.`
The exit code does not change.

## Data sources

- openFDA food enforcement: `https://api.fda.gov/food/enforcement.json`.
- USDA FSIS recall API: `https://www.fsis.usda.gov/fsis/api/recall/v/1`.
- GS1 General Specifications: the mod-10 check digit.

The snapshot format is the same as in the original. This port does not download data (see below).

## Design notes

- `internal/recall` holds the logic: `keys.go` (the four keys), `parse.go` (CSV and JSON),
  `match.go` (levels and messages), `output.go` (text, CSV, JSON, hold list), `report.go` (age check).
  `main.go` is the command line.
- Go regular expressions have no look-around. The product code and lot readers are small
  hand-written scanners. The date readers use a regular expression plus a check of the character
  before and after each match; when that check fails, the search starts again one character later,
  as the original does.
- The name score test uses whole numbers (`2 * shared >= all`), so no float rounding can change it.
- The JSON report keeps the key order of the original and writes non-ASCII text as `\u` escapes, as Python does.
- `run(args, stdout, stderr, today)` is the whole program, so the tests fix "today" without a new option.
- The tests are table-driven. The golden tests run every command of each case in `golden/` and compare
  stdout, stderr, and the exit code with the output of the original.

## Differences from the original

- `fetch` is not ported. It is the only network command of the original. Use the original to refresh
  the snapshots. `fetch` in this port gives a usage error (exit 2).
- `best_by` accepts `YYYY-MM-DD` and `YYYYMMDD`. Python `date.fromisoformat` also accepts ISO week dates; this port does not.
- Digits and spaces in recall text are ASCII only. Python also reads other Unicode digits.
- A file written with `--out` always has LF line ends. The original writes the line ends of the platform.
- If the `--out` file cannot be written, the original stops with a Python traceback (exit 1). This port prints an error and exits 2.
- The wording of usage and file error messages differs. The exit codes are the same.
- A list or object in a recall text field is read as JSON text, not as Python `repr` text.
- The demo data is embedded in the binary.

## Limits

- It reads recall text with simple patterns. A lot list in free prose can be missed or read wrongly;
  a wrong lot list leads to a CHECK, not to a silent clear.
- A lot range with spaces around the hyphen (`L100 - L120`) is not read as a range.
- The name key needs a similar name and the brand in the recall.
- The saved data is only as new as the last fetch with the original tool.
- No store brand feeds, no email alerts, no image reading, no drug or device recalls.

## All data is synthetic

All data is synthetic. Every name, product, code, lot, and date in this repository is made up.
Do not use the sample files as real recall data.

## License

MIT. See `LICENSE`.
