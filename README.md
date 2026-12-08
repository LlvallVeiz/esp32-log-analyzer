# esp32-log-analyzer

A command-line tool, written in Go using only the standard library,
that analyses ESP-IDF serial logs: it parses log lines, splits them
into boot sessions, computes statistics, detects WiFi/MQTT/heap/reboot
events, and exports session summaries as CSV, JSON, or Markdown.

All example logs in this repository are **synthetic** — they were
written for this project and are not captures from a real device.

## Background

ESP-IDF's logging library prints each log line as
`<level> (<timestamp>) <tag>: <message>`, where the level is one of
E, W, I, D, V and the timestamp is milliseconds since boot [1][2].
Because the timestamp restarts at every boot, a serial capture that
contains several reboots can be split into boot sessions by watching
for boot banners, reset lines, and timestamps that move backwards.
This tool builds its parsing, session, statistics, and event rules on
that documented format; `docs/RESEARCH.md` explains the rules, the
hand verification of the examples, and the limitations in detail.

## Features

- Parser for the ESP-IDF log format that also classifies boot banner
  lines (`ets ...`, ROM loader lines), reset lines (`rst:0x...`),
  crash lines (Guru Meditation, Backtrace), empty lines, and raw or
  corrupt lines. ANSI colour codes are stripped before parsing.
- Boot-session detection from banner/reset lines and backward-moving
  timestamps, with the reset code and label copied from the log line
  itself (no hard-coded reset-reason table).
- Statistics: counts per level, top tags, error/warning rates per
  minute, session durations, uptime, and the largest gap between
  consecutive timestamped lines.
- Event detection: WiFi connect/disconnect and IP assignment, MQTT
  connect/disconnect, free-heap samples (`free heap` / `heap:`
  patterns), repeated identical errors, reboot loops (3+ consecutive
  short sessions), and crashes.
- Subcommands `analyze`, `sessions`, `filter`, `export`, and
  `events`, with batch mode over multiple files.
- Exports of the per-session summary as CSV, JSON, or Markdown.

## Project structure

```
cmd/esp32-log-analyzer/   CLI entry point (subcommands, flags)
internal/parser/          ESP-IDF line parser, ANSI stripping, file reader
internal/session/         Boot-session splitting
internal/stats/           Level/tag counts, rates, gaps, uptime
internal/events/          WiFi/MQTT/heap/repeated-error/reboot-loop detection
internal/filter/          Level/tag/time filtering
internal/report/          Text, CSV, JSON, and Markdown rendering
examples/                 Synthetic example logs and saved outputs
docs/RESEARCH.md          Format notes, heuristics, hand verification
```

## Build and run

Requires Go 1.22 or newer. There are no external dependencies.

```
go build -o esp32-log-analyzer ./cmd/esp32-log-analyzer
./esp32-log-analyzer analyze examples/normal-voltread-mqtt.log
```

Or run without building:

```
go run ./cmd/esp32-log-analyzer analyze examples/normal-voltread-mqtt.log
```

## Usage

```
esp32-log-analyzer analyze  [--top N] <log-file>...
esp32-log-analyzer sessions <log-file>...
esp32-log-analyzer filter   [--level E,W] [--tag wifi] [--since MS] [--until MS] <log-file>...
esp32-log-analyzer export   [--format csv|json|md] [--out FILE] <log-file>...
esp32-log-analyzer events   [--repeat-threshold N] [--short-session-ms MS] <log-file>...
```

Multiple files are processed in batch mode, each with its own summary.
The `filter` time bounds are milliseconds since boot and are
inclusive; `--tag` matches a case-insensitive substring of the tag.

## Example outputs

The outputs below are copied from real runs on the synthetic examples;
the same outputs are saved under `examples/output/`.

### analyze (normal session)

```
$ esp32-log-analyzer analyze examples/normal-voltread-mqtt.log
== examples/normal-voltread-mqtt.log ==
Lines: 22 (parsed logs: 16, raw: 1, empty: 0, boot banners: 4, resets: 1, crashes: 0)
Sessions: 1
Uptime (sum of session durations): 59988 ms (59.988 s)
Levels: E=0 W=1 I=14 D=1 V=0
Error rate: 0.00/min, warning rate: 1.00/min
Largest gap: 15000 ms (lines 20->21, session 1)
Top tags:
  voltread: 8
  mqtt: 2
  wifi: 2
  app_main: 1
  boot: 1
  cpu_start: 1
  esp_netif_handlers: 1
Events: 5 (heap_sample=2, mqtt_connected=1, wifi_connected=1, wifi_ip=1)
```

### sessions (reboot loop)

