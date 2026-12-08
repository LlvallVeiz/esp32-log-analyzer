package parser

import (
	"regexp"
	"strconv"
	"strings"
)

// Kind classifies a parsed log line.
type Kind string

const (
	// KindLog is a standard ESP-IDF log line: <level> (<ms>) <tag>: <msg>.
	KindLog Kind = "log"
	// KindBootBanner is a ROM/boot banner line (for example "ets ...").
	KindBootBanner Kind = "boot_banner"
	// KindReset is a reset line carrying an "rst:0x..." code.
	KindReset Kind = "reset"
	// KindCrash is a crash line such as a Guru Meditation or Backtrace line.
	KindCrash Kind = "crash"
	// KindEmpty is an empty or whitespace-only line.
	KindEmpty Kind = "empty"
	// KindRaw is any other non-standard line, including truncated or
	// corrupt lines that do not match the standard format.
	KindRaw Kind = "raw"
)

// Entry is one parsed log line.
type Entry struct {
	// LineNo is the 1-based line number within its source file.
	LineNo int
	// Source is the name of the file the line came from.
	Source string
	// Raw is the line with ANSI escape sequences removed.
	Raw string
	// HadANSI reports whether the original line contained ANSI codes.
	HadANSI bool
	// Kind is the classification of the line.
	Kind Kind
	// Level is one of "E", "W", "I", "D", "V" for KindLog entries.
	Level string
	// TimestampMs is the millisecond timestamp since boot (KindLog only).
	TimestampMs int64
	// HasTimestamp reports whether TimestampMs is valid.
	HasTimestamp bool
	// Tag is the log tag (KindLog only).
	Tag string
	// Message is the message text. For non-log lines it holds the
	// trimmed line text.
	Message string
	// ResetCode is the hexadecimal code from an "rst:0x..." token,
	// exactly as written in the log (KindReset only).
	ResetCode string
	// ResetLabel is the parenthetical label written after the reset
	// code in the log line itself, for example "POWERON_RESET" in
	// "rst:0x1 (POWERON_RESET)". It is empty when the log line carries
	// no label. The parser does not invent labels: see
	// docs/RESEARCH.md for why no reset-reason table is hard-coded.
	ResetLabel string
}

var (
	logRe   = regexp.MustCompile(`^([EWIDV])\s+\((\d+)\)\s+([^:]+):\s?(.*)$`)
	resetRe = regexp.MustCompile(`rst:(0x[0-9a-fA-F]+)(?:\s*\(([^)]+)\))?`)
)

// LevelName returns the long name of a log level letter.
func LevelName(level string) string {
	switch level {
	case "E":
		return "Error"
	case "W":
		return "Warning"
	case "I":
		return "Info"
	case "D":
		return "Debug"
	case "V":
		return "Verbose"
	default:
		return "Unknown"
	}
}

// ParseLine parses a single line without source information.
func ParseLine(line string, lineNo int) Entry {
	return ParseLineFrom(line, lineNo, "")
}

// ParseLineFrom parses a single line from the named source.
//
// Classification order: empty lines, crash lines, reset lines, boot
// banner lines, standard log lines, and finally raw lines. ANSI escape
// sequences are stripped before matching.
func ParseLineFrom(line string, lineNo int, source string) Entry {
	hadANSI := ContainsANSI(line)
	clean := StripANSI(line)
	clean = strings.TrimRight(clean, "\r\n")
	trimmed := strings.TrimSpace(clean)

	e := Entry{
		LineNo:  lineNo,
		Source:  source,
		Raw:     clean,
		HadANSI: hadANSI,
	}

	if trimmed == "" {
		e.Kind = KindEmpty
		return e
	}

	if isCrashLine(trimmed) {
		e.Kind = KindCrash
		e.Message = trimmed
		return e
	}

	if m := resetRe.FindStringSubmatch(trimmed); m != nil {
		e.Kind = KindReset
		e.ResetCode = m[1]
		e.ResetLabel = strings.TrimSpace(m[2])
		e.Message = trimmed
		return e
	}

	if isBootBanner(trimmed) {
		e.Kind = KindBootBanner
		e.Message = trimmed
		return e
	}

	if m := logRe.FindStringSubmatch(trimmed); m != nil {
		ts, err := strconv.ParseInt(m[2], 10, 64)
		tag := strings.TrimSpace(m[3])
		if err == nil && tag != "" {
			e.Kind = KindLog
			e.Level = m[1]
			e.TimestampMs = ts
			e.HasTimestamp = true
			e.Tag = tag
			e.Message = m[4]
			return e
		}
	}

	e.Kind = KindRaw
	e.Message = trimmed
	return e
}

// isCrashLine reports whether a line looks like a crash report. This is a
// parser heuristic covering the Guru Meditation header, Backtrace lines,
// and abort/panic notices; it is not an exhaustive crash catalogue.
func isCrashLine(trimmed string) bool {
	lower := strings.ToLower(trimmed)
	return strings.Contains(trimmed, "Guru Meditation") ||
		strings.Contains(trimmed, "Backtrace:") ||
		strings.Contains(lower, "abort() was called") ||
		strings.Contains(lower, "panic'ed")
}

// bootBannerPrefixes lists line prefixes treated as ROM boot banner
// lines. The "ets " and "ESP-ROM:" prefixes are the boot banner proper;
// the remaining prefixes are the ROM loader lines that accompany it in
// serial captures. This is a parser heuristic, not an official list.
var bootBannerPrefixes = []string{
	"ets ",
	"ESP-ROM:",
	"mode:",
	"load:",
	"entry ",
	"configsip:",
	"SPIWP:",
}

func isBootBanner(trimmed string) bool {
	for _, p := range bootBannerPrefixes {
		if strings.HasPrefix(trimmed, p) {
			return true
		}
	}
	return false
}
