package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
)

// RenderCSV renders the per-session summary as CSV. One row per
// session; the file column identifies the source in batch mode.
func RenderCSV(reports []FileReport) (string, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{
		"file", "session", "start_line", "end_line", "start_ms", "end_ms",
		"duration_ms", "total_lines", "parsed_logs", "errors", "warnings",
		"infos", "debugs", "verboses", "reset_code", "reset_label",
		"largest_gap_ms", "error_rate_per_min", "warning_rate_per_min",
	}
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, r := range reports {
		for _, ss := range r.Stats.PerSession {
			startMs, endMs := "", ""
			if ss.HasTimestamp {
				startMs = fmt.Sprintf("%d", ss.StartMs)
				endMs = fmt.Sprintf("%d", ss.EndMs)
			}
			row := []string{
				r.Name,
				fmt.Sprintf("%d", ss.SessionIndex),
				fmt.Sprintf("%d", ss.StartLine),
				fmt.Sprintf("%d", ss.EndLine),
				startMs, endMs,
				fmt.Sprintf("%d", ss.DurationMs),
				fmt.Sprintf("%d", ss.TotalLines),
				fmt.Sprintf("%d", ss.ParsedLogs),
				fmt.Sprintf("%d", ss.LevelCounts["E"]),
				fmt.Sprintf("%d", ss.LevelCounts["W"]),
				fmt.Sprintf("%d", ss.LevelCounts["I"]),
				fmt.Sprintf("%d", ss.LevelCounts["D"]),
				fmt.Sprintf("%d", ss.LevelCounts["V"]),
				ss.ResetCode, ss.ResetLabel,
				fmt.Sprintf("%d", ss.LargestGapMs),
				fmt.Sprintf("%.2f", ss.ErrorRatePerMin),
				fmt.Sprintf("%.2f", ss.WarningRatePerMin),
			}
			if err := w.Write(row); err != nil {
				return "", err
			}
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

type jsonSession struct {
	Session           int            `json:"session"`
	StartLine         int            `json:"start_line"`
	EndLine           int            `json:"end_line"`
	StartMs           *int64         `json:"start_ms"`
	EndMs             *int64         `json:"end_ms"`
	DurationMs        int64          `json:"duration_ms"`
	TotalLines        int            `json:"total_lines"`
	ParsedLogs        int            `json:"parsed_logs"`
	LevelCounts       map[string]int `json:"level_counts"`
	ResetCode         string         `json:"reset_code"`
	ResetLabel        string         `json:"reset_label"`
	LargestGapMs      int64          `json:"largest_gap_ms"`
	ErrorRatePerMin   float64        `json:"error_rate_per_min"`
	WarningRatePerMin float64        `json:"warning_rate_per_min"`
}

type jsonEvent struct {
	Type        string `json:"type"`
	Session     int    `json:"session"`
	Line        int    `json:"line"`
	TimestampMs *int64 `json:"timestamp_ms"`
	Tag         string `json:"tag"`
	Detail      string `json:"detail"`
	IP          string `json:"ip,omitempty"`
	HeapBytes   *int64 `json:"heap_bytes,omitempty"`
	Count       int    `json:"count,omitempty"`
}

type jsonFile struct {
	File              string         `json:"file"`
	TotalLines        int            `json:"total_lines"`
	ParsedLogs        int            `json:"parsed_logs"`
	RawLines          int            `json:"raw_lines"`
	EmptyLines        int            `json:"empty_lines"`
	LevelCounts       map[string]int `json:"level_counts"`
	UptimeMs          int64          `json:"uptime_ms"`
	LargestGapMs      int64          `json:"largest_gap_ms"`
	ErrorRatePerMin   float64        `json:"error_rate_per_min"`
	WarningRatePerMin float64        `json:"warning_rate_per_min"`
	Sessions          []jsonSession  `json:"sessions"`
	Events            []jsonEvent    `json:"events"`
}

// RenderJSON renders the summary as a JSON array with one object per
// input file (also in single-file mode, so consumers need one shape).
func RenderJSON(reports []FileReport) (string, error) {
	files := make([]jsonFile, 0, len(reports))
	for _, r := range reports {
		jf := jsonFile{
			File:              r.Name,
			TotalLines:        r.Stats.TotalLines,
			ParsedLogs:        r.Stats.ParsedLogs,
			RawLines:          r.Stats.RawLines,
			EmptyLines:        r.Stats.EmptyLines,
			LevelCounts:       r.Stats.LevelCounts,
			UptimeMs:          r.Stats.UptimeMs,
			LargestGapMs:      r.Stats.LargestGapMs,
			ErrorRatePerMin:   r.Stats.ErrorRatePerMin,
			WarningRatePerMin: r.Stats.WarningRatePerMin,
			Sessions:          []jsonSession{},
			Events:            []jsonEvent{},
		}
		for _, ss := range r.Stats.PerSession {
			js := jsonSession{
				Session:           ss.SessionIndex,
				StartLine:         ss.StartLine,
				EndLine:           ss.EndLine,
				DurationMs:        ss.DurationMs,
				TotalLines:        ss.TotalLines,
				ParsedLogs:        ss.ParsedLogs,
				LevelCounts:       ss.LevelCounts,
				ResetCode:         ss.ResetCode,
				ResetLabel:        ss.ResetLabel,
				LargestGapMs:      ss.LargestGapMs,
				ErrorRatePerMin:   ss.ErrorRatePerMin,
				WarningRatePerMin: ss.WarningRatePerMin,
			}
			if ss.HasTimestamp {
				start, end := ss.StartMs, ss.EndMs
				js.StartMs = &start
				js.EndMs = &end
			}
			jf.Sessions = append(jf.Sessions, js)
		}
		for _, e := range r.Events {
			je := jsonEvent{
				Type:    e.Type,
				Session: e.SessionIndex,
				Line:    e.LineNo,
				Tag:     e.Tag,
				Detail:  e.Detail,
				IP:      e.IP,
				Count:   e.Count,
			}
			if e.HasTimestamp {
				ts := e.TimestampMs
				je.TimestampMs = &ts
			}
			if e.HasHeap {
				h := e.HeapBytes
				je.HeapBytes = &h
			}
			jf.Events = append(jf.Events, je)
		}
		files = append(files, jf)
	}
	out, err := json.MarshalIndent(files, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out) + "\n", nil
}

// RenderMarkdown renders the summary as Markdown: one section per file
// with an overview, a session table, and an event list.
func RenderMarkdown(reports []FileReport) string {
	var b strings.Builder
	b.WriteString("# ESP32 log summary\n\n")
	for _, r := range reports {
		st := r.Stats
		fmt.Fprintf(&b, "## %s\n\n", r.Name)
		fmt.Fprintf(&b, "- Lines: %d (parsed logs: %d, raw: %d, empty: %d)\n",
			st.TotalLines, st.ParsedLogs, st.RawLines, st.EmptyLines)
		fmt.Fprintf(&b, "- Sessions: %d\n", st.Sessions)
		fmt.Fprintf(&b, "- Uptime (sum of session durations): %d ms\n", st.UptimeMs)
		fmt.Fprintf(&b, "- Levels: E=%d W=%d I=%d D=%d V=%d\n",
			st.LevelCounts["E"], st.LevelCounts["W"], st.LevelCounts["I"],
			st.LevelCounts["D"], st.LevelCounts["V"])
		fmt.Fprintf(&b, "- Error rate: %.2f/min, warning rate: %.2f/min\n",
			st.ErrorRatePerMin, st.WarningRatePerMin)
		fmt.Fprintf(&b, "- Largest gap: %d ms\n\n", st.LargestGapMs)

		b.WriteString("| Session | Lines | Duration (ms) | Reset | Logs | E | W | I | D | V |\n")
		b.WriteString("|---|---|---|---|---|---|---|---|---|---|\n")
		for _, ss := range st.PerSession {
			reset := "-"
			if ss.ResetCode != "" {
				reset = ss.ResetCode
				if ss.ResetLabel != "" {
					reset += " (" + ss.ResetLabel + ")"
				}
			}
			fmt.Fprintf(&b, "| %d | %d-%d | %d | %s | %d | %d | %d | %d | %d | %d |\n",
				ss.SessionIndex, ss.StartLine, ss.EndLine, ss.DurationMs, reset,
				ss.ParsedLogs, ss.LevelCounts["E"], ss.LevelCounts["W"],
				ss.LevelCounts["I"], ss.LevelCounts["D"], ss.LevelCounts["V"])
		}
		b.WriteString("\n")

		if len(r.Events) == 0 {
			b.WriteString("No events detected.\n\n")
		} else {
			b.WriteString("Events:\n\n")
			for _, e := range r.Events {
				fmt.Fprintf(&b, "- session %d, line %d: `%s` %s\n",
					e.SessionIndex, e.LineNo, e.Type, e.Detail)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}
