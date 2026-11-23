package conform_test

import "testing"

const resultSrc = `/// A.
package a

/// A tone.
enum Tone { warm, cold }

/// A variant.
variant Shape {
  /// A dot.
  dot
  /// A line.
  line {
    /// N.
    n: Int
  }
}

/// Rich holds structures.
record Rich {
  /// Field.
  xs: [Int]
  /// Field.
  m: {String: Int}
  /// Field.
  s: Shape
}

/// WithBig holds a bigint.
record WithBig {
  /// Field.
  b: Int @ts(bigint)
}

/// Inner is a record.
record Inner {
  /// Field.
  d: Duration
}

/// Plain is a plain record.
record Plain {
  /// Field.
  n: Int
  /// Field.
  t: Tone
  /// Field.
  f: Float32?
  /// Field.
  inner: Inner
}

/// The richOf lookup.
export fn richOf(n: Int(1..=2)) -> Rich { return { xs: [n], m: {}, s: dot } }
/// The litOf lookup.
export fn litOf(n: Int(1..=3)) -> Tone | "other" { return "other" }
/// The withBig lookup.
export fn withBig(n: Int(0..=1)) -> WithBig { return { b: n } }
/// The listOf lookup.
export fn listOf(n: Int(1..=2)) -> [Int] { return [n] }
/// The scalarOf lookup.
export fn scalarOf(n: Int(1..=2)) -> Int { return n }
/// The toneOf lookup.
export fn toneOf(n: Int(1..=2)) -> Tone { return warm }
/// The optOf lookup.
export fn optOf(n: Int(1..=2)) -> Int? { return n }
/// The spanOf lookup.
export fn spanOf(n: Int(1..=2)) -> Duration { return 1s }
/// The halfOf lookup.
export fn halfOf(n: Int(1..=2)) -> Float32 { return 1.5 }
/// The plainOf lookup.
export fn plainOf(n: Int(1..=2)) -> Plain { return { n: n, t: warm, f: none, inner: { d: 1s } } }

emit ts { out: "@features/a/a.ts" }
`

// CONFORMANCE.md §7.2, DECISIONS 594: a lookup gets vectors only when its result has a §7.2 form.
func TestLookupResultForms(t *testing.T) {
	w := newWorld(t, "a/a.canon", resultSrc)
	filledWith(t, w, &reference{w: w})
	for _, c := range []struct {
		name string
		want bool
	}{
		{"richOf", false}, {"litOf", false}, {"withBig", false}, {"listOf", false},
		{"scalarOf", true}, {"toneOf", true}, {"optOf", true}, {"spanOf", true}, {"halfOf", true}, {"plainOf", true},
	} {
		fn, _ := w.fn(t, "a", "", c.name)
		if got := len(fn.Vectors) > 0; got != c.want {
			t.Errorf("%s: vectors %v, want %v", c.name, got, c.want)
		}
	}
}

const refResultSrc = `/// A.
package a

/// An item.
record Item {
  /// Its id.
  id: String
  /// Its weight.
  w: Int
}

/// A big item.
record Big {
  /// Its id.
  id: Int @ts(bigint)
  /// Its weight.
  w: Int
}

/// The items.
let items: [Item] keyed by id = [{ id: "a", w: 1 }, { id: "b", w: 2 }]

/// The big items.
let bigs: [Big] keyed by id = [{ id: 1, w: 1 }, { id: 2, w: 2 }]

/// Holds a ref.
record Holder {
  /// Its item.
  it: ref items
}

/// The refOf lookup.
export fn refOf(n: Int(1..=2)) -> ref items { return "a" }
/// The optRefOf lookup.
export fn optRefOf(n: Int(1..=2)) -> ref items? { return "a" }
/// The holderOf lookup.
export fn holderOf(n: Int(1..=2)) -> Holder { return { it: "a" } }
/// The bigRefOf lookup.
export fn bigRefOf(n: Int(1..=2)) -> ref bigs { return 1 }

emit ts { out: "@features/a/a.ts" }
`

// CONFORMANCE.md §6.4, §7.2, DECISIONS 594: a ref result, an optional one and a record's ref field have a form; a ref into a @ts(bigint)-keyed list has none.
func TestLookupRefResultForms(t *testing.T) {
	w := newWorld(t, "a/a.canon", refResultSrc)
	filledWith(t, w, &reference{w: w})
	for name, want := range map[string]bool{"refOf": true, "optRefOf": true, "holderOf": true, "bigRefOf": false} {
		fn, _ := w.fn(t, "a", "", name)
		if got := len(fn.Vectors) > 0; got != want {
			t.Errorf("%s: vectors %v, want %v", name, got, want)
		}
	}
}

const nothingSrc = `/// A.
package a

/// An enum with no member.
enum Nothing {}

/// A tone.
enum Tone { warm, cold }

/// The empty map.
let m: {String: Nothing} = {}

/// The tones.
let tones: {String: Tone} = { "a": warm }

/// Reads the empty map.
export fn f(k: String) -> Nothing { return m[k] }

/// Calls f, so it signals the missing key too.
export fn h(k: String) -> Nothing { return f(k) }

/// Reads the tones.
export fn g(k: String) -> Tone { return tones[k] }

emit cpp { out: "@features/a" }
`

// DECISIONS 594: a fn reading by key an enum with no member gets no vector (every call signals E4002, which aborts C++); a fn calling it gets none; a sibling reading a non-empty enum keeps them.
func TestEmptyEnumKeyRead(t *testing.T) {
	w := newWorld(t, "a/a.canon", nothingSrc)
	filledWith(t, w, &reference{w: w})
	for name, want := range map[string]bool{"f": false, "h": false, "g": true} {
		fn, _ := w.fn(t, "a", "", name)
		if got := len(fn.Vectors) > 0; got != want {
			t.Errorf("%s: vectors %v, want %v", name, got, want)
		}
	}
}
