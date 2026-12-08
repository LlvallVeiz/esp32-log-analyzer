package session

import (
	"testing"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
)

func parse(t *testing.T, text string) []parser.Entry {
	t.Helper()
	entries, err := parser.ParseString(text, "test")
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestSplitSingleSession(t *testing.T) {
	sessions := Split(parse(t, "ets x\nrst:0x1 (POWERON_RESET),boot:0x13\nI (10) boot: a\nI (2000) boot: b\n"))
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
	s := sessions[0]
	if s.StartMs != 10 || s.EndMs != 2000 || s.DurationMs != 1990 {
		t.Errorf("start=%d end=%d dur=%d", s.StartMs, s.EndMs, s.DurationMs)
	}
	if s.ResetCode != "0x1" || s.ResetLabel != "POWERON_RESET" {
		t.Errorf("reset=%q/%q", s.ResetCode, s.ResetLabel)
	}
	if s.StartLine != 1 || s.EndLine != 4 {
		t.Errorf("lines %d-%d", s.StartLine, s.EndLine)
	}
}

func TestSplitTimestampReset(t *testing.T) {
	sessions := Split(parse(t, "I (100) a: one\nI (5000) a: two\nI (20) a: rebooted\nI (300) a: three\n"))
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2", len(sessions))
	}
	if sessions[1].StartMs != 20 || sessions[1].EndMs != 300 {
		t.Errorf("session 2 range %d-%d", sessions[1].StartMs, sessions[1].EndMs)
	}
}

func TestSplitBannerAfterLogs(t *testing.T) {
	sessions := Split(parse(t, "I (100) a: one\nets x\nrst:0x3 (SW_RESET),boot:0x13\nI (10) a: again\n"))
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2", len(sessions))
	}
	if sessions[1].ResetCode != "0x3" {
		t.Errorf("session 2 reset = %q", sessions[1].ResetCode)
	}
	if len(sessions[1].Entries) != 3 {
		t.Errorf("session 2 entries = %d, want 3 (banner, reset, log)", len(sessions[1].Entries))
	}
}

func TestSplitBannerAtStartNoExtraSession(t *testing.T) {
	sessions := Split(parse(t, "ets x\nrst:0x1 (POWERON_RESET),boot:0x13\nmode:DIO\nI (5) a: hi\n"))
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
}

func TestSplitEqualTimestamps(t *testing.T) {
	sessions := Split(parse(t, "I (100) a: one\nI (100) a: same ms\nI (101) a: next\n"))
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
}

func TestSplitEmptyInput(t *testing.T) {
	if got := Split(nil); len(got) != 0 {
		t.Errorf("got %d sessions, want 0", len(got))
	}
}

func TestSplitOnlyEmptyLines(t *testing.T) {
	sessions := Split(parse(t, "\n\n"))
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
	if sessions[0].HasTimestamp || sessions[0].DurationMs != 0 {
		t.Errorf("empty session should have no timestamp: %+v", sessions[0])
	}
}

func TestSplitNoTimestampsNoBanner(t *testing.T) {
	sessions := Split(parse(t, "raw one\nraw two\n"))
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
}

func TestIsShort(t *testing.T) {
	short := Split(parse(t, "I (10) a: x\nI (900) a: y\n"))[0]
	if !IsShort(short, 10000) {
		t.Error("890 ms session should be short under 10000 ms")
	}
	long := Split(parse(t, "I (10) a: x\nI (60000) a: y\n"))[0]
	if IsShort(long, 10000) {
		t.Error("59990 ms session should not be short")
	}
	noTs := Split(parse(t, "raw\n"))[0]
	if IsShort(noTs, 10000) {
		t.Error("session without timestamps should not count as short")
	}
}

func TestLogEntries(t *testing.T) {
	s := Split(parse(t, "ets x\nI (1) a: one\nraw\nE (2) a: two\n"))[0]
	logs := s.LogEntries()
	if len(logs) != 2 || logs[0].Level != "I" || logs[1].Level != "E" {
		t.Errorf("unexpected log entries: %+v", logs)
	}
}
