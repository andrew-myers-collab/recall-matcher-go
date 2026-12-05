"""Make the golden files from the original Python tool.

Run from the root of this repository:
    python golden/regen.py ../recall-matcher
The original must be a sibling folder. Set PYTHONDONTWRITEBYTECODE=1 so the
original folder does not change.
"""
import contextlib
import io
import json
import sys
from datetime import date
from unittest import mock

sys.path.insert(0, sys.argv[1] if len(sys.argv) > 1 else "../recall-matcher")
from recallmatch import cli  # noqa: E402

# case name -> (today, include_closed)
CASES = {
    "clean": ("2026-05-30", False),
    "planted": ("2026-05-30", False),
    "closed-stale": ("2026-06-07", True),
    "edge-parsing": ("2026-05-30", False),
}

# output file -> command (the case folder and flags are added below)
RUNS = {
    "check.json": ["check", "--format", "json"],
    "check.txt": ["check", "--format", "text"],
    "check.csv": ["check", "--format", "csv"],
    "holdlist.txt": ["holdlist"],
    "age.txt": ["age"],
}


def run(argv, today):
    out, err = io.StringIO(), io.StringIO()
    with mock.patch.object(cli, "today", lambda: today), \
            contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        code = cli.main(argv)
    return code, out.getvalue(), err.getvalue()


for name, (today, closed) in CASES.items():
    base = f"golden/{name}"
    snaps = ["--fda", f"{base}/fda.json", "--fsis", f"{base}/fsis.json"]
    meta = {"today": today, "include_closed": closed, "runs": {}}
    for out_name, cmd in RUNS.items():
        if cmd[0] == "age":
            argv = cmd + snaps + ["--today", today]
        else:
            argv = [cmd[0], f"{base}/donation.csv"] + cmd[1:] + snaps
            if closed:
                argv.append("--include-closed")
        code, out, err = run(argv, date.fromisoformat(today))
        with open(f"{base}/{out_name}", "w", encoding="utf-8", newline="\n") as fh:
            fh.write(out)
        meta["runs"][out_name] = {"args": argv, "exit": code, "stderr": err}
    with open(f"{base}/case.json", "w", encoding="utf-8", newline="\n") as fh:
        json.dump(meta, fh, indent=2)
        fh.write("\n")
    print(name, {k: v["exit"] for k, v in meta["runs"].items()})

# The demo uses the bundled data and the snapshot date, so "today" does not matter.
code, out, _ = run(["demo"], date(2030, 1, 1))
with open("golden/demo.txt", "w", encoding="utf-8", newline="\n") as fh:
    fh.write(out)
print("demo", code)
