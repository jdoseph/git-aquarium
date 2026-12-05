package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestFlagValidation(t *testing.T) {
	bad := [][]string{
		{"--max-fish", "0"}, {"--max-fish", "-3"}, {"--fps", "0"}, {"--fps", "61"},
		{"--speed", "0"}, {"--speed", "9"}, {"--speed", "NaN"}, {"--frames", "-1"}, {"--width", "0"},
		{"--color", "sometimes"}, {"a", "b"}, {"--bogus"},
	}
	for _, args := range bad {
		var out, errb bytes.Buffer
		if code := run(append([]string{"--frames", "1"}, args...), &out, &errb); code != 1 {
			t.Errorf("%v: exit %d, want 1", args, code)
		}
		if errb.Len() == 0 {
			t.Errorf("%v: no stderr message", args)
		}
	}
}

func TestNonRepoAndEmptyRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	var out, errb bytes.Buffer
	if code := run([]string{"--frames", "1", dir}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "not a git repository") {
		t.Errorf("non-repo: exit %d stderr %q", code, errb.String())
	}
	cmd := exec.Command("git", "init", "-q", dir)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	errb.Reset()
	if code := run([]string{"--frames", "1", dir}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "no commits") {
		t.Errorf("empty repo: exit %d stderr %q", code, errb.String())
	}
}

func TestDefaultMaxFish(t *testing.T) {
	c, err := parseFlags(nil, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if c.maxFish != 50 {
		t.Fatalf("default --max-fish = %d, want 50", c.maxFish)
	}
	var errb bytes.Buffer
	if code := run([]string{"-h"}, &bytes.Buffer{}, &errb); code != 0 || !strings.Contains(errb.String(), "(default 50)") {
		t.Fatalf("-h: exit %d, usage %q", code, errb.String())
	}
}

func TestFlagErrorPrintedOnce(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--bogus"}, &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if n := strings.Count(errb.String(), "-bogus"); n != 1 || strings.Contains(errb.String(), "Usage") {
		t.Fatalf("error should be printed exactly once without usage, got %q", errb.String())
	}
}
