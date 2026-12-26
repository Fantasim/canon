package edit_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/project"
)

// binderLaw holds every binder of GRAMMAR.md 5.3 to 5.11, each reading what it binds.
var binderLaw = mapFS{
	"law/project.canon": file("project acme {\n  canon: \"0.2\"\n  languages: [en, fr]\n}\n"),
	"law/v/v.canon":     file("/// V.\npackage v\n\n/// Lent.\nlet lent: Int = 1\n\n/// Aliased.\nconst NAMED = 2\n"),
	"law/b/b.canon": file(`/// B.
package b

import v { lent }
import v as w

/// Kind.
enum Kind { one, two }

/// Shape, a case's fields and a method.
variant Shape {
  /// Box.
  box {
    /// Side.
    side: Int = 1
    /// Area reads the side.
    area: Int = side
  }
  /// Dot.
  dot
  /// A method and its parameter.
  fn by(self, times: Int) -> Int { return times }
}

/// Of, a type's parameter.
type Of(k: Kind) = match k {
  one => Int
  two => String
}

/// Par, a record's parameter, its fields, a check and a method.
record Par(p: Kind) {
  /// First.
  first: Int = 1
  /// Second reads a field, third a parameter.
  second: Int = first
  /// Third.
  third: Kind = p
  /// Fourth, a refinement's it.
  fourth: Int where it > 0 = 1
  check first > 0 else "{first}"
  /// A method and its parameter.
  fn sum(self, more: Int) -> Int { return first + more }
}

/// Row.
record Row {
  /// N.
  n: Int = 0
}

/// Rows.
let rows: table Row = { a { n: 1 } }

/// Held, a dependent map's binder.
record Held {
  /// M.
  m: {r in rows: Int} = { a: 1 }
}

/// Xs.
let xs: [Int] = [1, 2]

/// M.
let m: {String: Int} = { "a": 1 }

/// A for's variables, a comprehension's let and if.
let list: [Int] = [y for i, x in m let y = x + i.len() if y > 0]

/// A map comprehension's variables.
let map: {String: Int} = { (key): val for key, val in m }

/// A lambda's parameter, alone and in parentheses.
let mapped: [Int] = xs.map(z => z + lent).map((q) => q + w.NAMED)

/// A match's binder.
let side: Int = match shape {
  box(b) => b.side
  dot => 0
}

/// Shape.
let shape: Shape = box {}

/// A function's parameters, let, var, for and match statement.
fn f(a: Int, c: Shape) -> Int {
  let d: Int = a
  var e: Int = d
  for g, h in m {
    e = e + g.len() + h
  }
  match c {
    box(j) => {
      e = e + j.side
    }
    dot => {}
  }
  return e
}

/// A check's let.
check {
  for l in xs {
    if l < 0 {
      fail(l, "{l}")
    }
  }
}

test "a test's let" {
  let o: Int = f(1, shape)
  expect o == 4
}

view Row {
  title "Row {n}"
}
`),
	"law/b/dev.layer.canon": file("package b\nlayer dev\n\namend list {\n  [0]: [s for s in xs][0]\n}\n"),
	"law/b/fr.canon":        file("package b\ntranslation fr\n\nRow.title \"Rang {n}\"\n"),
}

// scopingNodes are the nodes that give binderLaw's names, one for each binder's place in the grammar.
const scopingNodes = "Block BraceLit DepMapType FnDecl ForStmt LambdaExpr ListComp MatchArm RecordBody RecordDecl StmtArm TypeDecl VariantDecl"

// GRAMMAR.md 5.3 to 5.11, TYPES.md 3.3; DECISIONS 798: scopeNames gives every name the checker declares in a scope, so a word a
// scope may name is found by the text alone, whether or not its package is analyzed: on each binder of the grammar, and on the
// examples.
func TestScopeNamesEveryBinder(t *testing.T) {
	t.Parallel()
	law, err := buildOpen(binderLaw)
	if err != nil {
		t.Fatal(err)
	}
	dir, roots := exampleRoots(t)
	all, err := build.Open(project.OS(), dir, build.Options{Roots: roots})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		s     fixture
		nodes string
		words int
	}{
		{"the grammar's binders", analyze(t, law, nil, true), scopingNodes, 40},
		{"the examples", analyze(t, all, nil, false), "", 1000},
	} {
		missing, met := edit.UnboundNames(c.s.Snapshot)
		if len(missing) > 0 {
			t.Errorf("TYPES.md §3.3, %s: no node gives\n%s", c.name, strings.Join(missing, "\n"))
		}
		for _, kind := range strings.Fields(c.nodes) {
			if met[kind] == 0 {
				t.Errorf("GRAMMAR.md §5, %s: no name of a %s: %v", c.name, kind, met)
			}
		}
		unscoped, read := edit.UnscopedWords(c.s.Snapshot)
		if len(unscoped) > 0 || read < c.words {
			t.Errorf("DECISIONS 798, %s: %d words read, no name found by the text for\n%s", c.name, read, strings.Join(unscoped, "\n"))
		}
	}
}

// entryWords spells the entry solo as a value, as the key of a map whose keys are refs, computed or not, and as the field of
// literals of no map: a record without it, a value of no literal's type.
const entryWords = `package d

record Wave {}

let waves: table Wave = { solo {} }

enum Kind { ka, kb }

type Pd(k: Kind) = match k {
  ka => ref waves
  kb => String
}

record Dp {
  k: Kind = ka
  m: {Pd(k): Int} = {}
}

let value: ref waves = solo

let map: {ref waves: Int} = { solo: 1 }

let dep: Dp = { m: { solo: 1 } }

let field: Dp = { solo: 1 }

let number: Int = { solo: 1 }
`

// TYPES.md 4.1, 11.4; DECISIONS 798: a word is read as an entry where a ref is expected, a map's key too, and never as the field of a
// literal that is no map, whatever the checker says of that literal.
func TestBareWordNamesEntry(t *testing.T) {
	t.Parallel()
	p, err := buildOpen(mapFS{"law/project.canon": file("project acme {\n  canon: \"0.2\"\n}\n"), "law/d/d.canon": file(entryWords)})
	if err != nil {
		t.Fatal(err)
	}
	got := edit.EntryWords(analyze(t, p, nil, false).Snapshot, "solo")
	if want := []string{"d/d.canon:19:24", "d/d.canon:21:31", "d/d.canon:23:22"}; !slices.Equal(got, want) {
		t.Errorf("DECISIONS 798: solo is read as an entry at %v, want %v", got, want)
	}
}
