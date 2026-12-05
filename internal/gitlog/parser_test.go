package gitlog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func hdr(hash, ts, name, email string) string {
	return strings.Join([]string{CommitMarker, hash, ts, name, email}, "\x1f") + "\n"
}

func parseAll(t *testing.T, in string) []Commit {
	t.Helper()
	var out []Commit
	if err := Parse(strings.NewReader(in), func(c Commit) { out = append(out, c) }); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return out
}

func TestParseMultiFile(t *testing.T) {
	in := hdr("aaa", "1700000000", "Alice", "Alice@Example.COM") +
		"\n" +
		"10\t2\tmain.go\n" +
		"5\t0\tdocs/readme.md\n" +
		"0\t7\told.txt\n"
	cs := parseAll(t, in)
	if len(cs) != 1 {
		t.Fatalf("got %d commits, want 1", len(cs))
	}
	c := cs[0]
	if c.Hash != "aaa" || c.Added != 15 || c.Deleted != 9 || c.DiffSize() != 24 {
		t.Fatalf("bad commit: %+v", c)
	}
	if c.Email != "alice@example.com" {
		t.Fatalf("email not normalized: %q", c.Email)
	}
	if c.Timestamp.Unix() != 1700000000 {
		t.Fatalf("bad timestamp %v", c.Timestamp)
	}
}

func TestParseMergeAndBinary(t *testing.T) {
	in := hdr("m1", "1700000300", "Merger", "m@x.io") +
		"\n" + // merge commit: no numstat at all
		hdr("b1", "1700000200", "Bin", "b@x.io") +
		"\n" +
		"-\t-\tassets/logo.png\n" +
		"3\t1\tsrc/a.c\n" +
		hdr("e1", "1700000100", "Empty", "e@x.io")
	cs := parseAll(t, in)
	if len(cs) != 3 {
		t.Fatalf("got %d commits, want 3", len(cs))
	}
	if cs[0].Hash != "m1" || cs[0].DiffSize() != 0 {
		t.Fatalf("merge commit should have diff 0: %+v", cs[0])
	}
	if cs[1].Added != 3 || cs[1].Deleted != 1 {
		t.Fatalf("binary should count 0: %+v", cs[1])
	}
	if cs[2].Hash != "e1" || cs[2].DiffSize() != 0 {
		t.Fatalf("trailing commit without newline: %+v", cs[2])
	}
}

func TestParseSpecialCharacters(t *testing.T) {
	name := "José Ñúñez <O'Brien> 山田 \"quoted\""
	in := hdr("s1", "1700000000", name, "") +
		"\n" +
		"1\t1\tpath with spaces/ünïcødé\tfile.txt\n" +
		"2\t0\t\"quoted\\tpath\"\n" +
		"4\t4\told name => new name\n" +
		"1\t0\t" + strings.Repeat("x", 200000) + "\n"
	cs := parseAll(t, in)
	if len(cs) != 1 {
		t.Fatalf("got %d commits", len(cs))
	}
	c := cs[0]
	if c.Author != name {
		t.Fatalf("author mangled: %q", c.Author)
	}
	if c.Email != strings.ToLower(name) {
		t.Fatalf("empty email should fall back to lowercase name, got %q", c.Email)
	}
	if c.Added != 8 || c.Deleted != 5 {
		t.Fatalf("bad counts %+v", c)
	}
}

func TestParseMalformedAndEmpty(t *testing.T) {
	if cs := parseAll(t, ""); len(cs) != 0 {
		t.Fatalf("empty input produced %d commits", len(cs))
	}
	in := "garbage before any header\n" +
		"1\t2\torphan.txt\n" +
		CommitMarker + "\x1fonly-two-fields\n" +
		hdr("ok", "notanumber", "N", "n@x") +
		"abc\tdef\tx\n" +
		"-5\t1\tneg\n" +
		"no tabs here\n" +
		"3\t3\tgood\r\n"
	cs := parseAll(t, in)
	if len(cs) != 1 || cs[0].Hash != "ok" {
		t.Fatalf("unexpected commits: %+v", cs)
	}
	if cs[0].Added != 3 || cs[0].Deleted != 3 {
		t.Fatalf("malformed lines should be ignored: %+v", cs[0])
	}
	if !cs[0].Timestamp.IsZero() && cs[0].Timestamp.Unix() != 0 {
		t.Fatalf("bad timestamp should be zero, got %v", cs[0].Timestamp)
	}
}

