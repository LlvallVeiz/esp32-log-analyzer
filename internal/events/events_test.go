package events

import (
	"testing"

	"github.com/LlvallVeiz/esp32-log-analyzer/internal/parser"
	"github.com/LlvallVeiz/esp32-log-analyzer/internal/session"
)

func detect(t *testing.T, text string, opts Options) []Event {
	t.Helper()
	entries, err := parser.ParseString(text, "test")
	if err != nil {
		t.Fatal(err)
	}
	return Detect(entries, session.Split(entries), opts)
}

func ofType(evs []Event, typ string) []Event {
	var out []Event
	for _, e := range evs {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func TestWiFiEvents(t *testing.T) {
	evs := detect(t, "I (100) wifi: wifi connected to ap\nI (200) wifi: wifi disconnected\n", DefaultOptions())
	if got := ofType(evs, TypeWiFiConnected); len(got) != 1 {
		t.Errorf("wifi_connected = %d, want 1", len(got))
	}
	if got := ofType(evs, TypeWiFiDisconnected); len(got) != 1 {
		t.Errorf("wifi_disconnected = %d, want 1 (disconnect must not also count as connect)", len(got))
	}
}

func TestWiFiIPEvent(t *testing.T) {
	evs := detect(t, "I (100) esp_netif_handlers: sta ip: 192.168.1.50, mask: 255.255.255.0\n", DefaultOptions())
	got := ofType(evs, TypeWiFiIP)
	if len(got) != 1 || got[0].IP != "192.168.1.50" {
		t.Errorf("wifi_ip = %+v", got)
	}
}

func TestWiFiIPRejectsInvalidAddress(t *testing.T) {
	evs := detect(t, "I (100) esp_netif_handlers: sta ip: 999.1.1.1\n", DefaultOptions())
	if got := ofType(evs, TypeWiFiIP); len(got) != 0 {
		t.Errorf("invalid IP should not produce wifi_ip: %+v", got)
	}
}

func TestMQTTEvents(t *testing.T) {
	evs := detect(t, "I (100) mqtt: mqtt connected to broker\nW (200) mqtt: mqtt disconnected\n", DefaultOptions())
	if len(ofType(evs, TypeMQTTConnected)) != 1 || len(ofType(evs, TypeMQTTDisconnected)) != 1 {
		t.Errorf("events: %+v", evs)
	}
}

func TestHeapSamples(t *testing.T) {
	cases := []struct {
		line string
		want int64
	}{
		{"I (1) app: free heap: 210456", 210456},
		{"I (1) app: heap: 12345 bytes", 12345},
		{"I (1) app: free heap 98,765", 98765},
		{"I (1) app: telemetry free heap: 42 ok", 42},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			evs := detect(t, tc.line+"\n", DefaultOptions())
			got := ofType(evs, TypeHeapSample)
			if len(got) != 1 || got[0].HeapBytes != tc.want {
				t.Errorf("heap = %+v, want %d", got, tc.want)
			}
		})
	}
}

func TestHeapNoNumberNoEvent(t *testing.T) {
	evs := detect(t, "I (1) app: free heap unknown\n", DefaultOptions())
	if len(ofType(evs, TypeHeapSample)) != 0 {
		t.Errorf("unexpected heap event: %+v", evs)
	}
}

func TestRepeatedError(t *testing.T) {
	text := "E (1) wifi: failed\nE (2) wifi: failed\nE (3) wifi: failed\nE (4) wifi: other\n"
	evs := detect(t, text, DefaultOptions())
	got := ofType(evs, TypeRepeatedError)
	if len(got) != 1 || got[0].Count != 3 || got[0].LineNo != 1 {
		t.Errorf("repeated = %+v", got)
	}
}

func TestRepeatedErrorBelowThreshold(t *testing.T) {
	evs := detect(t, "E (1) wifi: failed\nE (2) wifi: failed\n", DefaultOptions())
	if len(ofType(evs, TypeRepeatedError)) != 0 {
		t.Errorf("2 repeats should not trigger threshold 3: %+v", evs)
	}
}

func TestRepeatedErrorIgnoresWarnings(t *testing.T) {
	evs := detect(t, "W (1) wifi: slow\nW (2) wifi: slow\nW (3) wifi: slow\n", DefaultOptions())
	if len(ofType(evs, TypeRepeatedError)) != 0 {
		t.Errorf("warnings must not count as repeated errors: %+v", evs)
	}
}

func TestRepeatedErrorCustomThreshold(t *testing.T) {
	opts := DefaultOptions()
	opts.RepeatThreshold = 2
	evs := detect(t, "E (1) wifi: failed\nE (2) wifi: failed\n", opts)
	if len(ofType(evs, TypeRepeatedError)) != 1 {
		t.Errorf("threshold 2 should trigger: %+v", evs)
	}
}

func TestRebootLoop(t *testing.T) {
	text := "I (10) a: boot\nI (900) a: die\nI (10) a: boot\nI (800) a: die\nI (10) a: boot\nI (700) a: die\n"
	evs := detect(t, text, DefaultOptions())
	got := ofType(evs, TypeRebootLoop)
	if len(got) != 1 || got[0].Count != 3 || got[0].SessionIndex != 1 {
		t.Errorf("reboot loop = %+v", got)
	}
}

func TestRebootLoopTwoShortSessionsNoEvent(t *testing.T) {
	text := "I (10) a: boot\nI (900) a: die\nI (10) a: boot\nI (800) a: die\n"
	evs := detect(t, text, DefaultOptions())
	if len(ofType(evs, TypeRebootLoop)) != 0 {
		t.Errorf("2 short sessions should not be a loop: %+v", evs)
	}
}

func TestRebootLoopBrokenByLongSession(t *testing.T) {
	text := "I (10) a: boot\nI (900) a: die\nI (10) a: boot\nI (800) a: die\nI (10) a: boot\nI (60000) a: stable\nI (10) a: boot\nI (700) a: die\n"
	evs := detect(t, text, DefaultOptions())
	if len(ofType(evs, TypeRebootLoop)) != 0 {
		t.Errorf("runs of 2 and 1 short sessions should not be a loop: %+v", evs)
	}
}

func TestCrashEvent(t *testing.T) {
	evs := detect(t, "I (1) a: hi\nGuru Meditation Error: boom\nBacktrace: 0x1:0x2\n", DefaultOptions())
	if got := ofType(evs, TypeCrash); len(got) != 2 {
		t.Errorf("crash events = %d, want 2", len(got))
	}
}

func TestEventsOrderedByLine(t *testing.T) {
	evs := detect(t, "I (300) mqtt: mqtt connected\nI (100) wifi: wifi connected\n", DefaultOptions())
	// Timestamps go backwards, so these are two sessions; ordering is
	// by session then line, i.e. file order.
	if len(evs) != 2 || evs[0].LineNo != 1 || evs[1].LineNo != 2 {
		t.Errorf("order: %+v", evs)
	}
}

func TestDetectEmpty(t *testing.T) {
	if evs := detect(t, "", DefaultOptions()); len(evs) != 0 {
		t.Errorf("got %+v", evs)
	}
}
