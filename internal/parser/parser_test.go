package parser

import "testing"

func TestParseLineStandardLevels(t *testing.T) {
	cases := []struct {
		line    string
		level   string
		ts      int64
		tag     string
		message string
	}{
		{"E (100) wifi: connection failed", "E", 100, "wifi", "connection failed"},
		{"W (200) sensor: value out of range", "W", 200, "sensor", "value out of range"},
		{"I (300) app_main: starting", "I", 300, "app_main", "starting"},
		{"D (400) adc: raw=512", "D", 400, "adc", "raw=512"},
		{"V (500) adc: verbose detail", "V", 500, "adc", "verbose detail"},
		{"I (0) boot: first line", "I", 0, "boot", "first line"},
		{"I (123456) mqtt: publish ok topic=a/b", "I", 123456, "mqtt", "publish ok topic=a/b"},
		{"I (42) tag: message: with colon", "I", 42, "tag", "message: with colon"},
		{"I (42) tag:", "I", 42, "tag", ""},
		{"I (42)  spaced_tag:  double space", "I", 42, "spaced_tag", " double space"},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			e := ParseLine(tc.line, 7)
			if e.Kind != KindLog {
				t.Fatalf("kind = %q, want log", e.Kind)
			}
			if e.Level != tc.level || e.TimestampMs != tc.ts || e.Tag != tc.tag || e.Message != tc.message {
				t.Errorf("got level=%q ts=%d tag=%q msg=%q", e.Level, e.TimestampMs, e.Tag, e.Message)
			}
			if !e.HasTimestamp || e.LineNo != 7 {
				t.Errorf("HasTimestamp=%v LineNo=%d", e.HasTimestamp, e.LineNo)
			}
		})
	}
}

func TestParseLineNonStandard(t *testing.T) {
	cases := []struct {
		line string
		kind Kind
	}{
		{"", KindEmpty},
		{"   ", KindEmpty},
		{"\t", KindEmpty},
		{"ets Jul 29 2019 12:21:46", KindBootBanner},
		{"ESP-ROM:esp32s3-20210327", KindBootBanner},
		{"mode:DIO, clock div:1", KindBootBanner},
		{"load:0x3fff0030,len:1184", KindBootBanner},
		{"entry 0x400805f0", KindBootBanner},
		{"rst:0x1 (POWERON_RESET),boot:0x13 (SPI_FAST_FLASH_BOOT)", KindReset},
		{"rst:0x3 (SW_RESET),boot:0x13", KindReset},
		{"rst:0xc,boot:0x13", KindReset},
		{"Guru Meditation Error: Core  0 panic'ed (LoadProhibited). Exception was unhandled.", KindCrash},
		{"Backtrace: 0x400d1234:0x3ffb5678", KindCrash},
		{"abort() was called at PC 0x400d1234 on core 0", KindCrash},
		{"I (12", KindRaw},
		{"I (abc) wifi: broken timestamp", KindRaw},
		{"X (100) wifi: bad level", KindRaw},
		{"i (100) wifi: lowercase level", KindRaw},
		{"hello world", KindRaw},
		{"# SYNTHETIC EXAMPLE header", KindRaw},
		{"I (100) no colon here", KindRaw},
		{"(100) wifi: missing level", KindRaw},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			e := ParseLine(tc.line, 1)
			if e.Kind != tc.kind {
				t.Errorf("kind = %q, want %q", e.Kind, tc.kind)
			}
			if tc.kind != KindLog && e.HasTimestamp {
				t.Errorf("non-log line should not have a timestamp")
			}
		})
	}
}

func TestParseLineResetFields(t *testing.T) {
	cases := []struct {
		line  string
		code  string
		label string
	}{
		{"rst:0x1 (POWERON_RESET),boot:0x13 (SPI_FAST_FLASH_BOOT)", "0x1", "POWERON_RESET"},
		{"rst:0x3 (SW_RESET),boot:0x13", "0x3", "SW_RESET"},
		{"rst:0xc,boot:0x13", "0xc", ""},
		{"rst:0x10 (RTCWDT_RTC_RESET),boot:0x13", "0x10", "RTCWDT_RTC_RESET"},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			e := ParseLine(tc.line, 1)
			if e.ResetCode != tc.code || e.ResetLabel != tc.label {
				t.Errorf("code=%q label=%q, want %q/%q", e.ResetCode, e.ResetLabel, tc.code, tc.label)
			}
		})
	}
}

func TestParseLineANSI(t *testing.T) {
	e := ParseLine("\x1b[0;32mI (900) wifi: connected\x1b[0m", 3)
	if e.Kind != KindLog || e.Level != "I" || e.Tag != "wifi" || e.Message != "connected" {
		t.Errorf("unexpected entry: %+v", e)
	}
	if !e.HadANSI {
		t.Error("HadANSI should be true")
	}
	e2 := ParseLine("I (900) wifi: connected", 3)
	if e2.HadANSI {
		t.Error("HadANSI should be false for a plain line")
	}
}

func TestParseLineCRLF(t *testing.T) {
	e := ParseLine("I (10) boot: hi\r\n", 1)
	if e.Kind != KindLog || e.Message != "hi" {
		t.Errorf("unexpected entry: %+v", e)
	}
}

func TestLevelName(t *testing.T) {
	cases := map[string]string{
		"E": "Error", "W": "Warning", "I": "Info", "D": "Debug", "V": "Verbose", "X": "Unknown", "": "Unknown",
	}
	for level, want := range cases {
		if got := LevelName(level); got != want {
			t.Errorf("LevelName(%q) = %q, want %q", level, got, want)
		}
	}
}

func TestParseString(t *testing.T) {
	entries, err := ParseString("I (1) a: one\n\nE (2) b: two\n", "mem")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3", len(entries))
	}
	if entries[0].Source != "mem" || entries[0].LineNo != 1 || entries[2].LineNo != 3 {
		t.Errorf("bad source/line numbers: %+v", entries)
	}
	if entries[1].Kind != KindEmpty {
		t.Errorf("middle entry kind = %q, want empty", entries[1].Kind)
	}
}

func TestParseStringNoTrailingNewline(t *testing.T) {
	entries, err := ParseString("I (1) a: one", "mem")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Message != "one" {
		t.Errorf("unexpected: %+v", entries)
	}
}
