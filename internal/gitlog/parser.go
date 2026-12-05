// Package gitlog streams commit history out of `git log --numstat` and
// downsamples it into a bounded, chronologically ordered History.
package gitlog

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Sentinel errors returned by Load.
var (
	ErrGitNotFound = errors.New("git executable not found in PATH")
	ErrNotRepo     = errors.New("not a git repository")
	ErrEmptyRepo   = errors.New("repository has no commits")
	ErrNoMatches   = errors.New("no commits match the given filters")
)

// Commit is a single parsed commit with aggregated line counts.
type Commit struct {
	Hash      string
	Timestamp time.Time
	Author    string // Display name
	Email     string // Normalized lowercase key (fallback: lowercase Author)
	Added     int    // Total lines added across non-binary files
	Deleted   int    // Total lines deleted across non-binary files
}

// DiffSize is the total number of lines touched by the commit.
func (c Commit) DiffSize() int { return c.Added + c.Deleted }

// AuthorStat is an author's true commit count across the whole history.
type AuthorStat struct {
	Name    string
	Email   string
	Commits int
}

// History is the downsampled result of streaming a repository's log.
type History struct {
	RepoName     string       // Basename of `git rev-parse --show-toplevel`
	TotalCommits int          // True commit count (pre-sampling)
	TopAuthors   []AuthorStat // All authors sorted by (Commits desc, Email asc)
	Sampled      []Commit     // Chronological (oldest -> newest), len <= MaxFish
}

// Options configures Load.
type Options struct {
	Path    string
	Since   string
	Until   string
	MaxFish int
}

// CommitMarker prefixes every commit header line in the log stream.
const CommitMarker = "@@@COMMIT"

const logFormat = "--format=" + CommitMarker + "%x1f%H%x1f%at%x1f%an%x1f%ae"

// Load validates the repository at opts.Path and streams its history.
func Load(opts Options) (History, error) {
	if opts.MaxFish <= 0 {
		return History{}, fmt.Errorf("max fish must be positive (got %d)", opts.MaxFish)
	}
	if _, err := exec.LookPath("git"); err != nil {
		return History{}, ErrGitNotFound
	}
	path := opts.Path
	if path == "" {
		path = "."
	}
	st, err := os.Stat(path)
	if err != nil {
		return History{}, fmt.Errorf("cannot open %s: %w", path, errors.Unwrap(err))
	}
	if !st.IsDir() {
		return History{}, fmt.Errorf("%s: %w (not a directory)", path, ErrNotRepo)
	}

	var stderr bytes.Buffer
	top := exec.Command("git", "-C", path, "rev-parse", "--show-toplevel")
	top.Stderr = &stderr
	out, err := top.Output()
	if err != nil {
		return History{}, fmt.Errorf("%s: %w", path, ErrNotRepo)
	}
	repoName := filepath.Base(strings.TrimSpace(string(out)))

	args := []string{"-C", path, "log", "--numstat", "--no-color", logFormat}
	if opts.Since != "" {
		args = append(args, "--since="+opts.Since)
	}
	if opts.Until != "" {
		args = append(args, "--until="+opts.Until)
	}
	cmd := exec.Command("git", args...)
	stderr.Reset()
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return History{}, err
	}
	if err := cmd.Start(); err != nil {
		return History{}, fmt.Errorf("running git log: %w", err)
	}
	s := NewSampler(opts.MaxFish)
	perr := Parse(stdout, s.Add)
	if perr != nil {
		_, _ = io.Copy(io.Discard, stdout)
	}
	werr := cmd.Wait()
	if s.Total() == 0 {
		msg := stderr.String()
		if werr == nil || strings.Contains(msg, "does not have any commits") ||
			strings.Contains(msg, "bad default revision") {
			if werr == nil && (opts.Since != "" || opts.Until != "") {
				return History{}, ErrNoMatches
			}
			return History{}, fmt.Errorf("%s: %w", repoName, ErrEmptyRepo)
		}
	}
	if perr != nil {
		return History{}, fmt.Errorf("parsing git log: %w", perr)
	}
	if werr != nil {
		return History{}, fmt.Errorf("git log failed: %s", strings.TrimSpace(stderr.String()))
	}
	return s.Result(repoName), nil
}

// Parse reads `git log --numstat` output in the format produced by Load and
// calls emit once per commit, in stream order. Malformed lines are skipped.
func Parse(r io.Reader, emit func(Commit)) error {
	br := bufio.NewReaderSize(r, 64*1024)
	var cur Commit
	have := false
	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimRight(line, "\r\n")
			if strings.HasPrefix(line, CommitMarker+"\x1f") {
				if have {
					emit(cur)
				}
				cur, have = parseHeader(line)
			} else if have && line != "" {
				a, d, ok := parseNumstat(line)
				if ok {
					cur.Added += a
					cur.Deleted += d
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if have {
		emit(cur)
	}
	return nil
}

func parseHeader(line string) (Commit, bool) {
	f := strings.SplitN(line, "\x1f", 5)
	if len(f) < 5 || f[1] == "" {
		return Commit{}, false
	}
	var c Commit
	c.Hash = f[1]
	if ts, err := strconv.ParseInt(f[2], 10, 64); err == nil {
		c.Timestamp = time.Unix(ts, 0).UTC()
	}
	c.Author = strings.TrimSpace(f[3])
	c.Email = NormalizeKey(f[4], c.Author)
	if c.Author == "" {
		c.Author = c.Email
	}
	return c, true
}

// NormalizeKey returns the author aggregation key: the lowercase email, or the
// lowercase name when the email is empty.
func NormalizeKey(email, name string) string {
	k := strings.ToLower(strings.TrimSpace(email))
	if k == "" {
		k = strings.ToLower(strings.TrimSpace(name))
	}
	return k
}

// parseNumstat parses "<added>\t<deleted>\t<path>". Binary entries ("-") count 0.
func parseNumstat(line string) (int, int, bool) {
	f := strings.SplitN(line, "\t", 3)
	if len(f) != 3 {
		return 0, 0, false
	}
	a, ok1 := parseCount(f[0])
	d, ok2 := parseCount(f[1])
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return a, d, true
}

func parseCount(s string) (int, bool) {
	if s == "-" {
		return 0, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}
