# Golden files

Each folder is one case. The inputs (`donation.csv`, `fda.json`, `fsis.json`) are synthetic.
The outputs come from the original Python tool `recall-matcher`. They were made on the build
machine with `python golden/regen.py ../recall-matcher` (run from the root of this repository).
No expected value was written by hand.

| Case | Purpose | "Today" |
|---|---|---|
| `clean` | five items with no match (exit 0) | 2026-05-30 |
| `planted` | the original sample with its planted defects (exit 1) | 2026-05-30 |
| `closed-stale` | `--include-closed`, and data 8 days old (stale warning) | 2026-06-07 |
| `edge-parsing` | odd recall text: lot keywords, separators, ranges, date forms, HTML, a bare FSIS list, number and boolean fields, blank CSV rows | 2026-05-30 |

Each case has five outputs: `check.json`, `check.txt`, `check.csv`, `holdlist.txt`, and `age.txt`.
`case.json` holds the exact arguments, the exit code, and the stderr text of each run.
`demo.txt` is the output of the original `demo` command.

The original reads "today" from the clock. The script fixes it with a mock, and the Go tests pass
the same date to `run`.
