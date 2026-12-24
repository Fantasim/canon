package progen_test

import (
	"embed"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// binTemplateFS holds the programs' fixed texts: the project, the main package's head and emits, the ids package
// its refs read, and the package of `$fns` that only emit bin writes.
//
//go:embed testdata/bin
var binTemplateFS embed.FS

// binTemplate is the template at name; the embedded files are the test's own.
func binTemplate(name string) string {
	b, _ := binTemplateFS.ReadFile(name)
	return string(b)
}

// goModText is the go.mod of a module that the generated Go of a test is built in, at this toolchain's language.
func goModText(module string) string {
	return fmt.Sprintf(binTemplate(binGoModTpl), module, goLangVersion())
}

// bprog is one generated program: its main package's name, its case and seed, its files by project path, and the
// constructs each value holds, by `<package>.<value>`.
type bprog struct {
	name  string
	i     int
	seed  uint64
	files map[string]string
	tags  map[string][]string
	noC   string // the codes C refused the program with, when it has no emit c (buildEither)
	why   string // those findings
}

// bgen draws one program's main package: its source, the constructs of the value being drawn, and its values' tags.
type bgen struct {
	r    *progen.Rand
	name string
	src  strings.Builder
	cur  map[string]int
	tags map[string][]string
	web  bool
}

// bprod is a production: a shape of the ten vectors or a coverage row's construct, with random types and values;
// focus marks the case that must hold every row it can give.
type bprod func(g *bgen, focus bool)

// binProds are the productions; case i holds production i mod their count, and each other one time in binProdOneIn.
var binProds = []bprod{
	(*bgen).prodScalars, (*bgen).prodOpts, (*bgen).prodDrop, (*bgen).prodTable, (*bgen).prodChunks,
	(*bgen).prodMisc, (*bgen).prodMaps, (*bgen).prodUnions, (*bgen).prodDep, (*bgen).prodCoded,
	(*bgen).prodKeyed, (*bgen).prodSeveral, (*bgen).prodRefined,
}

// genBinProgram is case i of a binary suite, drawn from seed.
func genBinProgram(seed uint64, i int) *bprog {
	g := &bgen{r: progen.NewRand(seed), name: binPkgPrefix + strconv.Itoa(i), tags: map[string][]string{}}
	fmt.Fprintf(&g.src, binTemplate(binHeadTpl), g.name)
	focus := i % len(binProds)
	for k, p := range binProds {
		if k == focus || g.r.OneIn(binProdOneIn) {
			p(g, k == focus)
		}
	}
	fmt.Fprintf(&g.src, binTemplate(binTailTpl), g.name)
	if g.web {
		fmt.Fprintf(&g.src, binWebEmit, g.name, "keys")
	}
	fns := fmt.Sprintf(binTemplate(binFnsTpl), g.name, g.str(), 1+g.r.Intn(binFnsMax), 1+g.r.Intn(binFnsMul))
	g.tags[g.name+binFns+".carrier"] = []string{covFnsBlock, covLookupInt, covLookupRef}
	return &bprog{name: g.name, i: i, seed: seed, tags: g.tags, files: map[string]string{
		g.name + "/" + g.name + canonExt: g.src.String(),
		g.name + "/ids/ids" + canonExt:   fmt.Sprintf(binTemplate(binIDsTpl), g.name),
		g.name + "/fns/fns" + canonExt:   fns,
		projectFile:                      binTemplate(binProjectTpl),
	}}
}

// begin starts a value's constructs.
func (g *bgen) begin() { g.cur = map[string]int{} }

// end gives the constructs counted since begin to value name of the main package.
func (g *bgen) end(name string) {
	g.tags[g.name+"."+name] = slices.Sorted(maps.Keys(g.cur))
	g.cur = map[string]int{}
}

// tag counts construct c in the value being drawn ("" counts nothing).
func (g *bgen) tag(c string) {
	if c != "" && g.cur != nil {
		g.cur[c]++
	}
}

// tagIf counts c when cond holds.
func (g *bgen) tagIf(cond bool, c string) {
	if cond {
		g.tag(c)
	}
}

// rows tags a table or keyed list of n rows when the coverage table asks for that count.
func (g *bgen) rows(n int) { g.tagIf(slices.Contains(binRowCounts, n), fmt.Sprintf(covRowsFmt, n)) }

// line writes one line of the main package.
func (g *bgen) line(format string, args ...any) {
	fmt.Fprintf(&g.src, format, args...)
	g.src.WriteByte('\n')
}

// record writes record name with fields, each `name: type…` as given.
func (g *bgen) record(name string, fields ...string) {
	g.line("\nrecord %s {", name)
	for _, f := range fields {
		g.line("  %s", f)
	}
	g.line("}")
}

// entries writes `<decl> = { … }` (decl from `let` or `local let` on) of the table entries given, one a line.
func (g *bgen) entries(decl string, rows []string) {
	g.line("\n%s = {", decl)
	for _, r := range rows {
		g.line("  %s", r)
	}
	g.line("}")
}

// fields joins `name: value` pairs.
func fields(pairs ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(pairs[i] + ": " + pairs[i+1])
	}
	return "{ " + b.String() + " }"
}

// binSubset is a random part of xs in its order, at least one element when least is true.
func binSubset[T any](r *progen.Rand, xs []T, least bool) []T {
	var out []T
	for _, x := range xs {
		if r.OneIn(binHalf) {
			out = append(out, x)
		}
	}
	if least && len(out) == 0 {
		out = append(out, xs[r.Intn(len(xs))])
	}
	return out
}
