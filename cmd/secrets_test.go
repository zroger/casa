package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadValue(t *testing.T) {
	cases := map[string]struct {
		in   string
		want string
	}{
		"plain":                {"hunter2", "hunter2"},
		"echo adds a newline":  {"hunter2\n", "hunter2"},
		"crlf":                 {"hunter2\r\n", "hunter2"},
		"only one is stripped": {"hunter2\n\n", "hunter2\n"},
		"interior newlines":    {"line1\nline2\n", "line1\nline2"},
		"leading space kept":   {"  padded  \n", "  padded  "},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := readValue(strings.NewReader(c.in))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Errorf("readValue(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestReadValueRejectsEmpty(t *testing.T) {
	if _, err := readValue(strings.NewReader("")); err == nil {
		t.Fatal("expected empty stdin to be an error")
	}
}

// TestReadValueRefusesTerminal pins the choice not to read a secret from a TTY,
// since without disabling echo it would land in the user's scrollback.
func TestReadValueRefusesTerminal(t *testing.T) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDONLY, 0)
	if err != nil {
		t.Skip("no controlling terminal available")
	}
	defer func() { _ = tty.Close() }()

	_, err = readValue(tty)
	if err == nil {
		t.Fatal("expected reading from a terminal to be refused")
	}
	if !strings.Contains(err.Error(), "pipe the value in") {
		t.Errorf("error should say what to do instead, got: %v", err)
	}
}

// TestReadValueCharDeviceLimitation documents a known imprecision rather than
// asserting it is desirable: the terminal check is os.ModeCharDevice, which is
// also true of /dev/null. The consequence is a misleading message on an input
// that was going to be rejected as empty anyway. If this ever needs to be
// exact, golang.org/x/term.IsTerminal is the fix.
func TestReadValueCharDeviceLimitation(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = f.Close() }()

	if _, err := readValue(f); err == nil {
		t.Fatal("expected an error reading from /dev/null one way or the other")
	}
}

// TestReadValueAcceptsAFile confirms the TTY check does not reject ordinary
// redirected input, which is also an *os.File.
func TestReadValueAcceptsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "value")
	if err := os.WriteFile(path, []byte("hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	got, err := readValue(f)
	if err != nil {
		t.Fatalf("redirected file input should be accepted: %v", err)
	}
	if string(got) != "hunter2" {
		t.Errorf("got %q", got)
	}
}
