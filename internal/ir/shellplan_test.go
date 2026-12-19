package ir_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// shellVarKinds and shellKeyForms name a plan's kinds in a test's rows.
var (
	shellVarKinds = map[ir.ShellVarKind]string{
		ir.ShellScalar: "scalar", ir.ShellIndexed: "indexed", ir.ShellAssoc: "assoc",
		ir.ShellKeys: "keys", ir.ShellLen: "len", ir.ShellRetired: "retired",
	}
	shellKeyForms = map[ir.ShellKeyForm]string{
		ir.ShellKeyNone: "", ir.ShellKeyEntry: "/entry", ir.ShellKeyField: "/field", ir.ShellKeyMap: "/map",
	}
)

// shellPlan builds package a from files and returns the plan of its emit of target, with the build's findings.
func shellPlan(t *testing.T, target ir.Target, files map[string]string) (*ir.ShellPlan, string) {
	t.Helper()
	w := newWorld(t)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		w.add(t, name, []byte(files[name]))
	}
	for _, p := range w.build(t) {
		for _, e := range p.Emits {
			if p.Name == "a" && e.Target == target {
				return ir.PlanShellNames(p, e), w.findings(t)
			}
		}
	}
	t.Fatalf("package a has no emit of target %d:\n%s", target, w.findings(t))
	return nil, ""
}

// shellVarLines are a plan's vars, one line each: name, kind, key form, outer and inner positions.
func shellVarLines(pl *ir.ShellPlan) []string {
	var out []string
	for _, d := range pl.Decls {
		for _, v := range d.Vars {
			out = append(out, fmt.Sprintf("%s %s%s %v %v %s", v.Name, shellVarKinds[v.Kind], shellKeyForms[v.Key], v.Outer, v.Inner, v.Origin))
		}
	}
	return out
}

// cfgProgram is ADR-0029 §4.2's worked case: a record of a scalar and an optional list of records, one of them optional.
const cfgProgram = `package a

/// Its TLS.
record Tls {
  /// The certificate.
  cert: String
}

/// A host.
record Host {
  /// Its name.
  name: String
  /// Its TLS.
  tls: Tls?
}

/// The configuration.
record Cfg {
  /// The port.
  port: Int
  /// The hosts.
  hosts: [Host]?
}

/// The configuration.
let cfg: Cfg = { port: 1 }

emit bash { out: "out/a.sh" }
`

