package tsgen_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	codedCases    = "testdata/ts/coded_*.txtar"
	codedModule   = "features/a/a.ts"
	codedImport   = "import { %s } from \"./features/a/a.js\";\n"
	notAssignArg  = "TS2345"
	initSep       = " = "
	singleMarked  = "export const XIdMembers: ReadonlyArray<XId> = /*#__PURE__*/ Object.freeze(Object.keys(XIdCodes) as XId[]);"
	doubleMarked  = "export const XIdMembers: ReadonlyArray<XId> = /*#__PURE__*/ Object.freeze(/*#__PURE__*/ Object.keys(XIdCodes) as XId[]);"
	probeFileName = "probe%d.ts"
	idTypeSuffix  = "Id"
	codesName     = "Codes"
	fromCodeName  = "FromCode"
	keysOf        = "Object.keys("
	badgesDecl    = "\nexport const badges: "
	badgesDecoder = "\nexport function openBadges("
)

var (
	// codedLine is a top-level construction of an id or enum table: <X>Codes, <X>Members, <X>LiveMembers or <x>FromCode.
	codedLine = regexp.MustCompile(`^export const \w+(?:Codes|Members|LiveMembers|FromCode): `)
	// pureInit is ADR-0028 §5's pattern for such a line's initializer: one marked call whose first argument is a marked call, a literal or a name.
	pureInit = regexp.MustCompile(`^/\*#__PURE__\*/ [A-Za-z.]+\((?:/\*#__PURE__\*/ [A-Za-z.]+\(|[{\[]|[A-Za-z]\w*[,)])`)
	// anyCall is a call in an initializer.
	anyCall = regexp.MustCompile(`[A-Za-z_$][\w$.]*\(`)
	// declaredName is a module-level declaration's name; membersLine an id's or enum's members list.
	declaredName = regexp.MustCompile(`^export (?:const|type|function) (\w+)`)
	membersLine  = regexp.MustCompile(`^export const (\w+)Members: `)
)

// codedTables are what a module's coded ids and @codes enums lack (CODEGEN.md §5.2, §5.3): each one's <x>FromCode, and for an id (its type ends in Id) Members as Object.keys of its Codes, the one table.
func codedTables(src string) []string {
	declared, members := map[string]bool{}, map[string]string{}
	for _, line := range strings.Split(src, "\n") {
		if m := declaredName.FindStringSubmatch(line); m != nil {
			declared[m[1]] = true
		}
		if m := membersLine.FindStringSubmatch(line); m != nil {
			members[m[1]] = line
		}
	}
	var lacks []string
	for _, x := range slices.Sorted(maps.Keys(members)) {
		id := strings.HasSuffix(x, idTypeSuffix)
		if !id && !declared[x+codesName] {
			continue
		}
		if from := strings.ToLower(x[:1]) + x[1:] + fromCodeName; !declared[from] {
			lacks = append(lacks, "no "+from)
		}
		if keys := keysOf + x + codesName + ")"; id && !strings.Contains(members[x], keys) {
			lacks = append(lacks, x+"Members without "+keys)
		}
	}
	return lacks
}

// impure is why a coded-id line is not tree-shakable, "" when each of its calls carries its own pure mark (DECISIONS 433).
func impure(line string) string {
	_, init, ok := strings.Cut(line, initSep)
	if !ok || !pureInit.MatchString(init) {
		return "does not match " + pureInit.String()
	}
	for _, at := range anyCall.FindAllStringIndex(init, -1) {
		if !strings.HasSuffix(init[:at[0]], tsgen.PureCall) {
			return "an unmarked call at " + init[at[0]:]
		}
	}
	return ""
}

// codedOutputs are the generated files of every coded case, in the case's mode.
func codedOutputs(t *testing.T) map[string][]output {
	t.Helper()
	cases, err := golden.Load(codedCases, golden.Expected(generatedTS))
	if err != nil || len(cases) == 0 {
		t.Fatalf("no coded case: %v", err)
	}
	out := map[string][]output{}
	for _, c := range cases {
		out[strings.TrimSuffix(filepath.Base(c.Path), filepath.Ext(c.Path))] = buildWorld(t, c.Archive.Files).generate(t)
	}
	return out
}

// TestCodedIdTreeShaking proves DECISIONS 433 and CODEGEN.md §5.2, §5.3: in every mode each coded id and @codes enum has its <x>FromCode, an id's Members is Object.keys of its Codes, and every line building an id's or an enum's Codes, Members, LiveMembers or FromCode carries one /*#__PURE__*/ per call, the inner Object.keys included; a line with the outer mark only fails.
func TestCodedIdTreeShaking(t *testing.T) {
	if impure(singleMarked) == "" || impure(doubleMarked) != "" {
		t.Fatalf("the check is wrong: single %q, double %q", impure(singleMarked), impure(doubleMarked))
	}
	seen := 0
	for name, outs := range codedOutputs(t) { //canon:unordered each case checked alone
		for _, o := range outs {
			seen += checkCodedFile(t, name, o)
		}
	}
	if seen == 0 {
		t.Fatal("no coded-id line: the test looks at nothing")
	}
}

