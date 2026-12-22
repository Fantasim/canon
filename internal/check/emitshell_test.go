package check_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// SHELL.md SH-01: env is a contextual word, never reserved in an emit's target position, so emit env parses.
func TestEmitEnvParses(t *testing.T) {
	set := &source.FileSet{}
	src, err := set.Add("a/a.canon", "/a/a.canon", []byte("package a\n\nemit env { out: \"app.env\" }\n"))
	if err != nil {
		t.Fatal(err)
	}
	bag := diag.NewBag(set, "a")
	f := syntax.Parse(src, syntax.FileSource, bag)
	if found := bag.Findings(); len(found) != 0 {
		t.Fatalf("emit env refused by the parser: %v", found)
	}
	if e, ok := f.Decls[0].(*syntax.EmitDecl); !ok || e.Target == nil || e.Target.Name != check.TargetEnv {
		t.Fatalf("emit env parses as %#v", f.Decls[0])
	}
}

// findingAt is one expected finding, made through the registry at a span.
type findingAt func(source.Span) *diag.Builder

// atOne, atTwo and atKind adapt the registry's constructors to findingAt.
func atOne(at func(source.Span, string) *diag.Builder, a string) findingAt {
	return func(s source.Span) *diag.Builder { return at(s, a) }
}

func atTwo(at func(source.Span, string, string) *diag.Builder, a, b string) findingAt {
	return func(s source.Span) *diag.Builder { return at(s, a, b) }
}

func atKind(option, target string, k diag.Kind) findingAt {
	return func(s source.Span) *diag.Builder { return diag.E8009.AtKind(s, option, target, k) }
}

// messages are the messages of want, each reported at a span of its own so that a finding expected twice is counted twice, sorted.
func messages(t *testing.T, want []findingAt) []string {
	t.Helper()
	set := &source.FileSet{}
	src, err := set.Add("m.canon", "/m.canon", []byte("package m\n"+strings.Repeat("\n", len(want))))
	if err != nil {
		t.Fatal(err)
	}
	bag := diag.NewBag(set, "m")
	for i, w := range want {
		w(source.Span{File: src.ID, Start: source.Pos(i), End: source.Pos(i + 1)}).Report(bag)
	}
	return findingMessages(bag.Findings())
}

// findingMessages are the messages of found, sorted.
func findingMessages(found []diag.Finding) []string {
	out := make([]string, 0, len(found))
	for _, f := range found {
		out = append(out, f.Message)
	}
	slices.Sort(out)
	return out
}

// checkPackageSource checks src as the one file of the package pkg, under proj, and returns every finding.
func checkPackageSource(t *testing.T, proj *project.Project, pkg, src string) []diag.Finding {
	t.Helper()
	set := &source.FileSet{}
	dir := strings.ReplaceAll(pkg, ".", "/")
	f, err := set.Add(dir+"/x.canon", "/"+dir+"/x.canon", []byte("package "+pkg+"\n\n"+src))
	if err != nil {
		t.Fatal(err)
	}
	bags := check.Bags{pkg: diag.NewBag(set, pkg)}
	file := syntax.Parse(f, syntax.FileSource, bags[pkg])
	check.Check(context.Background(), proj, []*syntax.File{file}, bags, literalFolder{})
	return bags[pkg].Findings()
}

// shellCase is one source and the findings check gives it.
type shellCase struct {
	name, src string
	want      []findingAt
}

// shellPort is a public const every emit below can write.
const shellPort = "/// Port.\nconst port = 8080\n\n"

// shellInputs declares records whose every field, recursively, is an input (SHELL.md SH-04, SH-08).
const shellInputs = "local record Gen {\n  key: input String? from env \"KEY\"\n}\n\nlocal record Wrap {\n  gen: Gen\n}\n\n"

// runShellCases checks each case under proj and compares its findings with want.
func runShellCases(t *testing.T, proj *project.Project, cases []shellCase) {
	t.Helper()
	for _, c := range cases {
		got := findingMessages(checkPackageSource(t, proj, "a", c.src))
		if want := messages(t, c.want); !slices.Equal(got, want) {
			t.Errorf("%s: findings\n%q\nwant\n%q", c.name, got, want)
		}
	}
}

