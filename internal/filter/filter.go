// Package filter selects log entries by level, tag, and timestamp
// range.
package filter

import (
	"fmt"
	"strings"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
)

// Criteria describes a filter. The zero Criteria matches everything.
type Criteria struct {
	// Levels restricts matches to these level letters (E, W, I, D, V).
	// Empty means any level.
	Levels []string
	// Tag restricts matches to entries whose tag contains this text,
	// case-insensitively. Empty means any tag.
	Tag string
	// SinceMs/UntilMs bound the timestamp range inclusively. They only
	// apply when HasSince/HasUntil are set; entries without a
	// timestamp never match a bounded range.
	SinceMs  int64
	HasSince bool
	UntilMs  int64
	HasUntil bool
}

// Matches reports whether e satisfies the criteria.
func (c Criteria) Matches(e parser.Entry) bool {
	if len(c.Levels) > 0 {
		ok := false
		for _, l := range c.Levels {
			if e.Level == l {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if c.Tag != "" {
		if !strings.Contains(strings.ToLower(e.Tag), strings.ToLower(c.Tag)) {
			return false
		}
	}
	if c.HasSince && (!e.HasTimestamp || e.TimestampMs < c.SinceMs) {
		return false
	}
	if c.HasUntil && (!e.HasTimestamp || e.TimestampMs > c.UntilMs) {
		return false
	}
	return true
}

// Apply returns the entries matching the criteria, in input order.
func Apply(entries []parser.Entry, c Criteria) []parser.Entry {
	var out []parser.Entry
	for _, e := range entries {
		if c.Matches(e) {
			out = append(out, e)
		}
	}
	return out
}

// ParseLevels parses a comma-separated level list such as "E,W".
// An empty string yields no restriction. Letters are case-insensitive
// and duplicates are removed.
func ParseLevels(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(s, ",") {
		l := strings.ToUpper(strings.TrimSpace(part))
		switch l {
		case "E", "W", "I", "D", "V":
		default:
			return nil, fmt.Errorf("invalid level %q (want comma-separated E,W,I,D,V)", part)
		}
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out, nil
}

// FormatEntry renders an entry back to a single log line. Standard log
// lines are reconstructed in ESP-IDF format; other lines use their
// ANSI-stripped raw text.
func FormatEntry(e parser.Entry) string {
	if e.Kind == parser.KindLog {
		return fmt.Sprintf("%s (%d) %s: %s", e.Level, e.TimestampMs, e.Tag, e.Message)
	}
	return e.Raw
}
