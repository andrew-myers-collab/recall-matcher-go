// Command recallmatch compares donated food with saved public recall data.
//
// This tool compares codes. It does not say that food is safe.
package main

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"example.com/recall-matcher-go/internal/recall"
)

// The demo data is part of the binary, so the demo runs from any folder.
//
//go:embed snapshots/*.json samples/donation_sample.csv
var bundled embed.FS

const (
	defaultFDA  = "snapshots/fda_food_enforcement.json"
	defaultFSIS = "snapshots/fsis_recalls.json"
	usageText   = `usage: recallmatch {check,holdlist,age,demo} ...

Compare donated food with saved recall data.

commands:
  check DONATION.csv [--fda FILE] [--fsis FILE] [--format text|csv|json] [--out FILE] [--include-closed]
  holdlist DONATION.csv [--fda FILE] [--fsis FILE] [--out FILE] [--include-closed]
  age [--fda FILE] [--fsis FILE] --today YYYY-MM-DD
  demo

Exit codes: 0 = no HOLD, CHECK, or REVIEW; 1 = at least one; 2 = usage error or unreadable file.
`
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, func() recall.Date { return recall.FromTime(time.Now()) }))
}

// usageError is a command-line mistake (exit code 2).
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// options holds the parsed command line of one command.
type options struct {
	positional []string
	values     map[string]string
	flags      map[string]bool
	help       bool
}

// parseArgs reads "--name value", "--name=value", and boolean flags.
// A unique prefix of an option name is accepted, as in the original.
func parseArgs(args []string, valued, boolean []string, npos int) (options, error) {
	o := options{values: map[string]string{}, flags: map[string]bool{}}
	all := append(append([]string{}, valued...), boolean...)
	isValued := func(name string) bool {
		for _, v := range valued {
			if v == name {
				return true
			}
		}
		return false
	}
	onlyPositional := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case onlyPositional || a == "-" || !strings.HasPrefix(a, "-"):
			o.positional = append(o.positional, a)
			continue
		case a == "--":
			onlyPositional = true
			continue
		case a == "-h" || a == "--help":
			o.help = true
			continue
		}
		name, value, hasValue := strings.Cut(a, "=")
		full, err := resolve(name, all)
		if err != nil {
			return o, err
		}
		if !isValued(full) {
			if hasValue {
				return o, usageError{fmt.Sprintf("argument %s: ignored explicit argument '%s'", full, value)}
			}
			o.flags[full] = true
			continue
		}
		if !hasValue {
			if i+1 >= len(args) || (strings.HasPrefix(args[i+1], "-") && args[i+1] != "-") {
				return o, usageError{fmt.Sprintf("argument %s: expected one argument", full)}
			}
			i++
			value = args[i]
		}
		o.values[full] = value
	}
	if len(o.positional) > npos {
		return o, usageError{"unrecognized arguments: " + strings.Join(o.positional[npos:], " ")}
	}
	return o, nil
}

func resolve(name string, all []string) (string, error) {
	var hits []string
	for _, opt := range all {
		if opt == name {
			return opt, nil
		}
		if strings.HasPrefix(name, "--") && len(name) > 2 && strings.HasPrefix(opt, name) {
			hits = append(hits, opt)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return "", usageError{"unrecognized arguments: " + name}
	}
	return "", usageError{fmt.Sprintf("ambiguous option: %s could match %s", name, strings.Join(hits, ", "))}
}

func (o options) get(name, fallback string) string {
	if v, ok := o.values[name]; ok {
		return v
	}
	return fallback
}

// run is the whole program. today gives the date for the age check.
func run(args []string, stdout, stderr io.Writer, today func() recall.Date) int {
	code, err := dispatch(args, stdout, stderr, today)
	var ue usageError
	var de *recall.DataError
	switch {
	case errors.As(err, &ue):
		fmt.Fprint(stderr, strings.SplitN(usageText, "\n", 2)[0]+"\n")
		fmt.Fprintf(stderr, "recallmatch: error: %s\n", ue.msg)
		return 2
	case errors.As(err, &de):
		fmt.Fprintf(stderr, "Error: %s\n", de.Msg)
		return 2
	case err != nil:
		fmt.Fprintf(stderr, "Error: %s\n", err)
		return 2
	}
	return code
}

func dispatch(args []string, stdout, stderr io.Writer, today func() recall.Date) (int, error) {
	if len(args) == 0 {
		return 0, usageError{"the following arguments are required: command"}
	}
	if args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usageText)
		return 0, nil
	}
	snapOpts := []string{"--fda", "--fsis"}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "check":
		o, err := parseArgs(rest, append(snapOpts, "--format", "--out"), []string{"--include-closed"}, 1)
		if err != nil || o.help {
			return helpOr(o, err, stdout)
		}
		format := o.get("--format", "text")
		render := map[string]func(recall.Report) string{
			"text": recall.TextReport, "csv": recall.CSVReport, "json": recall.JSONReport}[format]
		if render == nil {
			return 0, usageError{fmt.Sprintf("argument --format: invalid choice: '%s' (choose from csv, json, text)", format)}
		}
		return report(o, format, render, stdout, stderr, today)
	case "holdlist":
		o, err := parseArgs(rest, append(snapOpts, "--out"), []string{"--include-closed"}, 1)
		if err != nil || o.help {
			return helpOr(o, err, stdout)
		}
		return report(o, "text", recall.HoldList, stdout, stderr, today)
	case "age":
		o, err := parseArgs(rest, append(snapOpts, "--today"), nil, 0)
		if err != nil || o.help {
			return helpOr(o, err, stdout)
		}
		return age(o, stdout)
	case "demo":
		o, err := parseArgs(rest, nil, nil, 0)
		if err != nil || o.help {
			return helpOr(o, err, stdout)
		}
		return demo(stdout, today)
	case "fetch":
		return 0, usageError{"the fetch command is not part of this port; use the original recall-matcher to refresh the snapshots"}
	default:
		return 0, usageError{fmt.Sprintf("argument command: invalid choice: '%s' (choose from check, holdlist, age, demo)", cmd)}
	}
}