// SHELL.md SH-01, CODEGEN.md §2.1: bash and env take out, values and prefix; once per package; options typed, each once.
func TestShellEmitOptions(t *testing.T) {
	bash, env := check.TargetBash, check.TargetEnv
	runShellCases(t, exampleProject(), []shellCase{
		{"a valid emit bash", shellPort + "emit bash { out: \"@client/config.sh\" }\n", nil},
		{"a valid emit env, a const in values", shellPort + "emit env { out: \"@client/app.env\", values: [port], prefix: \"APP_\" }\n", nil},
		{"a let and a const in values", shellPort + "/// Name.\nlet name: String = \"x\"\n\nemit bash { out: [\"@client/c.sh\", \"@web/c.sh\"], values: [name, port] }\n", nil},
		{"mode", shellPort + "emit bash { out: \"@client/c.sh\", mode: baked }\n", []findingAt{atTwo(diag.E8003.AtOption, check.OptMode, bash)}},
		{"open and namespace", shellPort + "emit env { out: \"@client/.env\", open: [port], namespace: \"a\" }\n", []findingAt{atTwo(diag.E8003.AtOption, "open", env), atTwo(diag.E8003.AtOption, check.OptNamespace, env)}},
		{"prefix twice", shellPort + "emit bash { out: \"@client/c.sh\", prefix: \"A_\", prefix: \"B_\" }\n", []findingAt{atTwo(diag.E8009.AtOptionTwice, check.OptPrefix, bash)}},
		{"two emits env", shellPort + "emit env { out: \"@client/.env\" }\nemit env { out: \"@web/.env\" }\n", []findingAt{atTwo(diag.E8002.AtOnce, "a", env)}},
		{"two emits bash", shellPort + "emit bash { out: \"@client/a.sh\" }\nemit bash { out: \"@web/a.sh\" }\n", []findingAt{atTwo(diag.E8002.AtOnce, "a", bash)}},
		{"bash without out", shellPort + "emit bash { values: [port] }\n", []findingAt{atTwo(diag.E8009.AtMissing, check.OptOut, bash)}},
		{"env without out", shellPort + "emit env { prefix: \"A_\" }\n", []findingAt{atTwo(diag.E8009.AtMissing, check.OptOut, env)}},
		{"one emit of each", shellPort + "emit bash { out: \"@client/a.sh\" }\nemit env { out: \"@client/.env\" }\n", nil},
		{"prefix interpolated", shellPort + "emit env { out: \"@client/.env\", prefix: \"A{port}\" }\n", []findingAt{func(s source.Span) *diag.Builder { return diag.E1132.At(s) }}},
		{"prefix of another kind", shellPort + "emit env { out: \"@client/.env\", prefix: 3 }\n", []findingAt{atKind(check.OptPrefix, env, diag.KindConstantString)}},
		{"prefix a name", shellPort + "emit bash { out: \"@client/c.sh\", prefix: RS }\n", []findingAt{atKind(check.OptPrefix, bash, diag.KindConstantString)}},
	})
}

// SHELL.md SH-02: the last segment of each out entry once expanded, case-sensitive.
func TestShellOutNames(t *testing.T) {
	var cases []shellCase
	for _, c := range []struct {
		target, out string
		ok          bool
	}{
		{check.TargetBash, "@client/config.sh", true},
		{check.TargetBash, "@client/x/a.b.sh", true},
		{check.TargetBash, "@client/config", false},
		{check.TargetBash, "@client/.x.sh", false},
		{check.TargetBash, "@client/.sh", false},
		{check.TargetBash, "@client/config.SH", false},
		{check.TargetBash, "@client/config.bash", false},
		{check.TargetEnv, "@client/.env", true},
		{check.TargetEnv, "@client/.env.production", true},
		{check.TargetEnv, "@client/.env.a_B-9", true},
		{check.TargetEnv, "@client/app.env", true},
		{check.TargetEnv, "@client/App.ENV", false},
		{check.TargetEnv, "@client/.x.env", false},
		{check.TargetEnv, "@client/.env.", false},
		{check.TargetEnv, "@client/.env.a.b", false},
		{check.TargetEnv, "@client/env", false},
		{check.TargetEnv, "@client/x.env.local", false},
		{check.TargetEnv, "@client/.envx", false},
	} {
		var want []findingAt
		switch {
		case c.ok:
		case c.target == check.TargetBash:
			want = []findingAt{atOne(diag.E8009.AtShOut, c.out)}
		default:
			want = []findingAt{atOne(diag.E8009.AtEnvOut, c.out)}
		}
		cases = append(cases, shellCase{c.target + " " + c.out, shellPort + "emit " + c.target + " { out: \"" + c.out + "\" }\n", want})
	}
	runShellCases(t, exampleProject(), cases)
}

