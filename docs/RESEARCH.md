# Research notes: esp32-log-analyzer

## Log format

ESP-IDF's logging library prints each log line in the format

```
<level> (<timestamp>) <tag>: <message>
```

The level is a single letter: `E` (error), `W` (warning), `I` (info),
`D` (debug), or `V` (verbose). The timestamp is the time in
milliseconds since boot, and the tag identifies the component that
emitted the message [1][2].

The parser in `internal/parser` implements exactly this format with a
regular expression over the ANSI-stripped line. Lines that do not match
are not discarded; they are classified so that statistics stay honest:

- **Empty** lines (blank or whitespace only).
- **Boot banner** lines: lines starting with `ets ` or `ESP-ROM:`, plus
  the ROM loader lines that accompany them in serial captures
  (`mode:`, `load:`, `entry `, `configsip:`, `SPIWP:`). This prefix
  list is a parser heuristic, not an official catalogue.
- **Reset** lines: lines carrying an `rst:0x...` token.
- **Crash** lines: lines containing `Guru Meditation` or `Backtrace:`,
  plus abort/panic notices. Also a heuristic.
- **Raw** lines: everything else, including truncated lines such as
  `I (12` and corrupt lines such as `I (notanumber) wifi: ...`.

ANSI colour sequences are stripped before matching, because serial
monitors that capture coloured output embed escape sequences around
otherwise standard lines. The `wifi-errors.log` example contains one
such line; the parser still classifies it as a normal info line and
records that ANSI codes were present.

## Boot sessions

The timestamp counts milliseconds since boot, so it restarts near zero
after every reset. The session splitter (`internal/session`) therefore
starts a new session when:

1. a boot banner or reset line appears after the current session has
   already produced timestamped log lines, or
2. a timestamped line's timestamp is smaller than the previous
   timestamped line's timestamp in the current session.

Session duration is last timestamp minus first timestamp. File uptime
is the sum of session durations. Error and warning rates are counts
divided by duration in minutes; a zero duration yields a rate of 0
rather than NaN or infinity. The largest gap is measured only between
consecutive timestamped lines inside one session, because a gap across
a reboot boundary has no meaning.

## Reset codes: what this tool does and does not claim

Reset lines in the synthetic examples look like
`rst:0x1 (POWERON_RESET),boot:0x13 (SPI_FAST_FLASH_BOOT)` and
`rst:0x3 (SW_RESET),boot:0x13 (SPI_FAST_FLASH_BOOT)`. The parser
extracts two things from such a line: the hexadecimal code (`0x1`,
`0x3`) and the parenthetical label written in the line itself
(`POWERON_RESET`, `SW_RESET`). When a line carries a code without a
label (the unit tests cover `rst:0xc,boot:0x13`), the label is left
empty.

This project deliberately does **not** hard-code a reset-reason table.
The only codes mentioned anywhere in the code, examples, and docs are
the ones appearing in the project's own synthetic examples and test
fixtures, and every label shown in output is copied from the log line
being analysed. Treat the extraction as a parser heuristic for the
`rst:0x...` token format, not as a complete or official reset-reason
reference.

## Event detection heuristics

Events (`internal/events`) are detected by documented text rules over
the tag and message, matched case-insensitively:

- **wifi_connected / wifi_disconnected**: the tag or message mentions
  `wifi` and the message contains `connected` / `disconnected` (or
  `disconnect`). Disconnects are checked first because the word
  "disconnected" contains "connected".
- **wifi_ip**: the message contains `ip:` or `got ip` and a valid
  dotted-quad IPv4 address. Invalid addresses such as `999.1.1.1` are
  rejected by parsing.
- **mqtt_connected / mqtt_disconnected**: same pattern with `mqtt`.
- **heap_sample**: the message contains `free heap` or `heap:`; the
  first integer after the marker (commas allowed) is taken as bytes.
- **repeated_error**: level-E lines grouped by identical tag and
  message; a group reaching the threshold (default 3) produces one
  event at its first line.
- **reboot_loop**: a run of at least 3 consecutive sessions each
  shorter than 10000 ms (both numbers configurable) produces one
  event. Sessions without timestamps never count as short.
- **crash**: one event per crash-classified line.

These rules are heuristics. Firmware that words its messages
differently (for example, logging heap usage without the words
"free heap" or "heap:") will not trigger the corresponding events;
the rules above state exactly what is matched so users can judge
coverage for their own firmware.

## Hand verification

The normal example (`examples/normal-voltread-mqtt.log`, 22 lines) was
counted by hand, line by line:

- Info (`I`) lines: 7, 8, 9, 10, 11, 12, 13, 14, 15, 17, 19, 20, 21, 22
  → 14 lines.
- Debug (`D`) lines: 16 → 1 line.
- Warning (`W`) lines: 18 → 1 line.
- Error (`E`) and Verbose (`V`) lines: none → 0.
- Non-log lines: line 1 is the synthetic-example header (raw), lines
  2, 4, 5, 6 are boot banner lines, line 3 is the reset line.

So the file should report 16 parsed logs with levels E=0 W=1 I=14 D=1
V=0. The first timestamp is 12 ms and the last is 60000 ms, giving a
session duration of 59988 ms. The consecutive timestamp gaps are
33, 75, 90, 270, 170, 250, 300, 3800, 100, 4900, 5000, 5000, 10000,
15000, 15000 ms, so the largest gap is 15000 ms between lines 20 and
21. One warning over 59988 ms is 1.00 warnings per minute.

The program's output for this file (saved in
`examples/output/analyze-normal.txt`) reports exactly these numbers:
16 parsed logs, E=0 W=1 I=14 D=1 V=0, uptime 59988 ms, largest gap
15000 ms (lines 20->21), warning rate 1.00/min. As a second check,
counting lines starting with each level letter using `grep -c` gives
E=0, W=1, I=14, D=1, V=0, in agreement with both the hand count and
the program.

The reboot-loop example was also checked by hand: its five sessions
have durations 885, 588, 732, 866, and 29980 ms (for example session 1
runs from 15 ms to 900 ms). The first four are each under 10000 ms, so
exactly one reboot-loop event with count 4 is expected, and the
identical error `sensor init failed` appears 6 times across those
sessions. The saved outputs in `examples/output/` show both results.

## Limitations

- Any backward timestamp movement splits a session, by design. If a
  capture interleaves lines from multiple cores with small timestamp
  jitter, the splitter may over-split; the rule follows the documented
  "milliseconds since boot" semantics, under which a smaller timestamp
  means a new boot.
- Event detection is keyword-based (see the rules above) and IPv4
  only; IPv6 addresses are not extracted.
- Heap values are only read from the `free heap` / `heap:` patterns.
- The tag is taken up to the first colon, matching the documented
  format; tags containing a colon cannot be represented.
- Lines longer than 1 MiB make the reader return an error instead of
  silently truncating.

## References

1. ESP-IDF Programming Guide, Logging library (v5.5):
   https://docs.espressif.com/projects/esp-idf/en/v5.5/esp32c5/api-reference/system/log.html
2. ESP-IDF Programming Guide, Logging library (v5.2):
   https://docs.espressif.com/projects/esp-idf/en/v5.2/esp32c6/api-reference/system/log.html
