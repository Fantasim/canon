package tsgen_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const narrowHead = `/// Comparisons TypeScript could narrow.
package a

/// A tone.
enum Tone { soft, loud, mid }

/// A rank.
enum Rank ordered { low, high }

/// A loot.
variant Loot {
  /// Coins.
  coin {
    /// How many.
    amount: Int
  }
  /// A gem.
  gem {
    /// Its carats.
    carats: Int
  }
}

/// A chest.
record Chest {
  /// Its loot.
  loot: Loot

  /// An extra, maybe.
  extra: Int?

  /// Matches the kind, returns early, matches it again.
  export fn twice(self, x: Int) -> Int {
    var total = x
    match loot {
      coin(_) => {
        return total
      }
      _ => {
        total += 1
      }
    }
    match loot {
      coin(_) => {
        total += 100
      }
      gem(_) => {
        total += 2
      }
    }
    return total
  }

  /// Tests the kind after an early return on it, twice in one condition, and compares two tests and a default with literals.
  export fn kinds(self, x: Int) -> Int {
    if loot is coin { return 1 }
    if loot is coin { return 2 }
    if loot is gem and loot is coin { return 3 }
    if (loot is gem) == (loot is coin) { return 4 }
    if (loot is gem) != true { return 5 }
    if (extra ?? 5) == 6 { return 6 }
    if (extra ?? 5) != (extra ?? 6) { return 7 }
    return x
  }
}

`

const narrowTail = "\ntest \"chest\" {\n  let c: Chest = { loot: gem { carats: 1 } }\n  expect c.twice(1) == 4\n  expect c.kinds(1) == 7\n}\n\nemit ts { out: \"@features/a/a.ts\" }\n"

// narrowType is a type of the sweep: its Canon name, two different literals, and the enum's member names when it has them.
type narrowType struct {
	name, one, two string
	members        []string
}

var narrowTypes = []narrowType{
	{"Int", "5", "6", nil},
	{"Bool", "true", "false", nil},
	{"Tone", "Tone.soft", "Tone.loud", []string{"soft", "loud", "mid"}},
	{"Float", "1.5", "2.5", nil},
	{"Float32", "1.5", "2.5", nil},
	{"String", `"a"`, `"b"`, nil},
	{"Duration", "1s", "2s", nil},
}

// narrowKind is how an operand is made: the declaration lines before the comparison, and the operand's text ({T} the type, {1} its first literal, {2} its second).
type narrowKind struct {
	name, decl, operand string
}

var narrowKinds = []narrowKind{
	{"param", "", "p"},
	{"let", "let a = p\n", "a"},
	{"typedlet", "let a: {T} = p\n", "a"},
	{"var", "var a = p\n", "a"},
	{"typedvar", "var a: {T} = {1}\n", "a"},
	{"varlit", "var a = {1}\n", "a"},
	{"literal", "", "{1}"},
	{"call", "", "same{T}(p, x)"},
	{"assigned", "var a = {1}\na = {2}\n", "a"},
	{"letlit", "let a = {1}\n", "a"},
	{"typedletlit", "let a: {T} = {1}\n", "a"},
}

// narrowFloat32Kinds are the operands only a Float32 makes: a width conversion of a local TypeScript types as a literal (a Float32 widened, a Float rounded by Float32(...)) and of a parameter (DECISIONS 534 (D-F32ARITH)).
var narrowFloat32Kinds = []narrowKind{
	{"widenedlit", "let a: Float32 = {1}\n", "Float(a)"},
	{"widenedvar", "var a: Float32 = {1}\n", "Float(a)"},
	{"widenedparam", "", "Float(p)"},
	{"roundedlit", "let a: Float = {1}\n", "Float32(a)"},
	{"roundedparam", "let a: Float = p\n", "Float32(a)"},
}

// narrowFloat32Lines are the comparisons only Float32 literals make: a Float32 literal against another, bare and in a mixed pair with a Float, where the literal stays bare (DECISIONS 534 (D-F32ARITH));
var narrowFloat32Lines = []string{
	"if Float32({1}) == {2} { return 21 }",
	"if Float32({1}) != Float32({2}) { return 22 }",
	"if Float32(0.1) == Float32(0.2) { return 23 }",
	"if Float32(0.1) == Float(p) { return 24 }",
	"if Float(p) != Float32(0.1) { return 25 }",
	"if (Float32(0.1) + Float32(0.2)) == Float32({1}) { return 26 }",
}

// narrowKindsOf are the operand kinds of a type: the common ones, and a Float32's own.
func narrowKindsOf(ty narrowType) []narrowKind {
	if ty.name == "Float32" {
		return append(slices.Clone(narrowKinds), narrowFloat32Kinds...)
	}
	return narrowKinds
}

// narrowLiteralLine is a comparison where a literal meets another literal, or an expression whose every result is a literal ({1}, {2} the type's literals, t a Tone parameter); numbers marks a line that is valid for Int and Float too, whose two untyped literals compared are E3008 (TYPES.md §5.3).
type narrowLiteralLine struct {
	line    string
	numbers bool
}

