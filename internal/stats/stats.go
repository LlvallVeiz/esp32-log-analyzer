// Package stats computes summary statistics over parsed log entries
// and boot sessions: per-level and per-tag counts, error/warning rates
// per minute, session durations, uptime, and the largest time gap
// between consecutive timestamped lines.
package stats

import (
	"sort"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/session"
)

// TagCount is the number of log lines carrying one tag.
type TagCount struct {
	Tag   string
	Count int
}

// SessionStats summarises one boot session.
type SessionStats struct {
	SessionIndex      int
	StartLine         int
	EndLine           int
	TotalLines        int
	ParsedLogs        int
	LevelCounts       map[string]int
	Errors            int
	Warnings          int
	StartMs           int64
	EndMs             int64
	HasTimestamp      bool
	DurationMs        int64
	LargestGapMs      int64
	LargestGapFromLn  int
	LargestGapToLn    int
	ErrorRatePerMin   float64
	WarningRatePerMin float64
	ResetCode         string
	ResetLabel        string
}

// Stats summarises a whole log file.
type Stats struct {
	TotalLines        int
	ParsedLogs        int
	EmptyLines        int
	RawLines          int
	BootBanners       int
	Resets            int
	Crashes           int
	LevelCounts       map[string]int
	TagCounts         []TagCount
	Sessions          int
	UptimeMs          int64
	LargestGapMs      int64
	LargestGapFromLn  int
	LargestGapToLn    int
	LargestGapSession int
	ErrorRatePerMin   float64
	WarningRatePerMin float64
	PerSession        []SessionStats
}

// Levels lists the ESP-IDF level letters in severity order.
var Levels = []string{"E", "W", "I", "D", "V"}

func newLevelCounts() map[string]int {
	m := make(map[string]int, len(Levels))
	for _, l := range Levels {
		m[l] = 0
	}
	return m
}

// Compute builds file-level statistics from entries and their sessions.
func Compute(entries []parser.Entry, sessions []session.Session) Stats {
	st := Stats{LevelCounts: newLevelCounts()}
	st.TotalLines = len(entries)
	st.Sessions = len(sessions)

	tagCounts := make(map[string]int)
	for _, e := range entries {
		switch e.Kind {
		case parser.KindLog:
			st.ParsedLogs++
			st.LevelCounts[e.Level]++
			tagCounts[e.Tag]++
		case parser.KindEmpty:
			st.EmptyLines++
		case parser.KindRaw:
			st.RawLines++
		case parser.KindBootBanner:
			st.BootBanners++
		case parser.KindReset:
			st.Resets++
		case parser.KindCrash:
			st.Crashes++
		}
	}
	st.TagCounts = sortTagCounts(tagCounts)

	for _, s := range sessions {
		ss := ForSession(s)
		st.PerSession = append(st.PerSession, ss)
		st.UptimeMs += ss.DurationMs
		if ss.LargestGapMs > st.LargestGapMs {
			st.LargestGapMs = ss.LargestGapMs
			st.LargestGapFromLn = ss.LargestGapFromLn
			st.LargestGapToLn = ss.LargestGapToLn
			st.LargestGapSession = ss.SessionIndex
		}
	}

	st.ErrorRatePerMin = RatePerMinute(st.LevelCounts["E"], st.UptimeMs)
	st.WarningRatePerMin = RatePerMinute(st.LevelCounts["W"], st.UptimeMs)
	return st
}

// ForSession builds statistics for one boot session. The largest gap is
// measured between consecutive timestamped lines inside the session;
// gaps across a reboot boundary are meaningless and are ignored.
func ForSession(s session.Session) SessionStats {
	ss := SessionStats{
		SessionIndex: s.Index,
		StartLine:    s.StartLine,
		EndLine:      s.EndLine,
		TotalLines:   len(s.Entries),
		LevelCounts:  newLevelCounts(),
		StartMs:      s.StartMs,
		EndMs:        s.EndMs,
		HasTimestamp: s.HasTimestamp,
		DurationMs:   s.DurationMs,
		ResetCode:    s.ResetCode,
		ResetLabel:   s.ResetLabel,
	}

	var prev *parser.Entry
	for i := range s.Entries {
		e := s.Entries[i]
		if e.Kind == parser.KindLog {
			ss.ParsedLogs++
			ss.LevelCounts[e.Level]++
		}
		if e.HasTimestamp {
			if prev != nil {
				gap := e.TimestampMs - prev.TimestampMs
				if gap > ss.LargestGapMs {
					ss.LargestGapMs = gap
					ss.LargestGapFromLn = prev.LineNo
					ss.LargestGapToLn = e.LineNo
				}
			}
			cur := e
			prev = &cur
		}
	}

	ss.Errors = ss.LevelCounts["E"]
	ss.Warnings = ss.LevelCounts["W"]
	ss.ErrorRatePerMin = RatePerMinute(ss.Errors, ss.DurationMs)
	ss.WarningRatePerMin = RatePerMinute(ss.Warnings, ss.DurationMs)
	return ss
}

// RatePerMinute converts a count over durationMs into a per-minute rate.
// A zero or negative duration yields 0 (the rate is undefined, and 0
// keeps reports free of NaN/Inf).
func RatePerMinute(count int, durationMs int64) float64 {
	if durationMs <= 0 {
		return 0
	}
	return float64(count) / (float64(durationMs) / 60000.0)
}

// TopTags returns the first n tag counts. n <= 0 returns none; n larger
// than the slice returns all of them.
func TopTags(counts []TagCount, n int) []TagCount {
	if n <= 0 {
		return nil
	}
	if n > len(counts) {
		n = len(counts)
	}
	out := make([]TagCount, n)
	copy(out, counts[:n])
	return out
}

func sortTagCounts(m map[string]int) []TagCount {
	out := make([]TagCount, 0, len(m))
	for tag, c := range m {
		out = append(out, TagCount{Tag: tag, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	return out
}