// SHELL.md SH-02: a template's expansion is judged as a literal is; a hidden name is refused there, not in project.canon.
func TestShellOutTemplates(t *testing.T) {
	p, found := loadProject(t, "project acme {\n  canon: \"0.2\"\n  roots {\n    gen: \"gen\"\n    ops: \"ops\"\n  }\n  out_templates {\n    bash: { gen: \".{dotted}.sh\", ops: \"{dir}/run.sh\" }\n    env: { gen: \".{dir}.env\", ops: \"x/{dotted}.env\" }\n  }\n}\n")
	if len(found) != 0 {
		t.Fatalf("project findings: %v", found)
	}
	runShellCases(t, p, []shellCase{
		{"a hidden bash expansion", shellPort + "emit bash { out: gen }\n", []findingAt{atOne(diag.E8009.AtShOut, "@gen/.a.sh")}},
		{"a bash expansion", shellPort + "emit bash { out: ops }\n", nil},
		{"a hidden env expansion", shellPort + "emit env { out: gen }\n", []findingAt{atOne(diag.E8009.AtEnvOut, "@gen/.a.env")}},
		{"an env expansion and a copy", shellPort + "emit env { out: [ops, \"@gen/.env\"] }\n", nil},
	})
}

// SHELL.md SH-03: "" or ^[A-Z][A-Z0-9_]*$.
func TestShellPrefix(t *testing.T) {
	var cases []shellCase
	for _, c := range []struct {
		prefix string
		ok     bool
	}{
		{"", true}, {"RS_", true}, {"A", true}, {"A1_B", true}, {"A__", true},
		{"rs_", false}, {"1A", false}, {"_A", false}, {"A-B", false}, {"A B", false}, {"Rs", false}, {"Ä", false},
	} {
		var want []findingAt
		if !c.ok {
			want = []findingAt{atTwo(diag.E8009.AtPrefix, c.prefix, check.TargetEnv)}
		}
		cases = append(cases, shellCase{"prefix " + c.prefix, shellPort + "emit env { out: \"@client/.env\", prefix: \"" + c.prefix + "\" }\n", want})
	}
	runShellCases(t, exampleProject(), cases)
}

// SHELL.md SH-04: values names public lets and consts; an emit whose name plan is empty, judged from types, is refused at the target word.
func TestShellSelection(t *testing.T) {
	bash, env := check.TargetBash, check.TargetEnv
	runShellCases(t, exampleProject(), []shellCase{
		{"a type, a fn, a missing name and a local const", shellPort + "/// T.\nrecord T {\n  /// N.\n  n: Int\n}\n\nlocal const hidden = 1\n\n/// F.\nfn f() -> Int {\n  return 1\n}\n\nemit bash { out: \"@client/c.sh\", values: [port, T, f, nope, hidden] }\n",
			[]findingAt{atTwo(diag.E8009.AtShellValues, "T", bash), atTwo(diag.E8009.AtShellValues, "f", bash), atTwo(diag.E8009.AtShellValues, "nope", bash), atTwo(diag.E8009.AtShellValues, "hidden", bash)}},
		{"a const twice", shellPort + "emit env { out: \"@client/.env\", values: [port, port] }\n", []findingAt{atTwo(diag.E8009.AtValuesTwice, "port", env)}},
		{"an empty values", shellPort + "emit env { out: \"@client/.env\", values: [] }\n", []findingAt{atOne(diag.E8009.AtValuesEmpty, env)}},
		{"json still lists lets only", shellPort + "emit json { out: \"@client/a.json\", values: [port] }\n", []findingAt{atTwo(diag.E8009.AtValues, "port", "json")}},
		{"no public const or let", "local const x = 1\n\n/// F.\nfn f() -> Int {\n  return x\n}\n\nemit bash { out: \"@client/c.sh\" }\n", []findingAt{atOne(diag.E8009.AtShellEmpty, bash)}},
		{"nothing at all", "emit env { out: \"@client/.env\" }\n", []findingAt{atOne(diag.E8009.AtShellEmpty, env)}},
		{"every field an input", shellInputs + "local record Other {\n  key: input Int? from env \"OTHER\"\n}\n\n/// W.\nlet w: Wrap = { gen: {} }\n\n/// O.\nlet o: Other? = none\n\nemit env { out: \"@client/.env\" }\n", []findingAt{atOne(diag.E8009.AtShellEmpty, env)}},
		{"values selecting inputs only", shellPort + shellInputs + "/// W.\nlet w: Wrap = { gen: {} }\n\nemit bash { out: \"@client/c.sh\", values: [w] }\n", []findingAt{atOne(diag.E8009.AtShellEmpty, bash)}},
		{"values selecting a const too", shellPort + shellInputs + "/// W.\nlet w: Wrap = { gen: {} }\n\nemit bash { out: \"@client/c.sh\", values: [w, port] }\n", nil},
		{"no values, a const beside the inputs", shellPort + shellInputs + "/// W.\nlet w: Wrap = { gen: {} }\n\nemit bash { out: \"@client/c.sh\" }\n", nil},
		{"a field that is no input", "local record H {\n  key: input String? from env \"KEY\"\n  n: Int\n}\n\n/// H.\nlet h: H = { n: 1 }\n\nemit env { out: \"@client/.env\" }\n", nil},
		{"a record used twice, judged by its fields", "local record Nil {\n}\n\nlocal record Two {\n  a: Nil\n  b: Nil?\n}\n\n/// T.\nlet two: Two = { a: {}, b: {} }\n\nemit env { out: \"@client/.env\" }\n", []findingAt{atOne(diag.E8009.AtShellEmpty, env)}},
		{"a record that contains itself writes (DECISIONS 714)", "local record R {\n  next: R?\n}\n\n/// X.\nlet x: R = {}\n\nemit bash { out: \"@client/c.sh\" }\n", nil},
		{"a mutual cycle writes (DECISIONS 714)", "local record A {\n  b: B?\n}\n\nlocal record B {\n  a: A?\n}\n\n/// X.\nlet x: A = {}\n\nemit env { out: \"@client/.env\" }\n", nil},
		{"a type refused in stage E counts as writing", "/// Xs.\nconst xs = [1]\n\nemit env { out: \"@client/.env\" }\n", nil},
		{"values naming nothing valid", "emit env { out: \"@client/.env\", values: [nope] }\n", []findingAt{atTwo(diag.E8009.AtShellValues, "nope", env)}},
	})
}