var narrowLiteralLines = []narrowLiteralLine{
	{"if {1} == {2} { return 1 }", false},
	{"if {1} != {2} { return 2 }", false},
	{"if ({2}) == ({1}) { return 3 }", false},
	{"if {1} == {1} { return 4 }", false},
	{"if p == {1} {\n  if {1} != {2} { return 5 }\n  if {2} == {1} { return 6 }\n}", false},
	{"if (if p == {1} { {1} } else { {1} }) == {2} { return 7 }", true},
	{"if (if t == Tone.soft { {1} } else { {2} }) != (if t == Tone.loud { {2} } else { {1} }) { return 8 }", true},
	{"if (match t {\n  soft => {1}\n  _ => {1}\n}) == {2} { return 9 }", true},
}

// narrowContexts are the bodies compared: the operand against a literal, then against the parameter, after an early return on the same comparison, and inside a branch of the same comparison; {op} is the operand.
var narrowContexts = []struct{ name, body string }{
	{"eq", "if {op} == {2} { return 1 }\nif {2} == {op} { return 2 }\n"},
	{"ne", "if {op} != {2} { return 1 }\nif p != {op} { return 2 }\n"},
	{"early", "if {op} == {1} { return 1 }\nif {op} == {1} { return 2 }\nif {op} != {2} { return 3 }\n"},
	{"inside", "if {op} == {1} {\n  if {op} == {2} { return 1 }\n  if {op} != {1} { return 2 }\n}\nif {op} != {1} {\n  if {op} == {1} { return 3 }\n}\n"},
}

// narrowSource is the sweep's Canon source: one fn per type, operand kind and context, and the match forms over the enum.
func narrowSource() string {
	var b strings.Builder
	b.WriteString(narrowHead)
	for _, ty := range narrowTypes {
		fmt.Fprintf(&b, "/// Returns its argument.\nexport fn same%[1]s(v: %[1]s, x: Int) -> %[1]s { return v }\n\n", ty.name)
		for _, k := range narrowKindsOf(ty) {
			for _, c := range narrowContexts {
				b.WriteString(narrowFn(ty, k, c.name, c.body))
			}
		}
	}
	for _, ty := range narrowTypes {
		b.WriteString(narrowLiterals(ty))
	}
	b.WriteString(narrowMatches())
	b.WriteString(narrowShapes)
	b.WriteString(narrowTail)
	return b.String()
}

// indentLines indents every line two spaces.
func indentLines(s string) string {
	if s == "" {
		return ""
	}
	return "  " + strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\n", "\n  ") + "\n"
}

// narrowMatches are the match forms over the enum: a statement after an early-returning match on the same name, one inside an arm, a typed and an untyped var as the subject, and the expression form on each operand kind.
func narrowMatches() string {
	return `/// A statement match after an early return, then a match in an arm.
export fn early(t: Tone, x: Int) -> Int {
  var total = x
  match t {
    soft => {
      return total
    }
    _ => {
      total += 1
    }
  }
  match t {
    soft => {
      total += 100
    }
    loud => {
      total += 2
      match t {
        soft => {
          total += 7
        }
        loud => {
          total += 9
        }
        mid => {
          total += 11
        }
      }
    }
    mid => {
      total += 3
    }
  }
  return total
}

/// A var holding a literal is the subject.
export fn fromVar(x: Int) -> Int {
  var total = x
  var t = Tone.soft
  match t {
    soft => {
      total += 1
    }
    loud => {
      total += 2
    }
    mid => {
      total += 3
    }
  }
  var u: Tone = Tone.soft
  if u == Tone.loud {
    return 1
  }
  return total
}

/// A let holding a literal is compared.
export fn fromLet(x: Int) -> Int {
  let a = 5
  let t = Tone.soft
  let f = false
  if a == 6 or t == Tone.loud or f == true {
    return 1
  }
  return x
}

/// Match expressions on a name after a comparison, and on a literal.
export fn expr(t: Tone, x: Int) -> Int {
  if t == Tone.soft {
    return match t {
      soft => x
      _ => 0
    }
  }
  let u = Tone.loud
  return match u {
    soft => 1
    loud => x + 2
    mid => 3
  } + match Tone.soft {
    soft => 1
    _ => 2
  }
}

`
}

// narrowFiles is the sweep as the .canon file buildWorld reads.
func narrowFiles() []txtar.File {
	return []txtar.File{{Name: "a/a.canon", Data: []byte(narrowSource())}}
}