func helpOr(o options, err error, stdout io.Writer) (int, error) {
	if err != nil {
		return 0, err
	}
	fmt.Fprint(stdout, usageText)
	return 0, nil
}

// report runs check or holdlist. Age lines go to stderr for csv and json.
func report(o options, format string, render func(recall.Report) string,
	stdout, stderr io.Writer, today func() recall.Date) (int, error) {
	if len(o.positional) == 0 {
		return 0, usageError{"the following arguments are required: donation"}
	}
	rep, err := recall.BuildReport(nil, o.positional[0], o.get("--fda", defaultFDA),
		o.get("--fsis", defaultFSIS), o.flags["--include-closed"], today())
	if err != nil {
		return 0, err
	}
	if format != "text" && len(rep.AgeLines) > 0 {
		fmt.Fprintln(stderr, strings.Join(rep.AgeLines, "\n"))
	}
	text := render(rep)
	if out, ok := o.values["--out"]; ok && out != "" {
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			return 0, fmt.Errorf("cannot write %s: %w", out, err)
		}
		fmt.Fprintf(stdout, "Report written to %s.\n%s\n", out, recall.SummaryLine(rep))
	} else {
		fmt.Fprint(stdout, text)
	}
	if len(rep.Results) > 0 {
		return 1, nil
	}
	return 0, nil
}

func age(o options, stdout io.Writer) (int, error) {
	todayText, ok := o.values["--today"]
	if !ok {
		return 0, usageError{"the following arguments are required: --today"}
	}
	now, ok := recall.ParseISODate(todayText)
	if !ok {
		return 0, fmt.Errorf("Invalid isoformat string: '%s'", todayText)
	}
	fda, err := recall.LoadFDA(nil, o.get("--fda", defaultFDA))
	if err != nil {
		return 0, err
	}
	fsis, err := recall.LoadFSIS(nil, o.get("--fsis", defaultFSIS))
	if err != nil {
		return 0, err
	}
	snaps := []recall.Snapshot{fda, fsis}
	for _, s := range snaps {
		if days, known := recall.AgeDays(s, now); known {
			fmt.Fprintf(stdout, "%s snapshot: fetched %s, %d days old.\n", s.Name, s.Fetched, days)
		} else {
			fmt.Fprintf(stdout, "%s snapshot: fetch date unknown.\n", s.Name)
		}
	}
	for _, line := range recall.StaleLines(snaps, now) {
		fmt.Fprintln(stdout, line)
	}
	return 0, nil
}

// demo checks the bundled sample. It always exits 0.
func demo(stdout io.Writer, today func() recall.Date) (int, error) {
	fda, err := recall.LoadFDA(bundled.ReadFile, defaultFDA)
	if err != nil {
		return 0, err
	}
	now := fda.Fetched // the demo data never looks old
	if now.IsZero() {
		now = today()
	}
	rep, err := recall.BuildReport(bundled.ReadFile, "samples/donation_sample.csv", defaultFDA, defaultFSIS, false, now)
	if err != nil {
		return 0, err
	}
	fmt.Fprint(stdout, "Demo: bundled synthetic data. Real recalls are not used.\n\n")
	fmt.Fprint(stdout, recall.TextReport(rep))
	return 0, nil
}