// SHELL.md SH-01, CODEGEN.md §2.8: a bash or env out is a file, owned by the root of its directory, so two copies in one directory share a root (outRoot) even when another root's path names the file itself.
func TestShellCopiesOwningRoot(t *testing.T) {
	p := project.New("acme", project.Version{Major: 0, Minor: 2})
	p.Roots = []project.Root{{Name: "gen", Path: "gen"}, {Name: "odd", Path: "gen/a.sh"}, {Name: "odder", Path: "gen/.env"}}
	runShellCases(t, p, []shellCase{
		{"bash", shellPort + "emit bash { out: [\"@gen/a.sh\", \"@gen/b.sh\"] }\n", []findingAt{rootShared("@gen/a.sh", "@gen/b.sh", check.TargetBash)}},
		{"env", shellPort + "emit env { out: [\"@gen/.env\", \"@gen/b.env\"] }\n", []findingAt{rootShared("@gen/.env", "@gen/b.env", check.TargetEnv)}},
	})
}

// rootShared is E8009 outRoot for two copies a and b of an emit of target under the root gen.
func rootShared(a, b, target string) findingAt {
	return func(s source.Span) *diag.Builder { return diag.E8009.AtOutRoot(s, a, b, "gen", target) }
}

// SHELL.md SH-04, API.md E34: a const named in values of bash or env is recorded in the name index as a let is, so canon edit finds it; values of json takes no const, as before.
func TestShellValuesRecordConstUses(t *testing.T) {
	for _, c := range []struct {
		target, out string
		recorded    bool
	}{
		{check.TargetBash, "@client/a.sh", true},
		{check.TargetEnv, "@client/.env", true},
		{"json", "@client/a.json", false},
	} {
		set := &source.FileSet{}
		f, err := set.Add("a/a.canon", "/a/a.canon", []byte("package a\n\n"+shellPort+"emit "+c.target+" { out: \""+c.out+"\", values: [port] }\n"))
		if err != nil {
			t.Fatal(err)
		}
		bags := check.Bags{"a": diag.NewBag(set, "a")}
		file := syntax.Parse(f, syntax.FileSource, bags["a"])
		prog := check.Check(context.Background(), exampleProject(), []*syntax.File{file}, bags, literalFolder{})
		e := file.Decls[len(file.Decls)-1].(*syntax.EmitDecl)
		id := e.Options.Items[1].(*syntax.FieldItem).Value.(*syntax.ListLit).Elems[0].(*syntax.IdentExpr)
		o, ok := prog.Info.Uses[id]
		if got := ok && o.Kind() == check.ObjConst && o.Name() == "port"; got != c.recorded {
			t.Errorf("emit %s: values' port recorded %v (%v), want %v", c.target, got, o, c.recorded)
		}
	}
}
