package gitlog

import (
	"fmt"
	"testing"
	"time"
)

// synth returns commit i of an n-commit history, emitted newest-first, so
// index 0 is the newest. Timestamp increases with age order.
func synth(n, i int) Commit {
	age := n - 1 - i // 0 = oldest
	author := fmt.Sprintf("dev%d@x.io", age%7)
	return Commit{
		Hash:      fmt.Sprintf("%08x", age),
		Timestamp: time.Unix(int64(1_000_000+age*60), 0).UTC(),
		Author:    author,
		Email:     author,
		Added:     age % 50,
	}
}

func TestSamplerLargeStream(t *testing.T) {
	for _, tc := range []struct{ n, max int }{
		{50_000, 150}, {65_537, 150}, {100_003, 37}, {50_000, 1}, {50_000, 2}, {10, 150}, {300, 150},
	} {
		t.Run(fmt.Sprintf("n=%d/max=%d", tc.n, tc.max), func(t *testing.T) {
			s := NewSampler(tc.max)
			for i := 0; i < tc.n; i++ {
				s.Add(synth(tc.n, i))
				if len(s.buf) >= 2*tc.max {
					t.Fatalf("buffer exceeded 2*max: %d", len(s.buf))
				}
			}
			h := s.Result("r")
			if h.TotalCommits != tc.n {
				t.Fatalf("total = %d want %d", h.TotalCommits, tc.n)
			}
			want := tc.max
			if tc.n < want {
				want = tc.n
			}
			if len(h.Sampled) != want {
				t.Fatalf("sampled = %d want %d", len(h.Sampled), want)
			}
			for i := 1; i < len(h.Sampled); i++ {
				if !h.Sampled[i].Timestamp.After(h.Sampled[i-1].Timestamp) {
					t.Fatalf("not chronological at %d", i)
				}
			}
			if tc.max == 1 {
				return
			}
			oldest := synth(tc.n, tc.n-1)
			newest := synth(tc.n, 0)
			if h.Sampled[0].Hash != oldest.Hash {
				t.Fatalf("first sample %s is not the oldest commit %s", h.Sampled[0].Hash, oldest.Hash)
			}
			if h.Sampled[len(h.Sampled)-1].Hash != newest.Hash {
				t.Fatalf("last sample is not the newest commit")
			}
			// Even coverage: no gap between samples much larger than ideal.
			ideal := float64(tc.n-1) / float64(len(h.Sampled)-1)
			for i := 1; i < len(h.Sampled); i++ {
				gap := h.Sampled[i].Timestamp.Sub(h.Sampled[i-1].Timestamp).Minutes()
				if gap > 2.5*ideal+1 {
					t.Fatalf("gap %v at %d exceeds 2.5x ideal %v", gap, i, ideal)
				}
			}
		})
	}
}

func TestSamplerAuthorsExact(t *testing.T) {
	n := 50_000
	s := NewSampler(150)
	want := map[string]int{}
	for i := 0; i < n; i++ {
		c := synth(n, i)
		want[c.Email]++
		s.Add(c)
	}
	h := s.Result("r")
	if len(h.TopAuthors) != len(want) {
		t.Fatalf("got %d authors want %d", len(h.TopAuthors), len(want))
	}
	sum := 0
	for i, a := range h.TopAuthors {
		if want[a.Email] != a.Commits {
			t.Fatalf("%s: %d commits want %d", a.Email, a.Commits, want[a.Email])
		}
		sum += a.Commits
		if i > 0 {
			p := h.TopAuthors[i-1]
			if p.Commits < a.Commits || (p.Commits == a.Commits && p.Email > a.Email) {
				t.Fatalf("authors not sorted at %d", i)
			}
		}
	}
	if sum != n {
		t.Fatalf("author commits sum %d want %d", sum, n)
	}
}

func TestSamplerAuthorKeyFallbackAndName(t *testing.T) {
	s := NewSampler(5)
	s.Add(Commit{Hash: "3", Author: "New Name", Email: "a@x"})
	s.Add(Commit{Hash: "2", Author: "Old Name", Email: "a@x"})
	s.Add(Commit{Hash: "1", Author: "NoMail"})
	h := s.Result("r")
	if h.TopAuthors[0].Name != "New Name" || h.TopAuthors[0].Commits != 2 {
		t.Fatalf("most recent display name should win: %+v", h.TopAuthors)
	}
	if h.TopAuthors[1].Email != "nomail" {
		t.Fatalf("fallback key: %+v", h.TopAuthors[1])
	}
	if h.Sampled[0].Hash != "1" || h.Sampled[2].Hash != "3" {
		t.Fatalf("order: %+v", h.Sampled)
	}
}

func TestSamplerEmpty(t *testing.T) {
	h := NewSampler(10).Result("r")
	if h.TotalCommits != 0 || len(h.Sampled) != 0 || len(h.TopAuthors) != 0 {
		t.Fatalf("expected empty history: %+v", h)
	}
}
