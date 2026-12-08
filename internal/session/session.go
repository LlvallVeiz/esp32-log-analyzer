// Package session splits parsed log entries into boot sessions.
//
// A new session starts when:
//   - a boot banner or reset line appears after the current session has
//     already produced timestamped log lines, or
//   - a timestamped log line's timestamp is smaller than the previous
//     timestamped line's timestamp in the current session (the clock
//     restarted, which means the device rebooted).
package session

import "github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"

// Session is one boot session: the entries from one boot until the next.
type Session struct {
	// Index is the 1-based session number within its file.
	Index int
	// Source is the file the session came from.
	Source string
	// Entries are the session's lines in file order.
	Entries []parser.Entry
	// StartLine and EndLine are the 1-based first/last line numbers.
	StartLine int
	EndLine   int
	// StartMs and EndMs are the first/last timestamps in the session.
	StartMs int64
	EndMs   int64
	// HasTimestamp reports whether the session has any timestamped line.
	HasTimestamp bool
	// DurationMs is EndMs-StartMs, or 0 without timestamps.
	DurationMs int64
	// ResetCode and ResetLabel come from the session's first reset
	// line, exactly as written in the log. Both are empty when the
	// session has no reset line.
	ResetCode  string
	ResetLabel string
}

// Split partitions entries into boot sessions in file order.
func Split(entries []parser.Entry) []Session {
	var sessions []Session
	var cur *Session
	var prevTs int64
	hasPrevTs := false
	seenTimestamped := false

	start := func(e parser.Entry) {
		sessions = append(sessions, Session{Index: len(sessions) + 1, Source: e.Source})
		cur = &sessions[len(sessions)-1]
		hasPrevTs = false
		seenTimestamped = false
	}

	for _, e := range entries {
		startNew := false
		switch {
		case cur == nil:
			startNew = true
		case (e.Kind == parser.KindBootBanner || e.Kind == parser.KindReset) && seenTimestamped:
			startNew = true
		case e.HasTimestamp && hasPrevTs && e.TimestampMs < prevTs:
			startNew = true
		}
		if startNew {
			start(e)
		}
		cur.Entries = append(cur.Entries, e)
		if e.HasTimestamp {
			prevTs = e.TimestampMs
			hasPrevTs = true
			seenTimestamped = true
		}
	}

	for i := range sessions {
		finalize(&sessions[i])
	}
	return sessions
}

func finalize(s *Session) {
	if len(s.Entries) == 0 {
		return
	}
	s.StartLine = s.Entries[0].LineNo
	s.EndLine = s.Entries[len(s.Entries)-1].LineNo
	for _, e := range s.Entries {
		if e.HasTimestamp {
			if !s.HasTimestamp {
				s.StartMs = e.TimestampMs
				s.HasTimestamp = true
			}
			s.EndMs = e.TimestampMs
		}
		if s.ResetCode == "" && e.ResetCode != "" {
			s.ResetCode = e.ResetCode
			s.ResetLabel = e.ResetLabel
		}
	}
	if s.HasTimestamp {
		s.DurationMs = s.EndMs - s.StartMs
	}
}

// LogEntries returns the session's standard log lines only.
func (s Session) LogEntries() []parser.Entry {
	var out []parser.Entry
	for _, e := range s.Entries {
		if e.Kind == parser.KindLog {
			out = append(out, e)
		}
	}
	return out
}

// IsShort reports whether the session is shorter than thresholdMs.
// Sessions without timestamps have unknown duration and are not short.
func IsShort(s Session, thresholdMs int64) bool {
	return s.HasTimestamp && s.DurationMs < thresholdMs
}
