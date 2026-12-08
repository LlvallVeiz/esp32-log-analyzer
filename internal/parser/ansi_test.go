package parser

import "testing"

func TestStripANSI(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "hello", "hello"},
		{"colour", "\x1b[0;32mgreen\x1b[0m", "green"},
		{"bold red", "\x1b[1;31mE (1) a: b\x1b[0m", "E (1) a: b"},
		{"osc bel", "\x1b]0;title\x07text", "text"},
		{"osc st", "\x1b]8;;http://x\x1b\\link", "link"},
		{"trailing esc", "abc\x1b", "abc"},
		{"esc char", "\x1bPdata", "data"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := StripANSI(tc.in); got != tc.want {
				t.Errorf("StripANSI(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestContainsANSI(t *testing.T) {
	if !ContainsANSI("\x1b[0m") {
		t.Error("expected true")
	}
	if ContainsANSI("plain") {
		t.Error("expected false")
	}
	if ContainsANSI("") {
		t.Error("expected false for empty")
	}
}