// checkCodedFile reports what file o of case name lacks and each of its coded-id lines that is not tree-shakable, and returns how many such lines it holds.
func checkCodedFile(t *testing.T, name string, o output) int {
	t.Helper()
	for _, lack := range codedTables(string(o.Content)) {
		t.Errorf("%s %s: %s", name, o.Path, lack)
	}
	seen := 0
	for _, line := range strings.Split(string(o.Content), "\n") {
		if !codedLine.MatchString(line) {
			continue
		}
		seen++
		if why := impure(line); why != "" {
			t.Errorf("%s %s: %s: %s", name, o.Path, why, line)
		}
	}
	return seen
}

// codedProbe is a file importing names from a case's module and an expression strict tsc must refuse with code (or accept when code is "").
type codedProbe struct {
	kase, names, body, code string
}

// codedProbes are CODEGEN.md §5.3's closed ids: a container's find and a members list take only a key of the id, a FromCode only a code of its type.
var codedProbes = []codedProbe{
	{"coded_baked", "badges", "export const ok = badges.find(\"gold\");\n", ""},
	{"coded_baked", "badges", "export const bad = badges.find(5);\n", notAssignArg},
	{"coded_baked", "badges", "export const bad = badges.find(\"nope\");\n", notAssignArg},
	{"coded_baked", "BadgeIdMembers", "export const bad = BadgeIdMembers.indexOf(\"nope\");\n", notAssignArg},
	{"coded_baked", "hugeIdFromCode", "export const bad = hugeIdFromCode(1);\n", notAssignArg},
	{"coded_baked", "badgeIdFromCode", "export const bad = badgeIdFromCode(4n);\n", notAssignArg},
	{"coded_data", "openBadges", "export const ok = openBadges(new Uint8Array(0)).find(\"gold\");\n", ""},
	{"coded_data", "openBadges", "export const bad = openBadges(new Uint8Array(0)).find(5);\n", notAssignArg},
	{"coded_data", "openBadges", "export const bad = openBadges(new Uint8Array(0)).find(\"nope\");\n", notAssignArg},
	{"coded_types", "BadgeIdMembers", "export const bad = BadgeIdMembers.indexOf(\"nope\");\n", notAssignArg},
	{"coded_types", "badgeIdFromCode", "export const ok: \"gold\" | \"bronze\" | \"silver\" | null = badgeIdFromCode(6);\n", ""},
}

// TestCodedIdTypeErrors proves CODEGEN.md §5.3 (DECISIONS 619): a coded id is its key union in baked, data and types mode, so `find(5)`, an unknown key and a code of the wrong type are TS2345 under strict tsc, on every compiler; the good probes compile.
func TestCodedIdTypeErrors(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	outs := codedOutputs(t)
	name := func(p codedProbe) string { return p.kase + " " + p.names }
	each.Row(t, codedProbes, name, func(t *testing.T, i int, p codedProbe) {
		dir := t.TempDir()
		var module string
		for _, path := range writeOutputs(t, dir, outs[p.kase]) {
			if strings.HasSuffix(filepath.ToSlash(path), codedModule) {
				module = path
			}
		}
		probe := filepath.Join(dir, fmt.Sprintf(probeFileName, i))
		writeFile(t, probe, []byte(fmt.Sprintf(codedImport, p.names)+p.body))
		for _, c := range tc.Compilers {
			check := func() (string, error) { return tc.Check(c, nil, module, probe) }
			if p.code != "" {
				check = func() (string, error) { return tc.CheckWrong(c, module, probe) }
			}
			out, err := check()
			switch {
			case p.code == "" && err != nil:
				t.Errorf("%s %s %q: %v\n%s", c.Name, p.kase, p.body, err, out)
			case p.code != "" && (err == nil || !strings.Contains(out, p.code)):
				t.Errorf("%s %s %q: err %v, want %s\n%s", c.Name, p.kase, p.body, err, p.code, out)
			}
		}
	})
}

// codedFinds are the baked, embedded and data cases, where each declares its badges container, and what that item must and must not hold.
var codedFinds = []struct{ kase, decl, holds, lacks string }{
	{"coded_baked", badgesDecl, "badgeIdFromCode($code)", "findByCode: \"code\""},
	{"coded_embedded", badgesDecl, "badgeIdFromCode($code)", "findByCode: \"code\""},
	{"coded_data", badgesDecoder, "badgeIdFromCode($code)", "findByCode: \"code\""},
}

// TestCodedFindByHasNoIndex proves CODEGEN.md §5.9 (DECISIONS 619): a baked, embedded or data coded table's findBy<code> is null when <id>FromCode(code) is null, else find of that id, with no index of its own: canonTable gets no lookup for the code field (the drivers check its answers).
func TestCodedFindByHasNoIndex(t *testing.T) {
	outs := codedOutputs(t)
	for _, c := range codedFinds {
		var item string
		for _, o := range outs[c.kase] {
			if _, rest, ok := strings.Cut(string(o.Content), c.decl); ok {
				item, _, _ = strings.Cut(rest, itemSep)
			}
		}
		if !strings.Contains(item, c.holds) || strings.Contains(item, c.lacks) {
			t.Errorf("%s: badges is %q, want %q and no %q", c.kase, item, c.holds, c.lacks)
		}
	}
}
