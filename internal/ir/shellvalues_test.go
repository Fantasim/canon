package ir_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/value"
)

// shellProject is a project with one root, out, for the api's check and build.
const shellProject = "project p {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n}\n"

// shellService is a valid package for both targets: constants, a record let with an optional field, and a let only bash can write.
const shellService = `package a

/// A server.
record Server {
  /// Its host.
  host: String
  /// Its port.
  port: Int
  /// Its directory.
  dir: String?
}

/// The skew.
const JWT_CLOCK_SKEW = 30s

/// The prefix.
const BEARER_PREFIX = "Bearer"

/// The server.
let server: Server = { host: "127.0.0.1", port: 8765 }

/// The tags.
let tags: [String] = ["a", "b"]

emit bash { out: "@out/a.sh" }
emit env { out: "@out/a.env", values: [JWT_CLOCK_SKEW, BEARER_PREFIX, server] }
`

// ADR-0029 §4.2: check and build through the api judge a valid emit bash and emit env without a finding and without a panic: stage E knows both words, and build indexes no per-target table past its end (a target with no generator writes no file).
func TestShellEmitsCheckAndBuild(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{"project.canon": shellProject, "a/a.canon": shellService} { //canon:unordered each file written alone
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := canon.Open(dir, canon.Options{Cache: "off"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	checked, err := p.Check(context.Background())
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if len(checked.Findings) != 0 {
		t.Errorf("check: findings %+v", checked.Findings)
	}
	built, err := p.Build(context.Background(), canon.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if built.Check == nil || len(built.Check.Findings) != 0 {
		t.Errorf("build: result %+v", built)
	}
}

// shellFindings builds package a from files and renders its findings.
func shellFindings(t *testing.T, files map[string]string) string {
	t.Helper()
	w := newWorld(t)
	for name, data := range files { //canon:unordered add order does not reach the findings, which render by package
		w.add(t, name, []byte(data))
	}
	w.build(t)
	return w.findings(t)
}

// shellValueRow is one program, its values, and how many findings of each code its build must report.
type shellValueRow struct {
	name  string
	files map[string]string
	want  map[diag.Code]int
}

// shellValueRows hold SH-25's multiplicity and its types-first rule.
var shellValueRows = []shellValueRow{
	{name: "one finding per field, at its first place", files: map[string]string{"a/a.canon": `package a

/// A row.
record Row {
  /// Its label.
  label: String
  /// Its note.
  note: String
}

/// The rows.
let rows: [Row] = []

emit bash { out: "out/a.sh" }
`, "a.rows.json": `[{"label": "a\u0000", "note": "x\u0000"}, {"label": "b\u0000", "note": "y"}]`}, want: map[diag.Code]int{diag.E8156.Def().Code: 2}},
	{name: "a key and a value of one map are two fields: _KEYS first", files: map[string]string{"a/a.canon": `package a

/// The labels.
let labels: {String: String} = {}

emit bash { out: "out/a.sh" }
`, "a.labels.json": `{"": "a\u0000", "b": "c"}`}, want: map[diag.Code]int{diag.E8156.Def().Code: 2}},
	{name: "types first: a refused field's values are not walked, its siblings' are", files: map[string]string{"a/a.canon": `package a

/// A server.
record Server {
  /// Its tags.
  tags: [String]
  /// Its note.
  note: String
}

/// The server.
let server: Server = { tags: [], note: "" }

emit env { out: "out/a.env" }
`, "a.server.json": `{"tags": ["a$b"], "note": "c#d"}`}, want: map[diag.Code]int{diag.E8019.Def().Code: 1, diag.E8156.Def().Code: 1}},
	{name: "a none writes nothing to judge", files: map[string]string{"a/a.canon": `package a

/// A server.
record Server {
  /// Its note.
  note: String?
}

/// The server.
let server: Server? = none

/// Another.
let other: Server = {}

emit env { out: "out/a.env" }
`, "a.server.json": `null`, "a.other.json": `{}`}, want: map[diag.Code]int{}},
}

// SHELL.md SH-25: one finding per field at its first place, a key's at the _KEYS array; none under a type refusal, whose siblings are still walked.
func TestShellValueFindings(t *testing.T) {
	for _, row := range shellValueRows {
		t.Run(row.name, func(t *testing.T) {
			out := shellFindings(t, row.files)
			for code, n := range row.want { //canon:unordered each code counted alone
				if got := strings.Count(out, "["+string(code)+"]"); got != n {
					t.Errorf("%s: %d findings, want %d:\n%s", code, got, n, out)
				}
			}
			if total := strings.Count(out, "error[") + strings.Count(out, "warning["); total != sumCounts(row.want) {
				t.Errorf("%d findings, want %d:\n%s", total, sumCounts(row.want), out)
			}
		})
	}
}

func sumCounts(m map[diag.Code]int) int {
	n := 0
	for _, c := range m { //canon:unordered a sum
		n += c
	}
	return n
}

// bigShell is a package whose constant writes fields lists of n elements, and an extra list of one element when one is true: a bash file of fields×n (+1) element assignments.
func bigShell(fields, n int, one bool) string {
	var b strings.Builder
	b.WriteString("package a\n\n/// Many lists.\nrecord Big {\n")
	var lit []string
	for i := range fields {
		b.WriteString("  /// A list.\n  f" + strconv.Itoa(i) + ": [Int]\n")
		lit = append(lit, "f"+strconv.Itoa(i)+": L")
	}
	if one {
		b.WriteString("  /// One more.\n  extra: [Int]\n")
		lit = append(lit, "extra: [0]")
	}
	b.WriteString("}\n\n/// A list.\nconst L = [" + strings.TrimSuffix(strings.Repeat("0, ", n), ", ") + "]\n\n")
	b.WriteString("/// The lists.\nconst BIG = Big { " + strings.Join(lit, ", ") + " }\n\nemit bash { out: \"out/a.sh\", values: [BIG] }\n")
	return b.String()
}

// SHELL.md SH-25: W8032 when a bash file writes more than 100,000 element assignments, once, at the target word; exactly 100,000 is no warning.
func TestW8032Threshold(t *testing.T) {
	code := "[" + string(diag.W8032.Def().Code) + "]"
	if out := shellFindings(t, map[string]string{"a/a.canon": bigShell(50, 2000, false)}); strings.Contains(out, code) || !strings.HasPrefix(out, noFindings) {
		t.Errorf("100,000 element assignments are no warning:\n%s", out)
	}
	out := shellFindings(t, map[string]string{"a/a.canon": bigShell(50, 2000, true)})
	if strings.Count(out, code) != 1 || !strings.Contains(out, "100001") {
		t.Errorf("100,001 element assignments are one %s:\n%s", code, out)
	}
}

// ADR-0029 §4.2 (the ruling on F27): a bash or env emit writes no $ key, so a package whose only emits are bash and env precomputes no stored fn.
func TestShellEmitsDoNotPrecompute(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte("package a\n\n/// The rate.\nexport fn rate() -> Int { return 3 }\n\n/// The port.\nconst PORT = 1\n\nemit bash { out: \"out/a.sh\" }\nemit env { out: \"out/a.env\" }\n"))
	calls := 0
	w.calls = func(check.Object, value.Value, []value.Value) (value.Value, bool) {
		calls++
		return &value.Int{V: 3}, true
	}
	w.build(t)
	if calls != 0 {
		t.Errorf("stage E called %d stored fns for a package with no emit that writes them:\n%s", calls, w.findings(t))
	}
}

// depOwn is package a with its own dependent type F, whose branch b is a record, and the declarations given.
func depOwn(decls string) string {
	return "package a\n\n/// A kind.\nenum K { a, b }\n\n/// A pair.\nrecord Two {\n  /// The first.\n  x: Int\n}\n\n" +
		"/// The value's type.\ntype F(k: K) = match k {\n  a => Int\n  _ => Two\n}\n\n/// A row.\nrecord R {\n  /// Its kind.\n  k: K\n  /// Its value.\n  v: F(k)\n}\n\n" + decls
}

// SHELL.md SH-09 (the ruling on IR-SHPLAN's review): E8017 judges the dependent types a selected declaration reaches, at that declaration, once per type per emit: none for a type no selected declaration holds, as under emit json.
func TestShellDependentBranches(t *testing.T) {
	code := "[" + string(diag.E8017.Def().Code) + "]"
	for _, c := range []struct {
		name, decls string
		want        int
	}{
		{"an unused type", "/// The port.\nlet port: Int = 1\n\nemit bash { out: \"out/a.sh\" }\n", 0},
		{"two declarations of one type", "/// One.\nlet one: R = { k: a, v: 1 }\n\n/// Two.\nlet two: R = { k: a, v: 1 }\n\nemit bash { out: \"out/a.sh\" }\n", 1},
		{"two emits give it alike, once (CODEGEN.md §2.1)", "/// One.\nlet one: R = { k: a, v: 1 }\n\nemit bash { out: \"out/a.sh\" }\nemit env { out: \"out/a.env\" }\n", 1},
	} {
		out := shellFindings(t, map[string]string{"a/a.canon": depOwn(c.decls)})
		if got := strings.Count(out, code); got != c.want || strings.Count(out, "error[") != c.want {
			t.Errorf("%s: %d findings of %s, want %d and nothing else:\n%s", c.name, got, code, c.want, out)
		}
		if c.want > 0 && !strings.Contains(out, "a/a.canon:27:") {
			t.Errorf("%s: %s belongs at the first selecting declaration (line 27):\n%s", c.name, code, out)
		}
	}
}

// SHELL.md SH-13: E8151 shell names the refused part, its path and its own type, not the declaration's.
func TestShellE8151NamesPart(t *testing.T) {
	out := shellFindings(t, map[string]string{"a/a.canon": "package a\n\n/// A rule.\nrecord Rule {\n  /// Its tag.\n  tag: String\n  /// The allowed span.\n  span: Range?\n}\n\n/// The rule.\nlet rule: Rule = { tag: \"t\" }\n\nemit env { out: \"out/a.env\" }\n"})
	if !strings.Contains(out, "value rule.span of type Range has no form") {
		t.Errorf("the finding must name the part rule.span and its type Range:\n%s", out)
	}
}