```
$ esp32-log-analyzer sessions examples/reboot-loop.log
== examples/reboot-loop.log ==
Session 1: lines 1-7, start_ms=15, end_ms=900, duration_ms=885, reset=0x3 (SW_RESET), logs=4, E=1 W=0 I=3 D=0 V=0, error_rate=67.80/min, warning_rate=0.00/min
Session 2: lines 8-14, start_ms=12, end_ms=600, duration_ms=588, reset=0x3 (SW_RESET), logs=3, E=2 W=0 I=1 D=0 V=0, error_rate=204.08/min, warning_rate=0.00/min
Session 3: lines 15-19, start_ms=18, end_ms=750, duration_ms=732, reset=0x3 (SW_RESET), logs=3, E=1 W=0 I=2 D=0 V=0, error_rate=81.97/min, warning_rate=0.00/min
Session 4: lines 20-25, start_ms=14, end_ms=880, duration_ms=866, reset=0x3 (SW_RESET), logs=4, E=2 W=0 I=2 D=0 V=0, error_rate=138.57/min, warning_rate=0.00/min
Session 5: lines 26-32, start_ms=20, end_ms=30000, duration_ms=29980, reset=0x1 (POWERON_RESET), logs=5, E=0 W=0 I=5 D=0 V=0, error_rate=0.00/min, warning_rate=0.00/min
```

Four consecutive short sessions (885, 588, 732, and 866 ms) precede the
stable 29980 ms session, so the batch summary reports one
`reboot_loop` event and one `repeated_error` event (the identical
error `sensor init failed` appears 6 times).

### events (WiFi errors)

```
$ esp32-log-analyzer events examples/wifi-errors.log
== examples/wifi-errors.log ==
[session 1 line 6 ts=1000] wifi_disconnected: wifi disconnected
[session 1 line 7 ts=2000] repeated_error count=4: wifi connection failed
[session 1 line 14 ts=9000] wifi_connected: wifi connected to synthetic-ap
[session 1 line 15 ts=9500] wifi_ip ip=192.168.1.52: sta ip: 192.168.1.52, mask: 255.255.255.0, gw: 192.168.1.1
[session 1 line 16 ts=10000] mqtt_connected: mqtt connected to synthetic broker
[session 1 line 17 ts=20000] mqtt_disconnected: mqtt disconnected
[session 1 line 18 ts=21000] mqtt_connected: mqtt connected to synthetic broker
[session 1 line 19 ts=30000] heap_sample heap=198000: recovered free heap: 198000
```

### filter

```
$ esp32-log-analyzer filter --level E,W --tag wifi examples/wifi-errors.log
== examples/wifi-errors.log ==
W (1000) wifi: wifi disconnected
E (2000) wifi: wifi connection failed
E (4000) wifi: wifi connection failed
E (6000) wifi: wifi connection failed
E (8000) wifi: wifi connection failed
```

### export (CSV)

```
$ esp32-log-analyzer export --format csv examples/normal-voltread-mqtt.log
file,session,start_line,end_line,start_ms,end_ms,duration_ms,total_lines,parsed_logs,errors,warnings,infos,debugs,verboses,reset_code,reset_label,largest_gap_ms,error_rate_per_min,warning_rate_per_min
examples/normal-voltread-mqtt.log,1,1,22,12,60000,59988,22,16,0,1,14,1,0,0x1,POWERON_RESET,15000,0.00,1.00
```

## Verification

The normal example was verified by hand: counting its lines by level
gives I=14 (lines 7-15, 17, 19-22), D=1 (line 16), W=1 (line 18),
E=0, V=0, and the timestamps run from 12 ms to 60000 ms for a duration
of 59988 ms with a largest gap of 15000 ms. The program reports the
same numbers, and an independent `grep -c` count per level letter
agrees (E=0, W=1, I=14, D=1, V=0). The full hand count is in
`docs/RESEARCH.md`.

Run the test suite with:

```
go test ./...
go vet ./...
```

At the time of writing, `go test -v ./...` reports 132 PASS results
across 77 test functions (including subtests) with 0 failures, and
`go vet ./...` is clean. The tool was built and tested with Go 1.22.12
using only the standard library.

## Design decisions

- **Stdlib only.** Parsing, CSV/JSON rendering, and the CLI use only
  the Go standard library, so the binary builds anywhere Go runs.
- **Classify, don't drop.** Non-standard lines get explicit kinds
  (boot banner, reset, crash, empty, raw) instead of being silently
  skipped, so line accounting always adds up.
- **Reset labels come from the log.** The parser copies the reset
  code and its parenthetical label from the `rst:0x...` line itself
  and never invents a label from a hard-coded table.
- **Disconnects before connects.** Event rules check "disconnected"
  before "connected" because the former contains the latter as a
  substring.
- **Rates over uptime.** Error/warning rates divide by summed session
  duration, and a zero duration yields 0 instead of NaN/Inf.
- **One JSON shape.** JSON export is always an array of per-file
  objects, including in single-file mode.

## Limitations and future work

- Any backward timestamp movement starts a new session; captures with
  multi-core timestamp jitter may be over-split.
- Event detection is keyword-based (rules in `docs/RESEARCH.md`) and
  IPv4-only; differently worded firmware messages may be missed.
- Heap values are read only from `free heap` / `heap:` patterns.
- Possible future work: configurable event rules, IPv6 extraction, and
  a tolerant mode that ignores small backward timestamp jitter.

## References

1. ESP-IDF Programming Guide, Logging library (v5.5):
   https://docs.espressif.com/projects/esp-idf/en/v5.5/esp32c5/api-reference/system/log.html
2. ESP-IDF Programming Guide, Logging library (v5.2):
   https://docs.espressif.com/projects/esp-idf/en/v5.2/esp32c6/api-reference/system/log.html

## License

MIT. See `LICENSE`.
