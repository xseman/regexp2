package regexp2

import (
	"math"
	"time"
	"unicode"
)

// Scanner matches many expressions at chosen positions of one text, as a
// lexer does. It keeps one set of stacks and captures for all of them, so a
// try that fails costs the operations it ran and no allocation. A Scanner is
// not safe for concurrent use.
type Scanner struct {
	r Runner
	m Match
}

// NewScanner returns a Scanner of text, which must not change while it is used.
func NewScanner(text []rune) *Scanner {
	s := &Scanner{}
	s.r.runmatch = &s.m
	s.Reset(text)
	return s
}

// Reset makes s scan text and forgets what it has seen.
func (s *Scanner) Reset(text []rune) {
	s.r.Runtext = text
	s.r.Runtextend = len(text)
	s.ResetSeen()
}

// MatchAt reports whether re matches at pos, not after it; an expression that
// starts with \G finds the same there with FindRunesMatchStartingAt. re must
// not be RightToLeft. The groups are valid until the next call.
func (s *Scanner) MatchAt(re *Regexp, pos int) (bool, error) {
	r := &s.r

	if opt := re.code.FindOptimizations; opt != nil && r.Runtextend-pos < opt.MinRequiredLength {
		r.sawEnd()
		return false, nil
	}

	if r.re != re {
		s.use(re)
	}
	for i := range s.m.matchcount {
		s.m.matchcount[i] = 0
	}
	s.m.balancing = false

	r.Runtextstart, r.Runtextpos = pos, pos
	r.Runtrackpos, r.Runstackpos, r.runcrawlpos = len(r.runtrack), len(r.runstack), len(r.runcrawl)
	r.deadline = 0 // the clock starts when the match takes long, see executeDefault

	execute := re.execute
	if execute == nil {
		execute = executeDefault
	} else {
		r.startTimeoutWatch()
		r.seenLo, r.seenHi = -1, r.Runtextend+1 // generated code does not say what it reads
	}
	if err := execute(r); err != nil {
		return false, err
	}

	r.saw(r.Runtextpos)
	if s.m.matchcount[0] == 0 {
		return false, nil
	}
	if s.m.balancing {
		s.m.tidy(r.Runtextpos)
	}
	return true, nil
}

// use sets s up for re.
func (s *Scanner) use(re *Regexp) {
	r := &s.r
	r.re, r.code = re, re.code
	r.timeout = re.MatchTimeout
	r.ignoreTimeout = re.MatchTimeout == time.Duration(math.MaxInt64)
	r.initTrackCount()

	// the sizes initMatch gives a Runner of its own
	if n := max(r.runtrackcount*8, 64); len(r.runtrack) < n {
		r.runtrack = make([]int, n)
	}
	if n := max(r.runtrackcount*8, 32); len(r.runstack) < n {
		r.runstack = make([]int, n)
	}
	if r.runcrawl == nil {
		r.runcrawl = make([]int, 32)
	}

	s.m.regex, s.m.sparseCaps = re, re.caps
	for len(s.m.matches) < re.capsize {
		s.m.matches = append(s.m.matches, make([]int, 2))
	}
	if cap(s.m.matchcount) < re.capsize {
		s.m.matchcount = make([]int, re.capsize)
	}
	s.m.matchcount = s.m.matchcount[:re.capsize]
}

// Group returns where the last capture of group i of the match is and how
// long, 0, 0 for a group that took no part. i counts as Match.Groups does.
func (s *Scanner) Group(i int) (index, length int) {
	n := s.m.matchcount[i]
	if n == 0 {
		return 0, 0
	}
	return s.m.matches[i][n*2-2], s.m.matches[i][n*2-1]
}

// GroupCount is how many groups the expression last matched has, the whole
// match among them.
func (s *Scanner) GroupCount() int {
	return len(s.m.matchcount)
}

// Seen returns the part of the text that the outcome of every MatchAt since
// the last ResetSeen depends on: were it changed only before lo or from hi on,
// they would all end the same. lo is -1 when they depend on where the text
// starts, hi is past the end of it when they depend on where it ends.
func (s *Scanner) Seen() (lo, hi int) {
	lo, hi = s.r.seenLo, s.r.seenHi
	if lo <= 0 {
		lo = -1
	}
	if hi >= s.r.Runtextend {
		hi = s.r.Runtextend + 1
	}
	return lo, hi
}

// ResetSeen forgets what s has seen.
func (s *Scanner) ResetSeen() {
	s.r.seenLo, s.r.seenHi = math.MaxInt, 0
}

// CanStartWith reports whether a match of re that starts at ch is possible:
// false is certain, true is not. An expression that can match nothing can
// start anywhere.
func (re *Regexp) CanStartWith(ch rune) bool {
	p := re.code.FcPrefix
	if p == nil || re.RightToLeft() {
		return true
	}
	return p.PrefixSet.Contains(ch) || p.CaseInsensitive && p.PrefixSet.Contains(unicode.ToLower(ch))
}