// DECISIONS 520 (D-CTLMATCH), 521 (D-CTLVAR), 522 (D-CTLFOR), 534 (D-F32ARITH: a Float32 row, whose Convert and binary32 operations are `number` calls); CONFORMANCE.md §2.2, §2.5, CODEGEN.md §5.10: no valid Canon becomes TypeScript tsc refuses. Every operand kind (parameter, let, var, typed and untyped, literal, a let holding a literal, call result, assigned) of every type (Int, Bool, an enum, Float, String, Duration) is compared with `==` and `!=`, after an early return and inside a branch of the same comparison; a literal meets the other literal of its type, bare, parenthesised, nested, and as every result of an `if` or a `match`; `not`, `and`, `or` over literals, `Float` of a literal, negated literals, one-part templates, variant tests after an early return, `??` and a match on a literal; locals take the names the module's code reads; the enum and a variant kind are matched after an early-returning match and inside an arm; both compilers, every strict flag, and the evaluator's vectors under node.
func TestNarrowingSweep(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	w := buildWorld(t, narrowFiles())
	if all, errors := w.findings(t); errors > 0 {
		t.Fatalf("the sweep does not build: %v", all)
	}
	src := t.TempDir()
	paths := writeOutputs(t, src, w.generate(t))
	strictCheck(t, tc, paths)
	runTests(t, tc, compile(t, tc, src, paths...))
}

// narrowFn is the fn comparing an operand of kind k of type ty in the context named name, whose body is the template body.
func narrowFn(ty narrowType, k narrowKind, name, body string) string {
	fill := strings.NewReplacer("{T}", ty.name, "{1}", ty.one, "{2}", ty.two)
	other := fill
	if k.name == "literal" { // meets the parameter here; narrowLiterals has a literal meet the other literal
		other = strings.NewReplacer("{T}", ty.name, "{1}", "p", "{2}", "p")
	}
	text := strings.NewReplacer("{op}", fill.Replace(k.operand)).Replace(other.Replace(body))
	return fmt.Sprintf("/// %s, %s, %s.\nexport fn %s%s%s(p: %s, x: Int) -> Int {\n%s%s  return 0\n}\n\n",
		ty.name, k.name, name, strings.ToLower(ty.name), k.name, name, ty.name, indentLines(fill.Replace(k.decl)), indentLines(text))
}

// narrowLiterals is the fn comparing literals of ty with each other, the lines an untyped number literal makes E3008 left out for Int and Float.
func narrowLiterals(ty narrowType) string {
	fill := strings.NewReplacer("{T}", ty.name, "{1}", ty.one, "{2}", ty.two)
	var body strings.Builder
	for _, l := range narrowLiteralLines {
		if l.numbers || (ty.name != "Int" && ty.name != "Float" && ty.name != "Float32") {
			body.WriteString(fill.Replace(l.line) + "\n")
		}
	}
	if ty.name == "Float32" {
		for _, l := range narrowFloat32Lines {
			body.WriteString(fill.Replace(l) + "\n")
		}
	}
	return fmt.Sprintf("/// %s literals compared with literals.\nexport fn %sLiterals(p: %s, t: Tone, x: Int) -> Int {\n%s  return x\n}\n\n",
		ty.name, strings.ToLower(ty.name), ty.name, indentLines(body.String()))
}

// narrowShapes are the other ways an expression TypeScript types as a literal meets a comparison: a negation, `and` and `or` over literals, `Float` of a literal, a negated literal, a template of one part, a match on a literal.
const narrowShapes = `/// not, and, or over literal Bools, compared and as conditions.
export fn logic(p: Bool, x: Int) -> Int {
  if (not true) == true { return 1 }
  if (not false) != true { return 2 }
  if (true and false) == true { return 3 }
  if (false or true) == false { return 4 }
  if not true { return 5 }
  if true and false { return 6 }
  if not (true or false) { return 7 }
  if p { return 8 }
  if (not p) == false { return 9 }
  if (p and true) == true { return 10 }
  return x
}

/// Float of a literal, negated literals and negated names.
export fn numbers(p: Float, x: Int) -> Int {
  let a = 1.5
  let n = 5
  if Float(5) == 6.0 { return 1 }
  if Float(5) == Float(6) { return 2 }
  if -a == -2.5 { return 3 }
  if -1.5 == p { return 4 }
  if -n == -6 { return 5 }
  if -1s == -2s { return 6 }
  if -1s != 2s { return 7 }
  return x
}

/// Locals named like the module's names a body reads: an enum's index, a helper, the globals, a fn declared later and called.
export fn shadows(r: Rank, x: Int) -> Int {
  let RankIndex = x
  let canonAdd = 2
  let Math = 3
  let String = 4
  let texts = texts("a", x)
  if r < Rank.high and "{x}" != "7" {
    return RankIndex + canonAdd + Math + String + texts + min(x, 1)
  }
  return 0
}

/// Templates whose one part is a literal or a let holding one.
export fn texts(s: String, x: Int) -> Int {
  let a = "a"
  if "{a}" == "b" { return 1 }
  if "{"a"}" == "b" { return 2 }
  if "{s}" == "{a}" { return 3 }
  if "x{a}" == "b" { return 4 }
  return x
}

/// Matches on a literal, with an arm it cannot take.
export fn onLiteral(x: Int) -> Int {
  var total = x
  match Tone.soft {
    loud => {
      total += 1
    }
    _ => {
      total += 2
    }
  }
  match true {
    false => {
      total += 4
    }
    true => {
      total += 8
    }
  }
  return total + match Tone.loud {
    soft => 16
    _ => 32
  }
}

`
