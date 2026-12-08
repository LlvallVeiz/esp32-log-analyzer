// Package events detects higher-level events in parsed ESP-IDF logs:
// WiFi and MQTT connection changes, IP assignment, free-heap samples,
// repeated identical errors, reboot loops, and crashes.
//
// Detection is heuristic and text-based: it matches keywords in tags and
// messages (documented per rule in docs/RESEARCH.md). Firmware that
// words its messages differently may need the rules adjusted.
package events

import (
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/session"
)

// Event types.
const (
	TypeWiFiConnected    = "wifi_connected"
	TypeWiFiDisconnected = "wifi_disconnected"
	TypeWiFiIP           = "wifi_ip"
	TypeMQTTConnected    = "mqtt_connected"
	TypeMQTTDisconnected = "mqtt_disconnected"
	TypeHeapSample       = "heap_sample"
	TypeRepeatedError    = "repeated_error"
	TypeRebootLoop       = "reboot_loop"
	TypeCrash            = "crash"
)

// Event is one detected event.
type Event struct {
	Type         string
	Source       string
	SessionIndex int
	LineNo       int
	TimestampMs  int64
	HasTimestamp bool
	Tag          string
	Detail       string
	// IP holds the IPv4 address for wifi_ip events (and for a
	// wifi_connected event whose line also carries an address).
	IP string
	// HeapBytes holds the free-heap value for heap_sample events.
	HeapBytes int64
	HasHeap   bool
	// Count holds the repetition count for repeated_error events and
	// the run length for reboot_loop events.
	Count int
}

// Options tunes event detection.
type Options struct {
	// RepeatThreshold is the minimum number of identical error lines
	// that counts as a repeated error.
	RepeatThreshold int
	// ShortSessionMs is the duration below which a session is "short"
	// for reboot-loop detection.
	ShortSessionMs int64
	// RebootLoopMin is the minimum run of consecutive short sessions
	// that counts as a reboot loop.
	RebootLoopMin int
}

// DefaultOptions returns the default detection options.
func DefaultOptions() Options {
	return Options{RepeatThreshold: 3, ShortSessionMs: 10000, RebootLoopMin: 3}
}

func (o Options) normalized() Options {
	d := DefaultOptions()
	if o.RepeatThreshold <= 0 {
		o.RepeatThreshold = d.RepeatThreshold
	}
	if o.ShortSessionMs <= 0 {
		o.ShortSessionMs = d.ShortSessionMs
	}
	if o.RebootLoopMin <= 0 {
		o.RebootLoopMin = d.RebootLoopMin
	}
	return o
}

var ipv4Re = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)

// Detect finds all events in a file's entries and sessions. Events are
// returned in log order (by session, then line).
func Detect(entries []parser.Entry, sessions []session.Session, opts Options) []Event {
	opts = opts.normalized()
	var out []Event

	for _, s := range sessions {
		for _, e := range s.Entries {
			out = append(out, entryEvents(e, s.Index)...)
		}
	}

	out = append(out, repeatedErrors(sessions, opts.RepeatThreshold)...)
	out = append(out, rebootLoops(sessions, opts)...)

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SessionIndex != out[j].SessionIndex {
			return out[i].SessionIndex < out[j].SessionIndex
		}
		if out[i].LineNo != out[j].LineNo {
			return out[i].LineNo < out[j].LineNo
		}
		return out[i].Type < out[j].Type
	})
	return out
}

// entryEvents applies the per-line rules to one entry.
func entryEvents(e parser.Entry, sessionIndex int) []Event {
	base := Event{
		Source:       e.Source,
		SessionIndex: sessionIndex,
		LineNo:       e.LineNo,
		TimestampMs:  e.TimestampMs,
		HasTimestamp: e.HasTimestamp,
		Tag:          e.Tag,
	}

	if e.Kind == parser.KindCrash {
		ev := base
		ev.Type = TypeCrash
		ev.Detail = e.Message
		return []Event{ev}
	}
	if e.Kind != parser.KindLog {
		return nil
	}

	var out []Event
	lowerMsg := strings.ToLower(e.Message)
	lowerTag := strings.ToLower(e.Tag)
	wifiContext := strings.Contains(lowerTag, "wifi") || strings.Contains(lowerMsg, "wifi")
	mqttContext := strings.Contains(lowerTag, "mqtt") || strings.Contains(lowerMsg, "mqtt")
	ip := extractIPv4(e.Message)

	// "disconnected" contains "connected", so disconnects are checked
	// before connects.
	if wifiContext && (strings.Contains(lowerMsg, "disconnected") || strings.Contains(lowerMsg, "disconnect")) {
		ev := base
		ev.Type = TypeWiFiDisconnected
		ev.Detail = e.Message
		out = append(out, ev)
	} else if wifiContext && strings.Contains(lowerMsg, "connected") {
		ev := base
		ev.Type = TypeWiFiConnected
		ev.Detail = e.Message
		ev.IP = ip
		out = append(out, ev)
	}

	if ip != "" && (strings.Contains(lowerMsg, "ip:") || strings.Contains(lowerMsg, "got ip")) {
		ev := base
		ev.Type = TypeWiFiIP
		ev.Detail = e.Message
		ev.IP = ip
		out = append(out, ev)
	}

	if mqttContext && (strings.Contains(lowerMsg, "disconnected") || strings.Contains(lowerMsg, "disconnect")) {
		ev := base
		ev.Type = TypeMQTTDisconnected
		ev.Detail = e.Message
		out = append(out, ev)
	} else if mqttContext && strings.Contains(lowerMsg, "connected") {
		ev := base
		ev.Type = TypeMQTTConnected
		ev.Detail = e.Message
		out = append(out, ev)
	}

	if heap, ok := extractHeap(e.Message); ok {
		ev := base
		ev.Type = TypeHeapSample
		ev.Detail = e.Message
		ev.HeapBytes = heap
		ev.HasHeap = true
		out = append(out, ev)
	}

	return out
}

