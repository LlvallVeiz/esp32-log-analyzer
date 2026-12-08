# Examples

All log files in this directory are **synthetic examples** written for
this project. They are not captures from a real device, and the IP
addresses, broker names, and telemetry values in them are illustrative.

| File | Scenario |
|---|---|
| `normal-voltread-mqtt.log` | One healthy boot session: WiFi and MQTT connect, periodic telemetry, one battery warning. |
| `reboot-loop.log` | Four short boot sessions with a repeated sensor error and one crash, followed by a stable recovery session. |
| `wifi-errors.log` | Repeated WiFi connection failures, then recovery. Also contains an empty line, two corrupt lines, and one ANSI-coloured line to exercise the parser. |

The `output/` directory holds outputs produced by running the tool on
these files; see the project README for the exact commands.
