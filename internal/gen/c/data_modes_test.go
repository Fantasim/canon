package cgen_test

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
)

// What a header of either mode declares: a function of a container, of its name and its container's, and an id's type; sharedWord is the last word of a name CS-23 gives both modes, dataAlone of one a data emit alone has.
var (
	worded     = regexp.MustCompile(`(?m)^(?:static inline )?([a-z][^\n(]*?)(\w+)\(((?:const )?(\w+) \*v(?:, [^\n]*)?)\)(?:;| \{)`)
	idTypes    = regexp.MustCompile(`\w+Id\b`)
	rowTypes   = regexp.MustCompile(`\w+Row\b`)
	sharedWord = regexp.MustCompile(`_(Len|At|ReadAt|AtValue|Begin|Next|KeyAt|ValueAt|ReadValueAt|Find|FindBy\w+|GetId|Key|Retired|Read|ReadRec|At[A-Z]\w*|[A-Z]\w*Cell)$`)
	dataAlone  = regexp.MustCompile(`_(Open|Read[A-Z]\w*Cell)$`)
	// viewless is the ReadAt or ReadValueAt of an optional element that holds nothing (DECISIONS 782 (1)).
	viewless = regexp.MustCompile(`^bool \w+_Read(Value)?At\([^,]*, canon_(list l|map m), uint32_t i\)$`)
)

// containerWords are the functions of p's containers mode's header declares, by name, each with its signature; an id type of a header that a data emit's does not declare is its key there, a String (CS-15).
func containerWords(t *testing.T, p *ir.Package, mode ir.Mode, values []string, ids map[string]bool) map[string]string {
	t.Helper()
	e := *cEmit(p)
	e.Mode, e.Values = mode, values
	files, err := cgen.Generate(p, &e)
	if err != nil {
		t.Fatal(err)
	}
	header, out := fileOf(t, files, ".gen.h"), map[string]string{}
	for _, id := range idTypes.FindAllString(header, -1) {
		ids[id] = ids[id] || mode == ir.ModeData && strings.Contains(header, "} "+id+";")
	}
	for _, m := range worded.FindAllStringSubmatch(header, -1) {
		if strings.HasPrefix(m[2], m[4]+"_") && !stampName.MatchString(m[2]+"(") {
			out[m[2]] = idTypes.ReplaceAllStringFunc(m[1]+m[2]+"("+m[3]+")", func(id string) string {
				if ids[id] || id == m[2] {
					return id
				}
				return "canon_str"
			})
		}
	}
	return out
}

// bakedAlone reports a word of a baked emit's that reads through a row a data one has no handle of: an element's row given, a nested row taken, the id of a table without codes.
func bakedAlone(word, sign string) bool {
	returns, params, _ := strings.Cut(sign, word+"(")
	container := strings.Join(strings.SplitN(word, "_", 3)[:2], "_")
	return rowTypes.MatchString(returns) || slices.ContainsFunc(rowTypes.FindAllString(params, -1), func(row string) bool { return row != container+"Row" }) || strings.HasSuffix(word, "_GetId") && !idTypes.MatchString(returns)
}

// CODEGEN.md §8a.6 CS-14, CS-23, DECISIONS 782 (1), (2) (ADR-0031 §4.3): the words both modes have, each of one name and one signature: the containers of a data emit of a fixture declare no other than those of a baked emit of it but Open, ScratchSize, Read<Fn>Cell and an optional viewless element's reads, and lack none but what reads through a nested row.
func TestCBinSharedWords(t *testing.T) {
	t.Parallel()
	b, n := dataProject(t), 0
	for _, name := range dataNames {
		p := b.pkg(t, name)
		var values []string
		for _, v := range p.Values {
			if name != "trees" || v.Name != "holders" { // its method At is the container's word in a baked emit (E8005)
				values = append(values, v.Name)
			}
		}
		ids := map[string]bool{}
		data := containerWords(t, p, ir.ModeData, values, ids)
		baked := containerWords(t, p, ir.ModeBaked, values, ids)
		for _, word := range slices.Sorted(maps.Keys(data)) {
			sign := data[word]
			if n++; baked[word] != sign && !dataAlone.MatchString(word) && !viewless.MatchString(sign) {
				t.Errorf("%s: a data emit declares %s, a baked one %q", name, sign, baked[word])
			}
		}
		for _, word := range slices.Sorted(maps.Keys(baked)) {
			if sign := baked[word]; sharedWord.MatchString(word) && !bakedAlone(word, sign) && data[word] == "" {
				t.Errorf("%s: a baked emit declares %s, a data one does not", name, sign)
			}
		}
	}
	t.Log(n)
}
