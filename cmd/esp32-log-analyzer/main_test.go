package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLog(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

const cliSample = "I (0) boot: start\nI (1000) wifi: wifi connected to ap\nE (2000) wifi: failed\n"

func TestRunAnalyze(t *testing.T) {
	path := writeLog(t, "a.log", cliSample)
	code, out, _ := runCLI("analyze", path)
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out, "Levels: E=1 W=0 I=2 D=0 V=0") {
		t.Errorf("output:\n%s", out)
	}
}

func TestRunSessions(t *testing.T) {
	path := writeLog(t, "a.log", cliSample)
	code, out, _ := runCLI("sessions", path)
	if code != 0 || !strings.Contains(out, "Session 1:") {
		t.Errorf("code=%d out:\n%s", code, out)
	}
}

func TestRunEvents(t *testing.T) {
	path := writeLog(t, "a.log", cliSample)
	code, out, _ := runCLI("events", path)
	if code != 0 || !strings.Contains(out, "wifi_connected") {
		t.Errorf("code=%d out:\n%s", code, out)
	}
}

func TestRunFilter(t *testing.T) {
	path := writeLog(t, "a.log", cliSample)
	code, out, _ := runCLI("filter", "--level", "E", path)
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out, "E (2000) wifi: failed") || strings.Contains(out, "boot: start") {
		t.Errorf("output:\n%s", out)
	}
}

func TestRunFilterInvalidLevel(t *testing.T) {
	path := writeLog(t, "a.log", cliSample)
	code, _, _ := runCLI("filter", "--level", "X", path)
	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
}

func TestRunExportJSON(t *testing.T) {
	path := writeLog(t, "a.log", cliSample)
	code, out, _ := runCLI("export", "--format", "json", path)
	if code != 0 || !strings.Contains(out, `"parsed_logs": 3`) {
		t.Errorf("code=%d out:\n%s", code, out)
	}
}

func TestRunExportCSVAndMD(t *testing.T) {
	path := writeLog(t, "a.log", cliSample)
	code, out, _ := runCLI("export", "--format", "csv", path)
	if code != 0 || !strings.HasPrefix(out, "file,session,") {
		t.Errorf("csv code=%d out:\n%s", code, out)
	}
	code, out, _ = runCLI("export", "--format", "md", path)
	if code != 0 || !strings.Contains(out, "# ESP32 log summary") {
		t.Errorf("md code=%d out:\n%s", code, out)
	}
}

func TestRunExportInvalidFormat(t *testing.T) {
	path := writeLog(t, "a.log", cliSample)
	if code, _, _ := runCLI("export", "--format", "xml", path); code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
}

func TestRunBatchTwoFiles(t *testing.T) {
	a := writeLog(t, "a.log", cliSample)
	b := writeLog(t, "b.log", cliSample)
	code, out, _ := runCLI("analyze", a, b)
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if strings.Count(out, "Sessions: 1") != 2 {
		t.Errorf("expected two file summaries:\n%s", out)
	}
}

func TestRunMissingFile(t *testing.T) {
	if code, _, _ := runCLI("analyze", filepath.Join(t.TempDir(), "nope.log")); code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
}

func TestRunNoArgsAndUnknown(t *testing.T) {
	if code, _, _ := runCLI(); code != 2 {
		t.Errorf("no args exit = %d, want 2", code)
	}
	if code, _, _ := runCLI("bogus"); code != 2 {
		t.Errorf("unknown exit = %d, want 2", code)
	}
	if code, out, _ := runCLI("help"); code != 0 || !strings.Contains(out, "Subcommands:") {
		t.Errorf("help code=%d", code)
	}
}

func TestRunNoFileGiven(t *testing.T) {
	if code, _, _ := runCLI("analyze"); code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
}
