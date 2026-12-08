# ESP32 log summary

## examples/normal-voltread-mqtt.log

- Lines: 22 (parsed logs: 16, raw: 1, empty: 0)
- Sessions: 1
- Uptime (sum of session durations): 59988 ms
- Levels: E=0 W=1 I=14 D=1 V=0
- Error rate: 0.00/min, warning rate: 1.00/min
- Largest gap: 15000 ms

| Session | Lines | Duration (ms) | Reset | Logs | E | W | I | D | V |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 1-22 | 59988 | 0x1 (POWERON_RESET) | 16 | 0 | 1 | 14 | 1 | 0 |

Events:

- session 1, line 11: `wifi_connected` wifi connected to synthetic-ap
- session 1, line 12: `wifi_ip` sta ip: 192.168.1.50, mask: 255.255.255.0, gw: 192.168.1.1
- session 1, line 13: `mqtt_connected` mqtt connected to synthetic broker
- session 1, line 14: `heap_sample` step count=0 free heap: 210456
- session 1, line 19: `heap_sample` telemetry steps=12 voltage=3.80 free heap: 209800