func gitAvailable(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_DATE=2024-01-02T03:04:05Z", "GIT_COMMITTER_DATE=2024-01-02T03:04:05Z",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestLoadErrors(t *testing.T) {
	gitAvailable(t)
	if _, err := Load(context.Background(), Options{Path: t.TempDir(), MaxFish: 10}); err == nil {
		t.Fatal("expected error for non-repo dir")
	}
	if _, err := Load(context.Background(), Options{Path: filepath.Join(t.TempDir(), "missing"), MaxFish: 10}); err == nil {
		t.Fatal("expected error for missing dir")
	}
	empty := t.TempDir()
	runGit(t, empty, "init", "-q")
	if _, err := Load(context.Background(), Options{Path: empty, MaxFish: 10}); err == nil {
		t.Fatal("expected error for empty repo")
	}
	if _, err := Load(context.Background(), Options{Path: empty, MaxFish: 0}); err == nil {
		t.Fatal("expected error for max fish 0")
	}
}

func TestLoadRealRepo(t *testing.T) {
	gitAvailable(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	for i, who := range []string{"Ann <ann@x.io>", "Bob <bob@x.io>", "Ann <ANN@x.io>"} {
		name := filepath.Join(dir, fmt.Sprintf("f%d.txt", i))
		if err := os.WriteFile(name, []byte(strings.Repeat("line\n", (i+1)*10)), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "b.bin"), []byte{0, 1, 2, byte(i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", ".")
		runGit(t, dir, "-c", "user.name=x", "-c", "user.email=x@x", "commit", "-q", "-m", "c", "--author", who)
	}
	h, err := Load(context.Background(), Options{Path: dir, MaxFish: 2})
	if err != nil {
		t.Fatal(err)
	}
	if h.TotalCommits != 3 || len(h.Sampled) != 2 {
		t.Fatalf("total=%d sampled=%d", h.TotalCommits, len(h.Sampled))
	}
	if h.Sampled[0].Added != 10 || h.Sampled[1].Added != 30 {
		t.Fatalf("sample should keep oldest and newest: %+v", h.Sampled)
	}
	if len(h.TopAuthors) != 2 || h.TopAuthors[0].Email != "ann@x.io" || h.TopAuthors[0].Commits != 2 {
		t.Fatalf("bad authors: %+v", h.TopAuthors)
	}
	if h.RepoName != filepath.Base(dir) {
		t.Fatalf("repo name %q", h.RepoName)
	}
}

func TestLoadBareRepo(t *testing.T) {
	gitAvailable(t)
	src := t.TempDir()
	runGit(t, src, "init", "-q")
	for i := 0; i < 3; i++ {
		if err := os.WriteFile(filepath.Join(src, "f.txt"), []byte(strings.Repeat("x\n", i+1)), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, src, "add", ".")
		runGit(t, src, "-c", "user.name=Ann", "-c", "user.email=ann@x.io", "commit", "-q", "-m", "c")
	}
	bare := filepath.Join(t.TempDir(), "proj.git")
	runGit(t, src, "clone", "-q", "--bare", src, bare)
	h, err := Load(context.Background(), Options{Path: bare, MaxFish: 10})
	if err != nil {
		t.Fatalf("bare repo: %v", err)
	}
	if h.RepoName != "proj" || h.TotalCommits != 3 {
		t.Fatalf("bare repo: name %q total %d", h.RepoName, h.TotalCommits)
	}
	// An empty bare repo is still reported as empty, not as a non-repo.
	emptyBare := filepath.Join(t.TempDir(), "empty.git")
	runGit(t, src, "init", "-q", "--bare", emptyBare)
	if _, err := Load(context.Background(), Options{Path: emptyBare, MaxFish: 10}); !errors.Is(err, ErrEmptyRepo) {
		t.Fatalf("empty bare repo: got %v, want ErrEmptyRepo", err)
	}
}

func TestLoadCancelled(t *testing.T) {
	gitAvailable(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "c")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Load(ctx, Options{Path: dir, MaxFish: 10}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}
