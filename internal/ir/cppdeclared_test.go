package ir_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// declaredCase is a package and the names its cpp emit declares for enum members and constants.
type declaredCase struct {
	name, src string
	want      []string
}

var declaredCases = []declaredCase{
	{"members and constants sorted by name", `package a

/// Kinds.
enum Kind { B, A }

/// A limit.
const MAX = 3

` + definesEmit, []string{"A", "B", "MAX"}},
	{"renamed members and constants are not listed", `package a

/// Kinds.
enum Kind { A @cpp(name: "Alpha"), B }

/// A limit.
@cpp(name: "Top")
const MAX = 3

` + definesEmit, []string{"B"}},
	{"reserved words get an underscore", `package a

/// Kinds.
enum Kind { new }

` + definesEmit, []string{"new_"}},
	{"a bulk constant's elements table is listed with it (DECISIONS 551)", `package a

/// Primes.
const PRIMES = [2, 3, 5, 7, 11, 13, 17, 19, 23]

` + definesEmit, []string{"PRIMES", "kPRIMESElems"}},
	{"a renamed bulk constant lists neither (DECISIONS 551)", `package a

/// Primes.
@cpp(name: "FIRSTS")
const PRIMES = [2, 3, 5, 7, 11, 13, 17, 19, 23]

` + definesEmit, nil},
	{"no cpp emit, no names", `package a

/// Kinds.
enum Kind { A }

emit json { out: "out/" }
`, nil},
}

// CODEGEN.md 7.9, API.md §5.7: CppDeclaredNames lists the cpp names of enum members and constants that @cpp(name:) does not rename, sorted; a package without a cpp emit has none.
func TestCppDeclaredNames(t *testing.T) {
	for _, c := range declaredCases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte(c.src))
			w.calls = w.fixtureCalls
			pkgs := w.build(t)
			if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
				t.Fatalf("must be clean:\n%s", out)
			}
			var got []string
			for _, d := range ir.CppDeclaredNames(pkgs[0]) {
				got = append(got, d.Name)
				if (d.Const == nil) == (d.Member == nil) || d.Member != nil && d.Enum == nil {
					t.Errorf("%s: %+v names neither a member of an enum nor a constant", d.Name, d)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("declared %v, want %v", got, c.want)
			}
		})
	}
}

// codedTableSrc is a package with a coded stable table and a table of no code.
const codedTableSrc = `package a

/// A status.
record Status {
  /// Its code.
  code: Int @stable
}

/// A plain row.
record Plain {
  /// Its size.
  size: Int
}

/// The statuses.
let statuses: stable table Status = {
  open { code: 1 }
  done { code: 2 }
}

/// The plain rows.
let plains: table Plain = {
  one { size: 1 }
}

` + definesEmit

// CODEGEN.md 5.3, 7.9: CppDeclaredNames lists the id members of a coded stable table, named for its let, and none of a table of no code.
func TestCppDeclaredNamesCodedTable(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(codedTableSrc))
	w.add(t, "a.statuses.json", []byte(`{ "open": { "code": 1 }, "done": { "code": 2 } }`))
	w.add(t, "a.plains.json", []byte(`{ "one": { "size": 1 } }`))
	pkgs := w.build(t)
	var got []string
	for _, d := range ir.CppDeclaredNames(pkgs[0]) {
		if d.Table == nil || d.Table.Name != "statuses" {
			t.Errorf("%s: %+v is no id of statuses", d.Name, d)
		}
		got = append(got, d.Name)
	}
	if want := []string{"done", "open"}; !slices.Equal(got, want) {
		t.Errorf("declared %v, want %v", got, want)
	}
}