// SHELL.md SH-07, SH-08, SH-11, SH-14 (ADR-0029 §4.2's worked case): four vars in file order, Outer to the collection, Inner from its element to the leaf.
func TestPlanShellNamesWorkedCase(t *testing.T) {
	pl, out := shellPlan(t, ir.TargetBash, map[string]string{"a/a.canon": cfgProgram})
	want := []string{
		"CFG_PORT scalar [0] [] cfg.port",
		"CFG_HOSTS_LEN len [1] [] cfg.hosts",
		"CFG_HOSTS_NAME indexed [1] [0] cfg.hosts.name",
		"CFG_HOSTS_TLS_CERT indexed [1] [1 0] cfg.hosts.tls.cert",
	}
	if got := shellVarLines(pl); !slices.Equal(got, want) {
		t.Errorf("vars:\n%s\nwant\n%s\nfindings:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), out)
	}
	if len(pl.Decls) != 1 || pl.Decls[0].Value == nil || pl.Decls[0].Value.Name != "cfg" || pl.Decls[0].Const != nil {
		t.Errorf("decls %+v", pl.Decls)
	}
}

// shellFormRow is one program's emit and the vars its plan must hold.
type shellFormRow struct {
	name   string
	target ir.Target
	src    string
	want   []string
}

// shellFormRows hold SH-04's selection and order, SH-08's records and inputs, SH-11's collections and SH-14's names.
var shellFormRows = []shellFormRow{
	{name: "SH-04: consts first, each by declaration order; the prefix as written (SH-03, SH-14)", target: ir.TargetBash, src: `package a

/// The port.
let port: Int = 1

/// The most.
const MAX_QUESTS = 3

/// The skew.
const clockSkew = 30s

emit bash { out: "out/a.sh", prefix: "RS_" }
`, want: []string{"RS_MAX_QUESTS scalar [] [] MAX_QUESTS", "RS_CLOCK_SKEW scalar [] [] clockSkew", "RS_PORT scalar [] [] port"}},
	{name: "SH-04: values in its order, naming a const", target: ir.TargetEnv, src: `package a

/// The port.
let port: Int = 1

/// The other.
let other: Int = 2

/// The most.
const MAX = 3

emit env { out: "out/a.env", values: [port, MAX] }
`, want: []string{"PORT scalar [] [] port", "MAX scalar [] [] MAX"}},
	{name: "SH-11: a list of scalars writes _LEN then its array", target: ir.TargetBash, src: `package a

/// The numbers.
let xs: [Int?] = []

emit bash { out: "out/a.sh" }
`, want: []string{"XS_LEN len [] [] xs", "XS indexed [] [] xs"}},
	{name: "SH-11: a map writes _KEYS then its associative array, keyed by the map's key", target: ir.TargetBash, src: `package a

/// The weights.
let weights: {String: Int} = {}

emit bash { out: "out/a.sh" }
`, want: []string{"WEIGHTS_KEYS keys/map [] [] weights", "WEIGHTS assoc/map [] [] weights"}},
	{name: "SH-11, SH-12, SH-14: a table writes _KEYS, one array per leaf named by its wire name, then _RETIRED", target: ir.TargetBash, src: `package a

/// A potion.
record Potion {
  /// Its heal.
  heal: Int @json("nHeal")
  /// Its label.
  label: String
}

/// The potions.
let potions: table Potion = {
  small { heal: 1, label: "s" }
}

emit bash { out: "out/a.sh" }
`, want: []string{
		"POTIONS_KEYS keys/entry [] [] potions", "POTIONS_N_HEAL assoc/entry [] [0] potions.heal",
		"POTIONS_LABEL assoc/entry [] [1] potions.label", "POTIONS_RETIRED retired/entry [] [] potions",
	}},
	{name: "SH-11: a keyed list writes _KEYS and no _LEN, keyed by its key field", target: ir.TargetBash, src: `package a

/// A row.
record Row {
  /// Its key.
  id: String
  /// Its count.
  n: Int
}

/// The rows.
let rows: [Row] keyed by id = []

emit bash { out: "out/a.sh" }
`, want: []string{"ROWS_KEYS keys/field [] [] rows", "ROWS_ID assoc/field [] [0] rows.id", "ROWS_N assoc/field [] [1] rows.n"}},
	{name: "SH-08: an input field writes nothing, and a record of inputs only no name", target: ir.TargetBash, src: `package a

/// A secret.
record Gen {
  /// The key.
  apiKey: input String? from env "A_KEY"
}

/// A server.
record Server {
  /// The key.
  apiKey: input String? from env "B_KEY"
  /// The port.
  port: Int
}

/// The generator.
let gen: Gen = {}

/// The server.
let server: Server = { port: 1 }

emit bash { out: "out/a.sh" }
`, want: []string{"SERVER_PORT scalar [1] [] server.port"}},
	{name: "SH-14, SH-18: a @json(path:) field has no positional wire name: its Canon name under the record's case names it", target: ir.TargetEnv, src: `package a

/// A rule.
record Rule @json(case: snake) {
  /// The requirement.
  reqMp: Int = 0 @json(path: "legacy.reqMp")
}

/// The rule.
let rule: Rule = {}

emit env { out: "out/a.env" }
`, want: []string{"RULE_REQ_MP scalar [0] [] rule.reqMp"}},
}

// SHELL.md SH-04, SH-07, SH-08, SH-11, SH-14: each program's plan holds exactly its vars, in file order.
func TestPlanShellForms(t *testing.T) {
	for _, row := range shellFormRows {
		t.Run(row.name, func(t *testing.T) {
			pl, out := shellPlan(t, row.target, map[string]string{"a/a.canon": row.src})
			if got := shellVarLines(pl); !slices.Equal(got, row.want) {
				t.Errorf("vars:\n%s\nwant\n%s\nfindings:\n%s", strings.Join(got, "\n"), strings.Join(row.want, "\n"), out)
			}
		})
	}
}

// shellProblemRow is one program's emit and the problems its plan must hold, one line each.
type shellProblemRow struct {
	name   string
	target ir.Target
	src    string
	want   []string
}

// shellProblemKinds name a plan's problem kinds in a test's rows.
var shellProblemKinds = map[ir.GoProblemKind]string{
	ir.ShellCollision: "collision", ir.ShellNameStart: "start", ir.ShellNameChar: "char", ir.ShellReservedName: "reserved",
}

// shellProblemRows hold SH-15's, SH-16's and SH-17's problems, per target.
var shellProblemRows = []shellProblemRow{
	{name: "SH-16: two declarations give one name", target: ir.TargetBash, src: `package a

/// One.
let fooBar: Int = 1

/// Two.
let foo_bar: Int = 2

emit bash { out: "out/a.sh" }
`, want: []string{"collision FOO_BAR fooBar foo_bar"}},
	{name: "SH-16: a table's _KEYS meets a field named keys", target: ir.TargetBash, src: `package a

/// A row.
record Row {
  /// Its keys.
  keys: Int
}

/// The rows.
let n: table Row = {}

emit bash { out: "out/a.sh" }
`, want: []string{"collision N_KEYS n n.keys"}},
	{name: "SH-15: a declaration segment that starts with a digit", target: ir.TargetEnv, src: `package a

/// One.
let _1x: Int = 1

emit env { out: "out/a.env" }
`, want: []string{"start 1X _1x"}},
	{name: "SH-15: a prefix makes it a name", target: ir.TargetEnv, src: `package a

/// One.
let _1x: Int = 1

emit env { out: "out/a.env", prefix: "A_" }
`},
	{name: "SH-15: a wire name's character", target: ir.TargetBash, src: `package a

/// A rule.
record Rule {
  /// Its points.
  maxHp: Int @json("max-hp")
}

/// The rule.
let rule: Rule = { maxHp: 1 }

emit bash { out: "out/a.sh" }
`, want: []string{"char RULE_MAX-HP rule.maxHp"}},
	{name: "SH-14, SH-15: under @json(case: kebab) a @json(path:) field's name is derived like its siblings'", target: ir.TargetEnv, src: `package a

/// A rule.
record Rule @json(case: kebab) {
  /// The requirement.
  reqMp: Int = 0 @json(path: "legacy.reqMp")
}

/// The rule.
let rule: Rule = {}

emit env { out: "out/a.env" }
`, want: []string{"char RULE_REQ-MP rule.reqMp"}},
	{name: "SH-17: bash reserves HOME", target: ir.TargetBash, src: `package a

/// Home.
let home: String = "h"

/// A loader name.
let ldPreload: String = "p"

emit bash { out: "out/a.sh" }
`, want: []string{"reserved HOME home", "reserved LD_PRELOAD ldPreload"}},
	{name: "SH-17: env reserves PATH and the loaders' names, not HOME", target: ir.TargetEnv, src: `package a

/// Home.
let home: String = "h"

/// The path.
let path: String = "p"

/// A loader name.
let dyldInsertLibraries: String = "p"

emit env { out: "out/a.env" }
`, want: []string{"reserved PATH path", "reserved DYLD_INSERT_LIBRARIES dyldInsertLibraries"}},
}

// SHELL.md SH-15, SH-16, SH-17: each program's plan holds exactly its problems, in file order; a collision names the first origin, then the later.
func TestPlanShellProblems(t *testing.T) {
	for _, row := range shellProblemRows {
		t.Run(row.name, func(t *testing.T) {
			pl, out := shellPlan(t, row.target, map[string]string{"a/a.canon": row.src})
			var got []string
			for _, pr := range pl.Problems() {
				line := shellProblemKinds[pr.Kind] + " " + pr.Name
				if pr.Kind == ir.ShellCollision {
					line += " " + pr.First
				}
				got = append(got, line+" "+pr.Origin)
			}
			if !slices.Equal(got, row.want) {
				t.Errorf("problems:\n%s\nwant\n%s\nfindings:\n%s", strings.Join(got, "\n"), strings.Join(row.want, "\n"), out)
			}
		})
	}
}
