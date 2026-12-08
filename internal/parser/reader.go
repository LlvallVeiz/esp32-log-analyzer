package parser

import (
	"bufio"
	"io"
	"os"
	"strings"
)

// maxLineBytes bounds the scanner buffer. Serial log lines are short,
// but crash dumps can be long; 1 MiB is generous headroom.
const maxLineBytes = 1024 * 1024

// ParseReader parses all lines from r, tagging each entry with source.
func ParseReader(r io.Reader, source string) ([]Entry, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	var entries []Entry
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		entries = append(entries, ParseLineFrom(scanner.Text(), lineNo, source))
	}
	if err := scanner.Err(); err != nil {
		return entries, err
	}
	return entries, nil
}

// ParseFile parses the log file at path. Entries carry path as Source.
func ParseFile(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseReader(f, path)
}

// ParseString parses log text held in memory. It is mainly a test and
// embedding convenience.
func ParseString(text, source string) ([]Entry, error) {
	return ParseReader(strings.NewReader(text), source)
}
