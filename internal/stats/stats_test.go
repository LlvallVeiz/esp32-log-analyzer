package stats

import (
	"math"
	"testing"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/session"
)

func compute(t *testing.T, text string) Stats {
	t.Helper()
	entries, err := parser.ParseString(text, "test")
	if err != nil {
		t.Fatal(err)
	}
	return Compute(entries, session.Split(entries))
}

func TestComputeLevelCounts(t *testing.T) {
	st := compute(t, "I (1) a: one\nI (2) a: two\nE (3) b: bad\nW (4) b: warn\nD (5) a: dbg\nV (6) a: verb\n")
	want := map[string]int{"E": 1, "W": 1, "I": 2, "D": 1, "V": 1}
	for l, w := range want {
		if st.LevelCounts[l] != w {
			t.Errorf("level %s = %d, want %d", l, st.LevelCounts[l], w)
		}
	}
	if st.ParsedLogs != 6 || st.TotalLines != 6 {
		t.Errorf("parsed=%d total=%d", st.ParsedLogs, st.TotalLines)
	}
}

func TestComputeLineKinds(t *testing.T) {
	st := compute(t, "ets x\nrst:0x1 (POWERON_RESET),boot:0x13\n\nraw line\nGuru Meditation Error: boom\nI (1) a: hi\n")
	if st.BootBanners != 1 || st.Resets != 1 || st.EmptyLines != 1 || st.RawLines != 1 || st.Crashes != 1 {
		t.Errorf("kinds: %+v", st)
	}
}

func TestTagCountsSorted(t *testing.T) {
	st := compute(t, "I (1) beta: x\nI (2) alpha: x\nI (3) beta: x\nI (4) alpha: x\nI (5) gamma: x\n")
	want := []TagCount{{"alpha", 2}, {"beta", 2}, {"gamma", 1}}
	if len(st.TagCounts) != len(want) {
		t.Fatalf("got %+v", st.TagCounts)
	}
	for i, w := range want {
		if st.TagCounts[i] != w {
			t.Errorf("tag[%d] = %+v, want %+v (count desc, tag asc on tie)", i, st.TagCounts[i], w)
		}
	}
}

func TestTopTags(t *testing.T) {
	counts := []TagCount{{"a", 5}, {"b", 3}, {"c", 1}}
	cases := []struct {
		n    int
		want int
	}{
		{2, 2}, {10, 3}, {1, 1}, {0, 0}, {-1, 0},
	}
	for _, tc := range cases {
		if got := TopTags(counts, tc.n); len(got) != tc.want {
			t.Errorf("TopTags(n=%d) len = %d, want %d", tc.n, len(got), tc.want)
		}
	}
}

func TestLargestGap(t *testing.T) {
	st := compute(t, "I (0) a: one\nI (1000) a: two\nI (11000) a: three\nI (12000) a: four\n")
	if st.LargestGapMs != 10000 || st.LargestGapFromLn != 2 || st.LargestGapToLn != 3 {
		t.Errorf("gap=%d lines %d->%d", st.LargestGapMs, st.LargestGapFromLn, st.LargestGapToLn)
	}
}

func TestLargestGapIgnoresRebootBoundary(t *testing.T) {
	// Session 1 ends at 5000, session 2 restarts at 10: the boundary
	// must not produce a negative or cross-session gap.
	st := compute(t, "I (0) a: one\nI (5000) a: two\nI (10) a: reboot\nI (4000) a: three\n")
	if st.LargestGapMs != 5000 {
		t.Errorf("gap = %d, want 5000 (session 1)", st.LargestGapMs)
	}
	if st.LargestGapSession != 1 {
		t.Errorf("gap session = %d, want 1", st.LargestGapSession)
	}
}

func TestUptimeSumsSessions(t *testing.T) {
	st := compute(t, "I (0) a: one\nI (60000) a: two\nI (0) a: reboot\nI (30000) a: three\n")
	if st.UptimeMs != 90000 {
		t.Errorf("uptime = %d, want 90000", st.UptimeMs)
	}
	if st.Sessions != 2 {
		t.Errorf("sessions = %d, want 2", st.Sessions)
	}
}

func TestRatePerMinute(t *testing.T) {
	cases := []struct {
		count int
		dur   int64
		want  float64
	}{
		{6, 60000, 6},
		{3, 30000, 6},
		{1, 120000, 0.5},
		{5, 0, 0},
		{5, -10, 0},
		{0, 60000, 0},
	}
	for _, tc := range cases {
		if got := RatePerMinute(tc.count, tc.dur); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("RatePerMinute(%d,%d) = %v, want %v", tc.count, tc.dur, got, tc.want)
		}
	}
}

func TestErrorRateFromStats(t *testing.T) {
	st := compute(t, "I (0) a: start\nE (30000) a: bad\nE (60000) a: bad again\n")
	if math.Abs(st.ErrorRatePerMin-2) > 1e-9 {
		t.Errorf("error rate = %v, want 2/min", st.ErrorRatePerMin)
	}
	if st.WarningRatePerMin != 0 {
		t.Errorf("warning rate = %v, want 0", st.WarningRatePerMin)
	}
}

func TestPerSessionStats(t *testing.T) {
	st := compute(t, "rst:0x1 (POWERON_RESET),boot:0x13\nI (0) a: one\nE (1000) a: bad\nI (10) a: reboot\nW (2000) a: warn\n")
	if len(st.PerSession) != 2 {
		t.Fatalf("sessions = %d", len(st.PerSession))
	}
	s1 := st.PerSession[0]
	if s1.Errors != 1 || s1.DurationMs != 1000 || s1.ResetCode != "0x1" {
		t.Errorf("session 1: %+v", s1)
	}
	s2 := st.PerSession[1]
	if s2.Warnings != 1 || s2.DurationMs != 1990 {
		t.Errorf("session 2: %+v", s2)
	}
}

func TestComputeEmpty(t *testing.T) {
	st := compute(t, "")
	if st.TotalLines != 0 || st.Sessions != 0 || st.LargestGapFromLn != 0 {
		t.Errorf("empty stats: %+v", st)
	}
	for _, l := range Levels {
		if st.LevelCounts[l] != 0 {
			t.Errorf("level %s = %d", l, st.LevelCounts[l])
		}
	}
}
