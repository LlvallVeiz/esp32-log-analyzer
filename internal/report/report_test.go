package report

import (
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/events"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
)

func build(t *testing.T, name, text string) FileReport {
	t.Helper()
	entries, err := parser.ParseString(text, name)
	if err != nil {
		t.Fatal(err)
	}
	return Build(name, entries, events.DefaultOptions())
}

const sample = "rst:0x1 (POWERON_RESET),boot:0x13\nI (0) boot: start\nI (1000) wifi: wifi connected to ap\nE (2000) wifi: failed\nE (3000) wifi: failed\nE (4000) wifi: failed\n"

func TestRenderAnalyze(t *testing.T) {
	out := RenderAnalyze([]FileReport{build(t, "a.log", sample)}, 5)
	for _, want := range []string{
		"== a.log ==",
		"Lines: 6 (parsed logs: 5",
		"Sessions: 1",
		"Levels: E=3 W=0 I=2 D=0 V=0",
		"wifi: 4",
		"repeated_error=1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("analyze output missing %q\n%s", want, out)
		}
	}
}

func TestRenderAnalyzeNoGap(t *testing.T) {
	out := RenderAnalyze([]FileReport{build(t, "a.log", "raw only\n")}, 5)
	if !strings.Contains(out, "Largest gap: n/a") {
		t.Errorf("expected n/a gap:\n%s", out)
	}
}

func TestRenderSessions(t *testing.T) {
	out := RenderSessions([]FileReport{build(t, "a.log", sample)})
	for _, want := range []string{"Session 1:", "duration_ms=4000", "reset=0x1 (POWERON_RESET)", "E=3"} {
		if !strings.Contains(out, want) {
			t.Errorf("sessions output missing %q\n%s", want, out)
		}
	}
}

func TestRenderEvents(t *testing.T) {
	out := RenderEvents([]FileReport{build(t, "a.log", sample)})
	for _, want := range []string{"wifi_connected", "repeated_error", "count=3"} {
		if !strings.Contains(out, want) {
			t.Errorf("events output missing %q\n%s", want, out)
		}
	}
}

func TestRenderEventsNone(t *testing.T) {
	out := RenderEvents([]FileReport{build(t, "a.log", "I (1) a: quiet\n")})
	if !strings.Contains(out, "No events detected.") {
		t.Errorf("expected no-events message:\n%s", out)
	}
}

func TestRenderCSV(t *testing.T) {
	out, err := RenderCSV([]FileReport{build(t, "a.log", sample), build(t, "b.log", sample)})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want header + 2 session rows", len(rows))
	}
	if rows[0][0] != "file" || rows[0][1] != "session" {
		t.Errorf("header: %v", rows[0])
	}
	if rows[1][0] != "a.log" || rows[2][0] != "b.log" {
		t.Errorf("file column: %q %q", rows[1][0], rows[2][0])
	}
	// errors column index 9
	if rows[1][9] != "3" {
		t.Errorf("errors = %q, want 3", rows[1][9])
	}
}

func TestRenderJSON(t *testing.T) {
	out, err := RenderJSON([]FileReport{build(t, "a.log", sample)})
	if err != nil {
		t.Fatal(err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(decoded) != 1 || decoded[0]["file"] != "a.log" {
		t.Errorf("decoded: %+v", decoded)
	}
	if decoded[0]["parsed_logs"] != float64(5) {
		t.Errorf("parsed_logs = %v", decoded[0]["parsed_logs"])
	}
	sessions, ok := decoded[0]["sessions"].([]any)
	if !ok || len(sessions) != 1 {
		t.Errorf("sessions: %+v", decoded[0]["sessions"])
	}
}

func TestRenderMarkdown(t *testing.T) {
	out := RenderMarkdown([]FileReport{build(t, "a.log", sample)})
	for _, want := range []string{
		"# ESP32 log summary",
		"## a.log",
		"| Session | Lines | Duration (ms) | Reset |",
		"| 1 | 1-6 | 4000 | 0x1 (POWERON_RESET) |",
		"`wifi_connected`",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown missing %q\n%s", want, out)
		}
	}
}

func TestRenderFilter(t *testing.T) {
	r := build(t, "a.log", sample)
	out := RenderFilter([]FilterResult{{Name: "a.log", Entries: r.Entries[:2]}})
	if !strings.Contains(out, "== a.log ==\n") || !strings.Contains(out, "I (0) boot: start") {
		t.Errorf("filter output:\n%s", out)
	}
}

func TestBuildBatchReportsIndependent(t *testing.T) {
	a := build(t, "a.log", "I (1) x: one\n")
	b := build(t, "b.log", "E (1) x: bad\n")
	if a.Stats.LevelCounts["E"] != 0 || b.Stats.LevelCounts["E"] != 1 {
		t.Errorf("reports leaked into each other: a=%+v b=%+v", a.Stats, b.Stats)
	}
}
