package regexp2

import (
	"math/rand"
	"testing"
)

// scannerPatterns have every kind of node a lexer's rules use.
var scannerPatterns = []string{
	`\s+`, `[a-z_]\w*`, `(?:if|in|int|for)\b`, `(\w+)(\s*)(\()`, `"(?:\\.|[^"\\])*"`, `//[^\n]*`, `/\*[\w\W]*?\*/`,
	`^\s*#.*$`, `(?<=a)b+`, `(?<!a)b`, `(?=ab)a`, `a(?!b)`, `(a|b)\1`, `(?<q>["'])x\k<q>`, `\Bb`, `x{2,3}?y?`, `(?:a|ab)(?:c|bcd)*`,
	`(?i)SELECT\b`, `\A\w`, `\w\z`, `b$`, `\d+(?:\.\d+)?(?:e[+-]?\d+)?`, `(?>a+)b`, `.|\n`, ``, `(a)?(b)?(c)?`, `(?<=^|\s)a`,
	`(?<o>\()+(?<-o>\))+`, `\W`, `[^\W\d]\w*`, `(?s).{3}`, `ž+`, `(?<=\w{2})\s`, `(?<!^)a`,
}

func scannerRegexps(tb testing.TB) []*Regexp {
	tb.Helper()

	var res []*Regexp
	for _, p := range scannerPatterns {
		res = append(res, MustCompile(`\G(?m)(?:`+p+`)`))
	}
	return res
}

// checkScanner holds MatchAt to FindRunesMatchStartingAt at every position of
// text, and CanStartWith to both.
func checkScanner(t *testing.T, res []*Regexp, text []rune) {
	t.Helper()

	s := NewScanner(text)
	for _, re := range res {
		for pos := range len(text) + 1 {
			want, err := re.FindRunesMatchStartingAt(text, pos)
			if err != nil {
				t.Fatal(err)
			}

			got, err := s.MatchAt(re, pos)
			if err != nil {
				t.Fatal(err)
			}
			if got != (want != nil) {
				t.Fatalf("%s at %d of %q: %v, want %v", re, pos, string(text), got, want != nil)
			}
			if !got {
				continue
			}

			if pos < len(text) && !re.CanStartWith(text[pos]) {
				t.Fatalf("%s matches %q, CanStartWith says it cannot", re, string(text[pos:]))
			}
			for i, g := range want.Groups() {
				if index, length := s.Group(i); index != g.RuneIndex || length != g.RuneLength {
					t.Fatalf("%s at %d of %q: group %d is %d+%d, want %d+%d", re, pos, string(text), i, index, length, g.RuneIndex, g.RuneLength)
				}
			}
		}
	}
}

// checkSeen changes text outside of what a match has seen: it must end the same.
func checkSeen(t *testing.T, res []*Regexp, text []rune, rnd *rand.Rand) {
	t.Helper()

	alphabet := []rune("ab \nx(\"1ž")
	random := func(n int) []rune {
		out := make([]rune, n)
		for i := range out {
			out[i] = alphabet[rnd.Intn(len(alphabet))]
		}
		return out
	}

	s, o := NewScanner(text), NewScanner(nil)
	for _, re := range res {
		for pos := range len(text) + 1 {
			s.ResetSeen()
			got, err := s.MatchAt(re, pos)
			if err != nil {
				t.Fatal(err)
			}

			lo, hi := s.Seen()
			from, to := max(min(lo, pos), 0), min(max(hi, pos), len(text))

			var before, after []rune
			if lo >= 0 {
				before = random(rnd.Intn(4))
			}
			if hi <= len(text) {
				after = random(rnd.Intn(4))
			}

			other := append(append(append([]rune{}, before...), text[from:to]...), after...)
			shift := len(before) - from

			o.Reset(other)
			if again, _ := o.MatchAt(re, pos+shift); again != got {
				t.Fatalf("%s at %d of %q: %v; saw %d to %d, and at %d of %q: %v", re, pos, string(text), got, lo, hi, pos+shift, string(other), again)
			}
			if !got {
				continue
			}
			for i := range s.GroupCount() {
				si, sl := s.Group(i)
				oi, ol := o.Group(i)
				if sl != ol || sl > 0 && si+shift != oi {
					t.Fatalf("%s at %d of %q: group %d is %d+%d, then %d+%d", re, pos, string(text), i, si, sl, oi, ol)
				}
			}
		}
	}
}

func TestScanner(t *testing.T) {
	res := scannerRegexps(t)
	rnd := rand.New(rand.NewSource(1))

	for _, text := range []string{
		"", "a", "\n", "if (int_x) { \"a\\\"b\" } // c\n/* d\n */ 12.5e-3 select SELECT",
		"abab aab bb\nab(())) ((x))xx y\n # c\nžžluť b\n", "'x' \"x\" abc bcd abcbcd",
	} {
		checkScanner(t, res, []rune(text))
		for range 20 {
			checkSeen(t, res, []rune(text), rnd)
		}
	}
}

func FuzzScanner(f *testing.F) {
	f.Add("if (int_x) { \"a\" } // c\n", int64(1))
	f.Add("aab\nb \n (())", int64(2))

	res := scannerRegexps(f)

	f.Fuzz(func(t *testing.T, text string, seed int64) {
		if len(text) > 200 {
			return
		}

		checkScanner(t, res, []rune(text))
		checkSeen(t, res, []rune(text), rand.New(rand.NewSource(seed)))
	})
}
