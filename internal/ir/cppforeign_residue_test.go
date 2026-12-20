package ir_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// Where a golden's Canon names are spelled: an example's sources and data beside its expected directory and those of the packages it imports; for a gen/cpp golden, the string literals of gen/cpp's test files, which build its IR.
var (
	examplesRoot  = "../../examples/"
	expectedDir   = "/expected/"
	cppGoldenRoot = "../gen/cpp/testdata/golden/"
	cppFixtures   = "../gen/cpp/*_test.go"
	canonExts     = []string{".canon", ".json"}
	reImport      = regexp.MustCompile(`(?m)^import ([a-z][a-z0-9_.]*)`)
)

// The C++ a declaration scan reads: tokens, what it blanks first, and the tokens around a declared name.
var (
	reCppToken   = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*|::|->|&&|[<>=!]=|.`)
	reCppNoise   = regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|(?m)^[ \t]*#[^\n]*`)
	reIdent      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	reCppClass   = regexp.MustCompile(`\b(?:class|struct|enum class|enum) ([A-Za-z_][A-Za-z0-9_]*)`)
	reCanonPath  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`) // a fixture's Canon name, not one of the C++ texts its compile tests hold
	reMemberPfx  = regexp.MustCompile(`^(?:e_|dk_|b[0-9]+_)`)      // the prefixes of member locals (text/cpp_fixed_locals.txt)
	declAfter    = strings.Fields("> * & &&")
	declBefore   = strings.Fields("= ; , ) { [ :")
	notDeclAfter = strings.Fields("return case goto else new delete throw sizeof using namespace struct class enum typedef operator co_return")
	codeAfter    = strings.Fields(") ] else do try const noexcept override")
	bindingAfter = strings.Fields("auto & &&")
	temporaries  = strings.Fields("t n")                        // the translated bodies' and nested lambdas' families the plan judges apart (cppforeign_families.go)
	planFamilies = strings.Fields("kBulk Build Decode")         // the plan's numbered families (cppforeign_families.go), for a golden
	planPrefixes = strings.Fields("k by")                       // what the plan puts before an upper-cased Canon name: a constant or table, a FindBy index (CODEGEN.md §3.3, §5.9)
	planSuffixes = strings.Fields("_ref Ref Keys Values Value") // what the plan appends to a Canon name: a resolved slot, a FindBy index, a define value (CODEGEN.md §5.8, §5.9)
)

// emitOptionWords are the option names of an emit declaration (CODEGEN.md §2.1).
var emitOptionWords = []string{check.OptOut, check.OptMode, check.OptPackage, check.OptNamespace, check.OptValues, check.OptOpen}

// scope is what explains a declared name in one generated file: the plan's names (none for a golden), the Canon words of its sources, the classes and enums the files of its emit declare, and the member locals of its plan.
type scope struct {
	plan, canon, classes map[string]bool
	member               func(string) bool
}

// genSourceSuffix ends a generated C++ source; a hand-written .cpp beside the examples is no golden.
const genSourceSuffix = ".gen.cpp"

// slashSep is the separator of a Canon path; a walked host path is turned to it before it is compared with a '/' literal (DOCTRINE.md §5).
const slashSep = "/"

// slashed is p with the host separator sep turned to '/'; sep is a parameter so a Linux test can feed the Windows one.
func slashed(p string, sep rune) string {
	return strings.ReplaceAll(p, string(sep), slashSep)
}

// eachGolden calls scan with the path and text of every generated header and source under the golden directories.
func eachGolden(t *testing.T, scan func(path, code string)) {
	t.Helper()
	for _, dir := range fixedGoldens {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, headerSuffix) && !strings.HasSuffix(p, genSourceSuffix) {
				return err
			}
			data, err := os.ReadFile(p)
			scan(slashed(p, filepath.Separator), string(data))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestNoUnlistedCppLocal is CODEGEN.md §7.9 (TIDY fixed locals): every name the C++ gen/cpp writes declares, in a corpus case or a golden, is a name of the emit's plan or a member local of it, a Canon word of the sources it was generated from, a class or enum its files declare, a runtime-header or standard identifier (E8011 refuses those as defines), or a name of the fixed-local tables, so a local the generator starts to write cannot escape the foreign-define rule unlisted. A golden has no plan: a name built on the Canon words is the plan's there (stem and number, words joined by `_`, a member and its prefixes, k<Class>…).
func TestNoUnlistedCppLocal(t *testing.T) {
	residue := map[string]string{}
	planned := map[string]bool{}
	eachCppEmit(t, func(t *testing.T, c golden.Case, p *ir.Package, e *ir.Emit, files []ir.File) {
		t.Helper()
		pl := ir.PlanCppNames(p, e)
		sc := scope{plan: planNames(pl), canon: caseWords(c), classes: declaredClasses(files), member: func(id string) bool { return ir.CppMemberLocal(pl, id) }}
		maps.Copy(planned, sc.plan)
		for _, f := range files {
			for _, id := range sc.unlisted(string(f.Content)) {
				residue[id] = c.Path + ": " + f.Path
			}
		}
	})
	words := goldenWords(t)
	classes := map[string]map[string]bool{}
	eachGolden(t, func(p, code string) {
		dir := filepath.Dir(p)
		if classes[dir] == nil {
			classes[dir] = map[string]bool{}
		}
		for _, m := range reCppClass.FindAllStringSubmatch(code, -1) {
			classes[dir][m[1]] = true
		}
	})
	eachGolden(t, func(p, code string) {
		sc := scope{plan: planned, canon: words(p), classes: classes[filepath.Dir(p)]}
		for _, id := range sc.unlisted(code) {
			residue[id] = p
		}
	})
	for _, id := range slices.Sorted(maps.Keys(residue)) {
		t.Errorf("%s declares %s, which no plan, member local, Canon source, class, runtime or standard name, nor the fixed-local tables hold", residue[id], id)
	}
}

// unlisted are the names code declares that sc, the runtime and standard names and the fixed-local tables do not explain.
func (sc scope) unlisted(code string) []string {
	var out []string
	for _, id := range declaredIdents(code) {
		if !sc.explained(id) {
			out = append(out, id)
		}
	}
	return out
}

// explained reports a declared name the residue scan accepts.
func (sc scope) explained(id string) bool {
	switch {
	case sc.plan[id], sc.canon[id], sc.classes[id], ir.CppFixedLocal(id), ir.CppReserved(id), ir.CppDefineRefused(id):
		return true
	case slices.ContainsFunc(temporaries, func(prefix string) bool { return inFamily(id, prefix) }):
		return true
	case sc.member != nil:
		return sc.member(id)
	}
	return sc.built(id)
}

// built reports, in a golden, a name the plan builds on known words: a plan name of the corpus, a stem and a number (want4), a member's storage (`_` after it, behind a member local's prefix), a plan suffix after one (picks_ref, byIKeys), words joined by `_` (a structured read i_stats_atk), an upper-cased word first (a type, DemoInputsLoaded), a plan prefix before one (kToneNames, byI).
func (sc scope) built(id string) bool {
	known := func(w string) bool { return sc.plan[w] || sc.canon[w] || sc.classes[w] }
	if known(id) {
		return true
	}
	if stem := strings.TrimRight(id, decimalDigits); stem != id && known(stem) {
		return true
	}
	if base, ok := strings.CutSuffix(reMemberPfx.ReplaceAllString(id, ""), "_"); ok {
		return base == "" || ir.CppReserved(base) || sc.built(base)
	}
	for _, suffix := range planSuffixes {
		if stem, ok := strings.CutSuffix(id, suffix); ok && stem != "" && sc.built(stem) {
			return true
		}
	}
	if slices.ContainsFunc(planFamilies, func(prefix string) bool { return inFamily(id, prefix) }) {
		return true
	}
	parts := strings.Split(id, "_")
	if len(parts) > 1 && !slices.ContainsFunc(parts, func(w string) bool { return w != "" && !known(w) }) {
		return true
	}
	if constant, ok := strings.CutSuffix(id, ir.CppMinRow); ok && ownedConstant(constant, known) {
		return true
	}
	if id[0] >= 'A' && id[0] <= 'Z' {
		return upperPrefixed(id, known)
	}
	if stem, ok := strings.CutSuffix(id, "s"); ok && known(stem) {
		return true // a gen/cpp fixture's value, named by appending s to a word
	}
	return slices.ContainsFunc(planPrefixes, func(prefix string) bool {
		rest, ok := strings.CutPrefix(id, prefix)
		return ok && rest != "" && rest[0] >= 'A' && rest[0] <= 'Z' && upperPrefixed(rest, known)
	})
}

// ownedConstant reports the stem of a constant a data emit builds on another package's class, k<Seg>_…_<T>: `k`, the package's segments upper-cased, then the class (CODEGEN.md §7.6; ir's MinRowName).
func ownedConstant(stem string, known func(string) bool) bool {
	parts := strings.Split(strings.TrimPrefix(stem, "k"), "_")
	last := len(parts) - 1
	return strings.HasPrefix(stem, "k") && last > 0 && known(parts[last]) &&
		!slices.ContainsFunc(parts[:last], func(seg string) bool { return seg == "" || !known(strings.ToLower(seg[:1])+seg[1:]) })
}

// upperPrefixed reports a name starting with a known word, upper-cased as a C++ type is, at a word boundary.
func upperPrefixed(name string, known func(string) bool) bool {
	for i := 1; i <= len(name); i++ {
		if i < len(name) && (name[i] < 'A' || name[i] > 'Z') && (name[i] < '0' || name[i] > '9') {
			continue
		}
		head := name[:i]
		if known(head) || known(strings.ToLower(head[:1])+head[1:]) {
			return true
		}
	}
	return false
}

// declaredIdents are the identifiers code declares, as gen/cpp writes declarations: after a type (a name, `>`, `*`, `&`) and before `=`, `;`, `,`, `)`, `{`, `[` or `:`; in a function body also before `(` (a direct initialization); after `typename`; and the names of a structured binding.
func declaredIdents(code string) []string {
	toks := reCppToken.FindAllString(reCppNoise.ReplaceAllString(code, " "), -1)
	toks = slices.DeleteFunc(toks, func(s string) bool { return strings.TrimSpace(s) == "" })
	seen := map[string]bool{}
	blocks := []bool{false} // per open brace, whether it is a function's body or inside one
	for i := 1; i+1 < len(toks); i++ {
		prev, id, next := toks[i-1], toks[i], toks[i+1]
		switch id {
		case "{":
			blocks = append(blocks, blocks[len(blocks)-1] || slices.Contains(codeAfter, prev) || arrowBefore(toks[:i]))
		case "}":
			blocks = blocks[:max(len(blocks)-1, 1)]
		case "[":
			if slices.Contains(bindingAfter, prev) {
				bindings(toks[i+1:], seen)
			}
		}
		if !reIdent.MatchString(id) || ir.CppReserved(id) {
			continue
		}
		typed := typeEnds(toks, i-1)
		if prev == "typename" || typed && (slices.Contains(declBefore, next) || next == "(" && blocks[len(blocks)-1]) {
			seen[id] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// bindings adds the names of a structured binding, the tokens up to its `]`, to seen.
func bindings(toks []string, seen map[string]bool) {
	for _, tok := range toks {
		if tok == "]" {
			return
		}
		if reIdent.MatchString(tok) {
			seen[tok] = true
		}
	}
}

// typeEnds reports a type ending at toks[i]: a name that is no statement keyword, a template's `>`, or `*` or `&` after one of those (not an address taken in an argument list).
func typeEnds(toks []string, i int) bool {
	tok := toks[i]
	switch {
	case slices.Contains(declAfter, tok) && tok != ">":
		return i > 0 && typeEnds(toks, i-1)
	case tok == ">":
		return true
	}
	return reIdent.MatchString(tok) && !slices.Contains(notDeclAfter, tok)
}

// arrowBefore reports a `{` that opens a lambda's or a function's body after a trailing return type: `-> T {`.
func arrowBefore(toks []string) bool {
	for i := len(toks) - 1; i >= 0; i-- {
		switch {
		case toks[i] == "->":
			return true
		case !reIdent.MatchString(toks[i]) && !slices.Contains(strings.Fields(":: < > * & ,"), toks[i]):
			return false
		}
	}
	return false
}

// optAccessor is the Canon name an opt_t accessor get_<f> or set_<f> is built on (CODEGEN.md §7.2, §7.9), false for any other name.
func optAccessor(n string) (string, bool) {
	for _, prefix := range []string{ir.CppGetPrefix, ir.CppSetPrefix} {
		if rest, ok := strings.CutPrefix(n, prefix); ok && rest != "" {
			return rest, true
		}
	}
	return "", false
}

// reOptClass is a class's opt_t, from its head to its closing line (CODEGEN.md §7.2).
var reOptClass = regexp.MustCompile(`(?s)class ` + ir.CppOptClass + ` \{.*?\n\s*\};`)

// optDeclared are the get_<f> and set_<f> accessors the opt_t classes of code declare.
func optDeclared(code string) map[string]bool {
	out := map[string]bool{}
	for _, block := range reOptClass.FindAllString(code, -1) {
		for _, w := range reCppToken.FindAllString(block, -1) {
			if _, ok := optAccessor(w); ok {
				out[w] = true
			}
		}
	}
	return out
}

// optAccessors are the opt_t accessors among a plan's names.
func optAccessors(names map[string]bool) map[string]bool {
	out := map[string]bool{}
	for n := range names { //canon:unordered a set
		if _, ok := optAccessor(n); ok {
			out[n] = true
		}
	}
	return out
}

// planNames are every name pl declares, in any scope.
func planNames(pl *ir.CppNamePlan) map[string]bool {
	out := map[string]bool{}
	for _, sc := range ir.CppScopeNames(pl) { //canon:unordered a set
		maps.Copy(out, sc)
	}
	return out
}

// declaredClasses are the classes, structs and enums the files declare.
func declaredClasses(files []ir.File) map[string]bool {
	out := map[string]bool{}
	for _, f := range files {
		for _, m := range reCppClass.FindAllStringSubmatch(string(f.Content), -1) {
			out[m[1]] = true
		}
	}
	return out
}

// addWords adds the identifiers of text to out, but the Canon keywords and the emit option words, which a source holds whatever a generator names its locals.
func addWords(out map[string]bool, text string) {
	for _, w := range reCppToken.FindAllString(text, -1) {
		if reIdent.MatchString(w) && syntax.LookupWord(w) == syntax.TokIdent && !slices.Contains(emitOptionWords, w) {
			out[w] = true
		}
	}
}

// caseWords are the words of a corpus case's files.
func caseWords(c golden.Case) map[string]bool {
	out := map[string]bool{}
	for _, f := range c.Archive.Files {
		addWords(out, string(f.Data))
	}
	return out
}

// goldenWords is, for a golden's path, the Canon words it was generated from: an example's sources and those of the packages they import; for a gen/cpp golden, whose IR its tests build in Go across their files, every name the fixtures spell.
func goldenWords(t *testing.T) func(string) map[string]bool {
	t.Helper()
	fixtures := fixtureWords(t)
	memo := map[string]map[string]bool{}
	return func(p string) map[string]bool {
		if strings.HasPrefix(p, cppGoldenRoot) {
			return fixtures
		}
		root, _, _ := strings.Cut(p, expectedDir)
		if memo[root] == nil {
			memo[root] = exampleWords(t, root)
		}
		return memo[root]
	}
}

// exampleWords are the words of the Canon and data files under root, outside expected directories, and of every example package they import, transitively.
func exampleWords(t *testing.T, root string) map[string]bool {
	t.Helper()
	out, seen := map[string]bool{}, map[string]bool{}
	queue := []string{root}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		if seen[dir] {
			continue
		}
		seen[dir] = true
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() && strings.Contains(slashed(p, filepath.Separator)+slashSep, expectedDir) {
				return skipDir(err, d)
			}
			if d.IsDir() || !slices.Contains(canonExts, path.Ext(p)) {
				return nil
			}
			data, err := os.ReadFile(p)
			addWords(out, string(data))
			for _, m := range reImport.FindAllStringSubmatch(string(data), -1) {
				queue = append(queue, examplesRoot+strings.ReplaceAll(m[1], ".", "/"))
			}
			return err
		})
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	return out
}

// skipDir is WalkDir's answer for an expected directory: skip it, or the error met.
func skipDir(err error, d os.DirEntry) error {
	if err != nil {
		return err
	}
	return filepath.SkipDir
}

// fixtureWords are the names gen/cpp's fixtures spell: the identifier string literals of its test files.
func fixtureWords(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(cppFixtures)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, p := range files {
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, _ := strconv.Unquote(lit.Value); reCanonPath.MatchString(s) {
					addWords(out, s)
				}
			}
			return true
		})
	}
	return out
}

// TestStdNamesMatchGeneratedCpp is CODEGEN.md §7.9: every name the C++ gen/cpp writes after `std::`, and every lower-case member it calls that is no runtime-header identifier, a member or a Canon name, is E8011 `reserved` as a define, or a plan name the foreign-define rule judges (an opt_t's get_<f> and set_<f>: the emit's plan's, or, in a golden, which has no plan, an accessor an opt_t of its directory declares, which the plan builds on its field, DECISIONS 623); and every standard name ir lists is written somewhere, so the list holds no stale name.
func TestStdNamesMatchGeneratedCpp(t *testing.T) {
	seen, written, planned := map[string]bool{}, map[string]bool{}, map[string]bool{}
	scan := func(code string) map[string]bool {
		cppruntime.Scan(code, func(w string) { written[w] = true })
		calls := map[string]bool{}
		toks := reCppToken.FindAllString(reCppNoise.ReplaceAllString(code, " "), -1)
		toks = slices.DeleteFunc(toks, func(s string) bool { return strings.TrimSpace(s) == "" })
		for i := 1; i < len(toks); i++ {
			if toks[i-1] == "std" && i+1 < len(toks) && toks[i] == "::" && reIdent.MatchString(toks[i+1]) {
				seen[toks[i+1]] = true
			}
			if (toks[i-1] == "." || toks[i-1] == "->") && reIdent.MatchString(toks[i]) && i+1 < len(toks) && toks[i+1] == "(" {
				seen[toks[i]], calls[toks[i]] = true, true
			}
		}
		return calls
	}
	eachCppEmit(t, func(t *testing.T, _ golden.Case, p *ir.Package, e *ir.Emit, files []ir.File) {
		t.Helper()
		maps.Copy(planned, optAccessors(planNames(ir.PlanCppNames(p, e))))
		for _, f := range files {
			if !strings.HasPrefix(filepath.Base(f.Path), cppRuntimePrefix) {
				scan(string(f.Content))
			}
		}
	})
	declared, called := map[string]map[string]bool{}, map[string]map[string]bool{}
	eachGolden(t, func(p, code string) {
		dir := filepath.Dir(p)
		if declared[dir] == nil {
			declared[dir], called[dir] = map[string]bool{}, map[string]bool{}
		}
		maps.Copy(declared[dir], optDeclared(code))
		maps.Copy(called[dir], scan(code))
	})
	for dir, calls := range called { //canon:unordered a set
		for n := range calls { //canon:unordered a set
			if _, ok := optAccessor(n); ok && declared[dir][n] {
				planned[n] = true
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(seen)) {
		if n[0] >= 'a' && n[0] <= 'z' && !strings.HasSuffix(n, "_") && !ir.CppDefineRefused(n) && !ir.CppFixedLocal(n) && !planned[n] {
			t.Errorf("generated C++ calls or qualifies %s, which a define may still take", n)
		}
	}
	for _, n := range ir.CppStdNames() {
		if !written[n] {
			t.Errorf("%s: listed as a standard name generated code writes, but no C++ gen/cpp writes holds it", n)
		}
	}
}
