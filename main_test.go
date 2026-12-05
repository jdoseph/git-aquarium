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
		{"--speed", "0"}, {"--speed", "9"}, {"--frames", "-1"}, {"--width", "0"},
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
