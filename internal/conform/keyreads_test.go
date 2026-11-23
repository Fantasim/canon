package conform_test

import (
	"strings"
	"testing"
)

const keysSrc = `/// Keys.
package a

/// A level row.
record Level {
  /// Its level.
  level: Int
  /// Its exp.
  exp: Int
}

/// A rate row.
record Rate {
  /// Its bonus.
  bonus: Int
}

/// A small row.
record Small {
  /// Its key.
  n: Int8
  /// Its exp.
  exp: Int
}

/// Rows keyed by level: 9 is neither first nor last.
let levels: [Level] keyed by level = [{ level: 5, exp: 50 }, { level: 9, exp: 90 }, { level: 12, exp: 120 }]

/// The rates.
let rates: table Rate = {
  basic { bonus: 1 }
  rare { bonus: 5 }
  epic { bonus: 9 }
}

/// Bonus by name, "x" first and "c" last.
let bonusOf: {String: Int} = { "x": 1, "m": 2, "c": 3 }

/// Scores by id, 40 first and 30 last.
let scores: {Int: Int} = { 40: 4, 35: 3, 30: 3 }

/// Rows keyed by an Int8.
let smalls: [Small] keyed by n = [{ n: -100, exp: 1 }, { n: 100, exp: 2 }]

/// Keyed list index.
export fn expAt(n: Int) -> Int { return levels[n].exp }

/// Table index.
export fn bonus(k: String) -> Int { return rates[k].bonus }

/// Map get.
export fn mapOr(k: String) -> Int { return bonusOf.get(k) ?? 7 }

/// Map membership.
export fn scored(n: Int) -> Bool { return n in scores }

/// Table key test.
export fn hasRate(k: String) -> Bool { return rates.hasKey(k) }

/// An Int8 key read at Int.
export fn smallAt(n: Int) -> Int { return smalls[n].exp }

/// An Int8 key read at Int16, closed by a default.
export fn smallOr(n: Int16) -> Int { return smalls.get(n)?.exp ?? 0 }

emit cpp { out: "@features/a" }
emit ts { out: "@features/a/a.ts" }
`

// CONFORMANCE.md §6.2's integer and String rows (DECISIONS 531 (D-KEYREAD)): the first and last keys read by join the candidates; "no element" is E4002, the default, false.
func TestKeyCandidates(t *testing.T) {
	w := newWorld(t, "a/a.canon", keysSrc)
	filledWith(t, w, &reference{w: w})
	for _, c := range []struct {
		name string
		want []string
	}{
		{"expAt", []string{
			"| -9223372036854775808 -> - [NOKEY] / - [TSINT]", "| -1 -> - [NOKEY] / - [NOKEY]", "| 0 -> - [NOKEY] / - [NOKEY]",
			"| 1 -> - [NOKEY] / - [NOKEY]", "| 5 -> 50 [] / 50 []", "| 12 -> 120 [] / 120 []",
			"| 9223372036854775807 -> - [NOKEY] / - [TSINT]",
		}},
		{"bonus", []string{`|  -> - [NOKEY] / - [NOKEY]`, `| basic -> 1 [] / 1 []`, `| epic -> 9 [] / 9 []`}},
		{"mapOr", []string{`|  -> 7 [] / 7 []`, `| c -> 3 [] / 3 []`, `| x -> 1 [] / 1 []`}},
		{"scored", []string{
			"| -9223372036854775808 -> false [] / - [TSINT]", "| -1 -> false [] / false []", "| 0 -> false [] / false []",
			"| 1 -> false [] / false []", "| 30 -> true [] / true []", "| 40 -> true [] / true []",
			"| 9223372036854775807 -> false [] / - [TSINT]",
		}},
		{"hasRate", []string{`|  -> false [] / false []`, `| basic -> true [] / true []`, `| epic -> true [] / true []`}},
	} {
		fn, _ := w.fn(t, "a", "", c.name)
		if got, want := text(fn.Vectors), coded(c.want...); got != want {
			t.Errorf("%s's vectors%s\nwant%s", c.name, got, want)
		}
	}
}

