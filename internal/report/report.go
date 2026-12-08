// Package report renders analysis results as text, CSV, JSON, and
// Markdown.
package report

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/events"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/filter"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/session"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/stats"
)

// FileReport bundles everything computed for one log file.
type FileReport struct {
	Name     string
	Entries  []parser.Entry
	Sessions []session.Session
	Stats    stats.Stats
	Events   []events.Event
}

// Build computes sessions, statistics, and events for one file.
func Build(name string, entries []parser.Entry, opts events.Options) FileReport {
	sessions := session.Split(entries)
	return FileReport{
		Name:     name,
		Entries:  entries,
		Sessions: sessions,
		Stats:    stats.Compute(entries, sessions),
		Events:   events.Detect(entries, sessions, opts),
	}
}

// RenderAnalyze renders the per-file text summary.
func RenderAnalyze(reports []FileReport, topN int) string {
	var b strings.Builder
	for _, r := range reports {
		st := r.Stats
		fmt.Fprintf(&b, "== %s ==\n", r.Name)
		fmt.Fprintf(&b, "Lines: %d (parsed logs: %d, raw: %d, empty: %d, boot banners: %d, resets: %d, crashes: %d)\n",
			st.TotalLines, st.ParsedLogs, st.RawLines, st.EmptyLines, st.BootBanners, st.Resets, st.Crashes)
		fmt.Fprintf(&b, "Sessions: %d\n", st.Sessions)
		fmt.Fprintf(&b, "Uptime (sum of session durations): %d ms (%.3f s)\n",
			st.UptimeMs, float64(st.UptimeMs)/1000.0)
		fmt.Fprintf(&b, "Levels: E=%d W=%d I=%d D=%d V=%d\n",
			st.LevelCounts["E"], st.LevelCounts["W"], st.LevelCounts["I"],
			st.LevelCounts["D"], st.LevelCounts["V"])
		fmt.Fprintf(&b, "Error rate: %.2f/min, warning rate: %.2f/min\n",
			st.ErrorRatePerMin, st.WarningRatePerMin)
		if st.LargestGapFromLn > 0 {
			fmt.Fprintf(&b, "Largest gap: %d ms (lines %d->%d, session %d)\n",
				st.LargestGapMs, st.LargestGapFromLn, st.LargestGapToLn, st.LargestGapSession)
		} else {
			b.WriteString("Largest gap: n/a\n")
		}
		if top := stats.TopTags(st.TagCounts, topN); len(top) > 0 {
			b.WriteString("Top tags:\n")
			for _, tc := range top {
				fmt.Fprintf(&b, "  %s: %d\n", tc.Tag, tc.Count)
			}
		}
		fmt.Fprintf(&b, "Events: %d%s\n", len(r.Events), eventTypeSummary(r.Events))
	}
	return b.String()
}

func eventTypeSummary(evs []events.Event) string {
	if len(evs) == 0 {
		return ""
	}
	counts := make(map[string]int)
	for _, e := range evs {
		counts[e.Type]++
	}
	types := make([]string, 0, len(counts))
	for t := range counts {
		types = append(types, t)
	}
	sort.Strings(types)
	parts := make([]string, 0, len(types))
	for _, t := range types {
		parts = append(parts, fmt.Sprintf("%s=%d", t, counts[t]))
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// RenderSessions renders one line per boot session.
func RenderSessions(reports []FileReport) string {
	var b strings.Builder
	for _, r := range reports {
		fmt.Fprintf(&b, "== %s ==\n", r.Name)
		for _, ss := range r.Stats.PerSession {
			startMs, endMs := "-", "-"
			if ss.HasTimestamp {
				startMs = fmt.Sprintf("%d", ss.StartMs)
				endMs = fmt.Sprintf("%d", ss.EndMs)
			}
			reset := "-"
			if ss.ResetCode != "" {
				reset = ss.ResetCode
				if ss.ResetLabel != "" {
					reset += " (" + ss.ResetLabel + ")"
				}
			}
			fmt.Fprintf(&b, "Session %d: lines %d-%d, start_ms=%s, end_ms=%s, duration_ms=%d, reset=%s, logs=%d, E=%d W=%d I=%d D=%d V=%d, error_rate=%.2f/min, warning_rate=%.2f/min\n",
				ss.SessionIndex, ss.StartLine, ss.EndLine, startMs, endMs,
				ss.DurationMs, reset, ss.ParsedLogs,
				ss.LevelCounts["E"], ss.LevelCounts["W"], ss.LevelCounts["I"],
				ss.LevelCounts["D"], ss.LevelCounts["V"],
				ss.ErrorRatePerMin, ss.WarningRatePerMin)
		}
	}
	return b.String()
}

// RenderEvents renders one line per detected event.
func RenderEvents(reports []FileReport) string {
	var b strings.Builder
	for _, r := range reports {
		fmt.Fprintf(&b, "== %s ==\n", r.Name)
		if len(r.Events) == 0 {
			b.WriteString("No events detected.\n")
			continue
		}
		for _, e := range r.Events {
			ts := "-"
			if e.HasTimestamp {
				ts = fmt.Sprintf("%d", e.TimestampMs)
			}
			fmt.Fprintf(&b, "[session %d line %d ts=%s] %s", e.SessionIndex, e.LineNo, ts, e.Type)
			if e.IP != "" {
				fmt.Fprintf(&b, " ip=%s", e.IP)
			}
			if e.HasHeap {
				fmt.Fprintf(&b, " heap=%d", e.HeapBytes)
			}
			if e.Count > 0 {
				fmt.Fprintf(&b, " count=%d", e.Count)
			}
			if e.Detail != "" {
				fmt.Fprintf(&b, ": %s", e.Detail)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// FilterResult pairs a file name with its filtered entries.
type FilterResult struct {
	Name    string
	Entries []parser.Entry
}

// RenderFilter renders filtered entries, one log line each.
func RenderFilter(results []FilterResult) string {
	var b strings.Builder
	for _, r := range results {
		fmt.Fprintf(&b, "== %s ==\n", r.Name)
		for _, e := range r.Entries {
			b.WriteString(filter.FormatEntry(e))
			b.WriteString("\n")
		}
	}
	return b.String()
}
