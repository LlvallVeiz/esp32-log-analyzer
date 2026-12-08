package filter

import (
	"testing"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
)

func entries(t *testing.T) []parser.Entry {
	t.Helper()
	es, err := parser.ParseString(
		"I (100) wifi: connected\nE (200) wifi: failed\nW (300) mqtt: slow\nI (400) mqtt: ok\nraw line\n", "test")
	if err != nil {
		t.Fatal(err)
	}
	return es
}

func TestApplyByLevel(t *testing.T) {
	got := Apply(entries(t), Criteria{Levels: []string{"E", "W"}})
	if len(got) != 2 || got[0].Level != "E" || got[1].Level != "W" {
		t.Errorf("got %+v", got)
	}
}

func TestApplyByTagSubstringCaseInsensitive(t *testing.T) {
	got := Apply(entries(t), Criteria{Tag: "WIF"})
	if len(got) != 2 {
		t.Errorf("got %d entries, want 2 wifi lines", len(got))
	}
}

func TestApplySinceUntilInclusive(t *testing.T) {
	got := Apply(entries(t), Criteria{SinceMs: 200, HasSince: true, UntilMs: 300, HasUntil: true})
	if len(got) != 2 || got[0].TimestampMs != 200 || got[1].TimestampMs != 300 {
		t.Errorf("got %+v", got)
	}
}

func TestApplyTimeRangeExcludesUntimestamped(t *testing.T) {
	got := Apply(entries(t), Criteria{SinceMs: 0, HasSince: true})
	if len(got) != 4 {
		t.Errorf("got %d, want 4 (raw line excluded)", len(got))
	}
}

func TestApplyCombined(t *testing.T) {
	got := Apply(entries(t), Criteria{Levels: []string{"I"}, Tag: "mqtt", SinceMs: 350, HasSince: true})
	if len(got) != 1 || got[0].Message != "ok" {
		t.Errorf("got %+v", got)
	}
}

func TestApplyEmptyCriteriaMatchesAll(t *testing.T) {
	if got := Apply(entries(t), Criteria{}); len(got) != 5 {
		t.Errorf("got %d, want 5", len(got))
	}
}

func TestParseLevels(t *testing.T) {
	cases := []struct {
		in      string
		want    []string
		wantErr bool
	}{
		{"", nil, false},
		{"E,W", []string{"E", "W"}, false},
		{"e, w ,i", []string{"E", "W", "I"}, false},
		{"E,E,W", []string{"E", "W"}, false},
		{"X", nil, true},
		{"E,ERROR", nil, true},
		{"E,,W", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseLevels(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Errorf("expected error for %q", tc.in)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestFormatEntry(t *testing.T) {
	es := entries(t)
	if got := FormatEntry(es[0]); got != "I (100) wifi: connected" {
		t.Errorf("got %q", got)
	}
	if got := FormatEntry(es[4]); got != "raw line" {
		t.Errorf("raw format = %q", got)
	}
}