// repeatedErrors groups level-E lines by identical tag+message and
// reports each group reaching the threshold once, at its first line.
func repeatedErrors(sessions []session.Session, threshold int) []Event {
	type group struct {
		first   parser.Entry
		session int
		count   int
	}
	groups := make(map[string]*group)
	var order []*group
	for _, s := range sessions {
		for _, e := range s.Entries {
			if e.Kind != parser.KindLog || e.Level != "E" {
				continue
			}
			key := e.Tag + "\x00" + e.Message
			g, ok := groups[key]
			if !ok {
				g = &group{first: e, session: s.Index}
				groups[key] = g
				order = append(order, g)
			}
			g.count++
		}
	}

	var out []Event
	for _, g := range order {
		if g.count >= threshold {
			out = append(out, Event{
				Type:         TypeRepeatedError,
				Source:       g.first.Source,
				SessionIndex: g.session,
				LineNo:       g.first.LineNo,
				TimestampMs:  g.first.TimestampMs,
				HasTimestamp: g.first.HasTimestamp,
				Tag:          g.first.Tag,
				Detail:       g.first.Message,
				Count:        g.count,
			})
		}
	}
	return out
}

// rebootLoops reports each maximal run of at least RebootLoopMin
// consecutive short sessions as one event at the run's first session.
func rebootLoops(sessions []session.Session, opts Options) []Event {
	var out []Event
	runStart := -1
	flush := func(endExclusive int) {
		if runStart < 0 {
			return
		}
		runLen := endExclusive - runStart
		if runLen >= opts.RebootLoopMin {
			first := sessions[runStart]
			out = append(out, Event{
				Type:         TypeRebootLoop,
				Source:       first.Source,
				SessionIndex: first.Index,
				LineNo:       first.StartLine,
				Detail: fmt.Sprintf("%d consecutive short sessions (each < %d ms)",
					runLen, opts.ShortSessionMs),
				Count: runLen,
			})
		}
		runStart = -1
	}
	for i, s := range sessions {
		if session.IsShort(s, opts.ShortSessionMs) {
			if runStart < 0 {
				runStart = i
			}
		} else {
			flush(i)
		}
	}
	flush(len(sessions))
	return out
}

// extractIPv4 returns the first valid dotted-quad IPv4 address in s.
func extractIPv4(s string) string {
	for _, cand := range ipv4Re.FindAllString(s, -1) {
		if ip := net.ParseIP(cand); ip != nil && strings.Count(cand, ".") == 3 {
			return cand
		}
	}
	return ""
}

// extractHeap finds a free-heap value after a "free heap" or "heap:"
// marker in the message. The first integer after the marker (commas
// allowed as thousands separators) is the value in bytes.
func extractHeap(message string) (int64, bool) {
	lower := strings.ToLower(message)
	idx := strings.Index(lower, "free heap")
	after := 0
	if idx >= 0 {
		after = idx + len("free heap")
	} else if idx = strings.Index(lower, "heap:"); idx >= 0 {
		after = idx + len("heap:")
	} else {
		return 0, false
	}

	rest := message[after:]
	start := -1
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c >= '0' && c <= '9' {
			if start < 0 {
				start = i
			}
			continue
		}
		if c == ',' && start >= 0 {
			continue
		}
		if start >= 0 {
			break
		}
	}
	if start < 0 {
		return 0, false
	}
	end := start
	for end < len(rest) && ((rest[end] >= '0' && rest[end] <= '9') || rest[end] == ',') {
		end++
	}
	num := strings.ReplaceAll(rest[start:end], ",", "")
	v, err := strconv.ParseInt(num, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
