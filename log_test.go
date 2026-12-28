package log

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func captureLog(t *testing.T, threshold Level) *bytes.Buffer {
	t.Helper()
	oldOutput, oldLevel, oldTimeFmt := Output, level, timeFmt
	oldPlain, oldNoTime, oldColors := plain, noTime, useColors
	t.Cleanup(func() {
		Output, level, timeFmt = oldOutput, oldLevel, oldTimeFmt
		plain, noTime, useColors = oldPlain, oldNoTime, oldColors
	})

	var buf bytes.Buffer
	SetOutputWriter(&buf)
	SetLevel(threshold)
	SetFancy()
	UseColors(true)
	SetTimeFmt("TIME") // A literal layout keeps assertions independent of the clock.
	return &buf
}

func TestLevelOutput(t *testing.T) {
	tests := []struct {
		name  string
		level Level
		write func(...interface{})
		label string
	}{
		{"TRACE", TRACE, Traceln, "\033[0;37m[TRACE]\033[0;0m"},
		{"VERBOSE", VERBOSE, Verboseln, "\033[0;35m[VERBOSE]\033[0;0m"},
		{"DEBUG", DEBUG, Debugln, "\033[0;34m[DEBUG]\033[0;0m"},
		{"INFO", INFO, Infoln, "\033[0;32m[INFO]\033[0;0m"},
		{"TEST", TEST, Testln, "\033[0;32m[TEST]\033[0;0m"},
		{"WARN", WARN, Warnln, "\033[0;33m[WARN]\033[0;0m"},
		{"ERROR", ERROR, Errorln, "\033[0;31m[ERROR]\033[0;0m"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			buf := captureLog(t, test.level)
			test.write("test")
			want := "TIME " + test.label + " test\n"
			if got := buf.String(); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestLevelFiltering(t *testing.T) {
	buf := captureLog(t, WARN)
	UseColors(false)
	SetNoTime()
	Infoln("hidden")
	Infof("also hidden")
	Warnln("visible")
	Errorf("still visible")
	if got, want := buf.String(), "[WARN] visible\n[ERROR] still visible"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFatal(t *testing.T) {
	// Fatal calls os.Exit, so only the child process can exercise it.
	if os.Getenv("LOG_TEST_FATAL_CHILD") == "1" {
		captureLog(t, FATAL)
		SetOutputWriter(os.Stdout)
		Fatal("test")
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestFatal$")
	cmd.Env = append(os.Environ(), "LOG_TEST_FATAL_CHILD=1")
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("expected exit code 1, got %v with output %q", err, output)
	}
	want := "TIME \033[0;31m[FATAL]\033[0;0m test\n"
	if !strings.HasPrefix(string(output), want) || !strings.Contains(string(output), "log_test.go: ") {
		t.Fatalf("unexpected fatal output %q", output)
	}
}

func TestNone(t *testing.T) {
	buf := captureLog(t, NONE)
	Fatalln("test")
	if buf.Len() != 0 {
		t.Fatalf("expected no output, got %q", buf.String())
	}
}

func TestFileOutput(t *testing.T) {
	captureLog(t, INFO)
	testlog := filepath.Join(t.TempDir(), "test.txt")
	if err := SetOutput(testlog); err != nil {
		t.Fatal(err)
	}
	SetPlain()
	Infof("test")
	if err := Close(); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(testlog)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "test" {
		t.Errorf("expected file to contain log contents, got: %s", b)
	}
}

// brackets in the message are kept, and Error(...) formats like Errorln(...)
func TestKeepsBrackets(t *testing.T) {
	buf := captureLog(t, ERROR)
	UseColors(false)
	SetNoTime()

	Error(errors.New("usage: x [a|b] <c> [count]"))
	Errorln("[start]", 3, "end]")
	Color(Red, "[x]")
	want := "[ERROR] usage: x [a|b] <c> [count]\n" +
		"[ERROR] [start] 3 end]\n" +
		Red + "[x]" + Reset + "\n"
	if got := buf.String(); got != want {
		t.Fatalf("expected:\n%q\ngot:\n%q", want, got)
	}
}
