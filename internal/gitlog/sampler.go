package gitlog

import "sort"

// Sampler is an O(maxFish)-memory, order-preserving streaming downsampler.
// Commits must be added newest-first (git log order).
type Sampler struct {
	maxFish  int
	buf      []Commit
	stride   int
	seen     int
	last     Commit
	lastKept bool
	authors  map[string]*AuthorStat
	order    []string
}

// NewSampler returns a sampler that keeps at most maxFish commits.
func NewSampler(maxFish int) *Sampler {
	if maxFish < 1 {
		maxFish = 1
	}
	return &Sampler{
		maxFish: maxFish,
		buf:     make([]Commit, 0, 2*maxFish),
		stride:  1,
		authors: make(map[string]*AuthorStat),
	}
}

// Add consumes one commit from the (newest-first) stream.
func (s *Sampler) Add(c Commit) {
	key := c.Email
	if key == "" {
		key = NormalizeKey("", c.Author)
	}
	if a, ok := s.authors[key]; ok {
		a.Commits++
	} else {
		// First sighting is the most recent commit: use that display name.
		s.authors[key] = &AuthorStat{Name: c.Author, Email: key, Commits: 1}
		s.order = append(s.order, key)
	}

	s.last = c
	s.lastKept = false
	if s.seen%s.stride == 0 {
		s.buf = append(s.buf, c)
		s.lastKept = true
		if len(s.buf) == 2*s.maxFish {
			n := 0
			for i := 0; i < len(s.buf); i += 2 {
				s.buf[n] = s.buf[i]
				n++
			}
			s.buf = s.buf[:n]
			s.stride *= 2
			// The just-added commit sat at an odd index and was dropped.
			s.lastKept = false
		}
	}
	s.seen++
}

// Total is the number of commits seen so far.
func (s *Sampler) Total() int { return s.seen }

// Result finalizes the sample into a History (Sampled is oldest-first).
func (s *Sampler) Result(repoName string) History {
	buf := append([]Commit(nil), s.buf...)
	// Always keep the oldest commit so the replay spans the full history.
	if s.seen > 0 && !s.lastKept {
		buf = append(buf, s.last)
	}
	if len(buf) > s.maxFish {
		picked := make([]Commit, s.maxFish)
		if s.maxFish == 1 {
			picked[0] = buf[0]
		} else {
			n := len(buf)
			for i := 0; i < s.maxFish; i++ {
				picked[i] = buf[i*(n-1)/(s.maxFish-1)]
			}
		}
		buf = picked
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}

	authors := make([]AuthorStat, 0, len(s.order))
	for _, k := range s.order {
		authors = append(authors, *s.authors[k])
	}
	sort.SliceStable(authors, func(i, j int) bool {
		if authors[i].Commits != authors[j].Commits {
			return authors[i].Commits > authors[j].Commits
		}
		return authors[i].Email < authors[j].Email
	})
	return History{
		RepoName:     repoName,
		TotalCommits: s.seen,
		TopAuthors:   authors,
		Sampled:      buf,
	}
}