// CONFORMANCE.md §6.2 (DECISIONS 531): a key never narrowed: the parameter's type range, outside an Int8 key type, finds no element.
func TestKeyOutsideKeyType(t *testing.T) {
	w := newWorld(t, "a/a.canon", keysSrc)
	filledWith(t, w, &reference{w: w})
	for _, c := range []struct {
		name string
		want []string
	}{
		{"smallAt", []string{
			"| -9223372036854775808 -> - [NOKEY] / - [TSINT]", "| -100 -> 1 [] / 1 []", "| -1 -> - [NOKEY] / - [NOKEY]",
			"| 0 -> - [NOKEY] / - [NOKEY]", "| 1 -> - [NOKEY] / - [NOKEY]", "| 100 -> 2 [] / 2 []",
			"| 9223372036854775807 -> - [NOKEY] / - [TSINT]",
		}},
		{"smallOr", []string{
			"| -32768 -> 0 [] / 0 []", "| -100 -> 1 [] / 1 []", "| -1 -> 0 [] / 0 []", "| 0 -> 0 [] / 0 []",
			"| 1 -> 0 [] / 0 []", "| 100 -> 2 [] / 2 []", "| 32767 -> 0 [] / 0 []",
		}},
	} {
		fn, _ := w.fn(t, "a", "", c.name)
		if got, want := text(fn.Vectors), coded(c.want...); got != want {
			t.Errorf("%s's vectors%s\nwant%s", c.name, got, want)
		}
	}
}

const keyShapesSrc = `/// Keys.
package a

/// A level row.
record Level {
  /// Its level.
  level: Int
  /// Its exp.
  exp: Int
}

/// Rows keyed by level.
let levels: [Level] keyed by level = [{ level: 5, exp: 50 }, { level: 9, exp: 90 }, { level: 12, exp: 120 }]

/// An optional key.
export fn optExp(n: Int?) -> Int { return levels.get(n ?? 0)?.exp ?? -1 }

/// A list's first element as the key.
export fn firstExp(ns: [Int](..=1)) -> Int { return if ns.len() == 0 { 0 } else { levels[ns[0]].exp } }

emit cpp { out: "@features/a" }
`

// CONFORMANCE.md §6.2's `T?` and `[T]` rows (DECISIONS 531): T's candidates, after none or as one-element lists, hold the keys as reads.
func TestKeyCandidatesOptionalAndList(t *testing.T) {
	w := newWorld(t, "a/a.canon", keyShapesSrc)
	filledWith(t, w, &reference{w: w})
	opt, _ := w.fn(t, "a", "", "optExp")
	want := " | none\n | -9223372036854775808\n | -1\n | 0\n | 1\n | 5\n | 12\n | 9223372036854775807"
	if got := inputs(opt.Vectors); got != want {
		t.Errorf("optExp's vectors\n%s\nwant\n%s", got, want)
	}
	if got := text(nth(opt.Vectors, 5)); got != "\n  | 5 -> 50 [] / - []" {
		t.Errorf("optExp at a key%s, want 50", got)
	}
	list, _ := w.fn(t, "a", "", "firstExp")
	got := inputs(list.Vectors)
	for _, l := range []string{" | [5]", " | [12]"} {
		if !strings.Contains(got, l+"\n") {
			t.Errorf("firstExp's vectors lack%s:\n%s", l, got)
		}
	}
	if strings.Contains(got, " | [9]") {
		t.Errorf("firstExp takes a key neither first nor last:\n%s", got)
	}
}

// DOCTRINE §5: two runs give the same key candidates in the same order.
func TestKeyCandidatesDeterministic(t *testing.T) {
	var runs [2]string
	for i := range runs {
		w := newWorld(t, "a/a.canon", keysSrc)
		filledWith(t, w, &reference{w: w})
		for _, name := range []string{"expAt", "bonus", "mapOr", "scored", "hasRate", "smallAt", "smallOr"} {
			fn, _ := w.fn(t, "a", "", name)
			runs[i] += name + text(fn.Vectors) + "\n"
		}
	}
	if runs[0] != runs[1] {
		t.Errorf("two runs differ:\n%s\nvs\n%s", runs[0], runs[1])
	}
}
