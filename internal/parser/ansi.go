// Package parser parses ESP-IDF serial log lines.
//
// The standard log line format handled here is:
//
//	<level> (<timestamp>) <tag>: <message>
//
// where level is one of E, W, I, D, V and the timestamp is the number of
// milliseconds since boot. See docs/RESEARCH.md for the references.
package parser

// StripANSI removes ANSI escape sequences (CSI colour/style sequences and
// OSC sequences) from s. Serial monitors that capture coloured ESP-IDF
// output embed such sequences around log lines; they must be removed
// before a line can be matched against the log format.
func StripANSI(s string) string {
	out := make([]byte, 0, len(s))
	i := 0
	for i < len(s) {
		c := s[i]
		if c != 0x1b { // ESC
			out = append(out, c)
			i++
			continue
		}
		// ESC at end of string: drop it.
		if i+1 >= len(s) {
			break
		}
		next := s[i+1]
		switch next {
		case '[': // CSI: ESC [ params final-byte(0x40-0x7e)
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) {
				j++ // consume final byte
			}
			i = j
		case ']': // OSC: ESC ] ... terminated by BEL or ESC \
			j := i + 2
			for j < len(s) {
				if s[j] == 0x07 { // BEL
					j++
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j
		default: // Any other ESC sequence: drop ESC and the next byte.
			i += 2
		}
	}
	return string(out)
}

// ContainsANSI reports whether s contains an ANSI escape sequence.
func ContainsANSI(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == 0x1b {
			return true
		}
	}
	return false
}
