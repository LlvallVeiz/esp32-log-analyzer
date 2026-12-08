// Command esp32-log-analyzer analyses ESP-IDF serial logs: it parses
// log lines, splits them into boot sessions, computes statistics,
// detects WiFi/MQTT/heap/reboot events, and exports session summaries.
//
// Usage:
//
//	esp32-log-analyzer <subcommand> [flags] <log-file>...
//
// Subcommands: analyze, sessions, filter, export, events.
// Multiple files may be given at once (batch mode).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/events"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/filter"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/report"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usageText = `esp32-log-analyzer - analyse ESP-IDF serial logs

Usage:
  esp32-log-analyzer <subcommand> [flags] <log-file>...

Subcommands:
  analyze   Print a text summary (levels, tags, rates, gaps)
  sessions  List boot sessions
  filter    Print log lines matching level/tag/time filters
  export    Export the session summary as csv, json, or md
  events    List detected WiFi/MQTT/heap/reboot/crash events

Examples:
  esp32-log-analyzer analyze examples/normal-voltread-mqtt.log
  esp32-log-analyzer sessions examples/reboot-loop.log
  esp32-log-analyzer filter --level E,W --tag wifi examples/wifi-errors.log
  esp32-log-analyzer export --format csv examples/normal-voltread-mqtt.log
  esp32-log-analyzer events examples/wifi-errors.log
`

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return 0
	case "analyze":
		return runAnalyze(args[1:], stdout, stderr)
	case "sessions":
		return runSessions(args[1:], stdout, stderr)
	case "filter":
		return runFilter(args[1:], stdout, stderr)
	case "export":
		return runExport(args[1:], stdout, stderr)
	case "events":
		return runEvents(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "error: unknown subcommand %q\n\n%s", args[0], usageText)
		return 2
	}
}

// loadReports parses every file and builds its report.
func loadReports(files []string, opts events.Options) ([]report.FileReport, error) {
	reports := make([]report.FileReport, 0, len(files))
	for _, path := range files {
		entries, err := parser.ParseFile(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		reports = append(reports, report.Build(path, entries, opts))
	}
	return reports, nil
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func requireFiles(fs *flag.FlagSet, stderr io.Writer) ([]string, bool) {
	files := fs.Args()
	if len(files) == 0 {
		fmt.Fprintln(stderr, "error: at least one log file is required")
		return nil, false
	}
	return files, true
}

func eventOptions(fs *flag.FlagSet) (*int, *int64) {
	repeat := fs.Int("repeat-threshold", 3, "identical error lines needed for a repeated_error event")
	shortMs := fs.Int64("short-session-ms", 10000, "session duration (ms) below which a session counts as short")
	return repeat, shortMs
}

func runAnalyze(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("analyze", stderr)
	top := fs.Int("top", 10, "number of top tags to show")
	repeat, shortMs := eventOptions(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	files, ok := requireFiles(fs, stderr)
	if !ok {
		return 2
	}
	if *top < 0 {
		fmt.Fprintln(stderr, "error: --top must be >= 0")
		return 2
	}
	opts := events.Options{RepeatThreshold: *repeat, ShortSessionMs: *shortMs, RebootLoopMin: 3}
	reports, err := loadReports(files, opts)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, report.RenderAnalyze(reports, *top))
	return 0
}

func runSessions(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("sessions", stderr)
	repeat, shortMs := eventOptions(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	files, ok := requireFiles(fs, stderr)
	if !ok {
		return 2
	}
	opts := events.Options{RepeatThreshold: *repeat, ShortSessionMs: *shortMs, RebootLoopMin: 3}
	reports, err := loadReports(files, opts)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, report.RenderSessions(reports))
	return 0
}

func runEvents(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("events", stderr)
	repeat, shortMs := eventOptions(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	files, ok := requireFiles(fs, stderr)
	if !ok {
		return 2
	}
	if *repeat <= 0 || *shortMs <= 0 {
		fmt.Fprintln(stderr, "error: --repeat-threshold and --short-session-ms must be > 0")
		return 2
	}
	opts := events.Options{RepeatThreshold: *repeat, ShortSessionMs: *shortMs, RebootLoopMin: 3}
	reports, err := loadReports(files, opts)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, report.RenderEvents(reports))
	return 0
}

func runFilter(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("filter", stderr)
	levelStr := fs.String("level", "", "comma-separated levels to keep (E,W,I,D,V)")
	tag := fs.String("tag", "", "tag substring to keep (case-insensitive)")
	since := fs.Int64("since", -1, "earliest timestamp (ms since boot) to keep")
	until := fs.Int64("until", -1, "latest timestamp (ms since boot) to keep")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	files, ok := requireFiles(fs, stderr)
	if !ok {
		return 2
	}
	levels, err := filter.ParseLevels(*levelStr)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	criteria := filter.Criteria{Levels: levels, Tag: *tag}
	if *since >= 0 {
		criteria.SinceMs = *since
		criteria.HasSince = true
	}
	if *until >= 0 {
		criteria.UntilMs = *until
		criteria.HasUntil = true
	}
	if criteria.HasSince && criteria.HasUntil && criteria.SinceMs > criteria.UntilMs {
		fmt.Fprintln(stderr, "error: --since must be <= --until")
		return 2
	}

	results := make([]report.FilterResult, 0, len(files))
	for _, path := range files {
		entries, err := parser.ParseFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "error: %s: %v\n", path, err)
			return 1
		}
		results = append(results, report.FilterResult{
			Name:    path,
			Entries: filter.Apply(entries, criteria),
		})
	}
	fmt.Fprint(stdout, report.RenderFilter(results))
	return 0
}

func runExport(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("export", stderr)
	format := fs.String("format", "json", "export format: csv, json, or md")
	out := fs.String("out", "", "write output to this file instead of stdout")
	repeat, shortMs := eventOptions(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	files, ok := requireFiles(fs, stderr)
	if !ok {
		return 2
	}
	opts := events.Options{RepeatThreshold: *repeat, ShortSessionMs: *shortMs, RebootLoopMin: 3}
	reports, err := loadReports(files, opts)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	var rendered string
	switch *format {
	case "csv":
		rendered, err = report.RenderCSV(reports)
	case "json":
		rendered, err = report.RenderJSON(reports)
	case "md", "markdown":
		rendered = report.RenderMarkdown(reports)
	default:
		fmt.Fprintf(stderr, "error: invalid --format %q (want csv, json, or md)\n", *format)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	if *out != "" {
		if err := os.WriteFile(*out, []byte(rendered), 0o644); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Fprint(stdout, rendered)
	return 0
}
