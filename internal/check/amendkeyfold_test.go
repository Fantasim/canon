package check_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// keyFoldBase declares a table let and the computed constants an amend key names (J through K, W a word); a case adds its own declarations.
const keyFoldBase = `package a

local record Node {
  n: Int = 0
}

local record Cfg {
  inner: table Node = { a { n: 1 } }
}

local const K = "a" + " b"

local const J = K

local const W = "w" + "x"

local const MAXI = 9223372036854775807

local let h: Cfg = {}
`

// computedKey is the value of K and J, no Canon word.
const computedKey = "a b"

// keyFoldFinding is a finding of a build reduced to what the test compares.
type keyFoldFinding struct {
	code    diag.Code
	file    string
	line    int
	layer   string
	message string
}

// EVALUATION.md §9.2, TYPES.md §3.6, DECISIONS 564 (D-AMENDTABLEKEY), 150: a `[k]` naming a computed constant that is no Canon word is E1905 tableKey statically, at the segment, inactive or active, never again when applied; a word is accepted; a failing constant is reported once, at itself.
func TestAmendKeyComputedConst(t *testing.T) {
	tableKey := func(line int, key string) keyFoldFinding {
		return keyFoldFinding{diag.E1905.Def().Code, layerFile, line, "", tableKeyText(t, key)}
	}
	for _, tc := range []struct {
		name, decls, amends string
		want                []keyFoldFinding
	}{
		{"a computed const", "", "  inner[K]: { n: 2 }\n", []keyFoldFinding{tableKey(5, "K")}},
		{"a const naming a computed const", "", "  inner[J]: { n: 2 }\n", []keyFoldFinding{tableKey(5, "J")}},
		{"both, each at its segment", "", "  inner[K]: { n: 2 }\n  inner[J]: { n: 3 }\n", []keyFoldFinding{tableKey(5, "K"), tableKey(6, "J")}},
		{"a computed word", "", "  inner[W]: { n: 2 }\n", nil},
		{"a failing const", "\nlocal const BAD = String(MAXI + 1)\n", "  inner[BAD]: { n: 2 }\n", []keyFoldFinding{{diag.E4101.Def().Code, builtFile, 21, "", ""}}},
	} {
		for _, active := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: ", inactive", true: ", active"}[active], func(t *testing.T) {
				got := keyFoldFindings(t, keyFoldBase+tc.decls, tc.amends, active)
				if !slices.Equal(got, tc.want) {
					t.Errorf("findings\n%v\nwant\n%v", got, tc.want)
				}
			})
		}
	}
}

// keyFoldFindings builds package a of base with a layer dev amending h by amends, active or not; the errors' code, file, line, layer and message (the message only for E1905).
func keyFoldFindings(t *testing.T, base, amends string, active bool) []keyFoldFinding {
	t.Helper()
	fsys := shopFS{
		shopDir + "/" + projectFile: {Data: []byte(shopProject)},
		shopDir + "/" + builtFile:   {Data: []byte(base)},
		shopDir + "/" + layerFile:   &fstest.MapFile{Data: []byte("package a\nlayer dev\n\namend h {\n" + amends + "}\n")},
	}
	var opt build.Options
	if active {
		opt.Layers = []string{devLayer}
	}
	p, err := build.Open(fsys, "/"+shopDir, opt)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Check(context.Background(), []string{builtPackage})
	if err != nil {
		t.Fatal(err)
	}
	var out []keyFoldFinding
	for _, f := range res.List {
		if f.Severity != diag.Error {
			continue
		}
		line, _ := res.Files.Position(f.Span.File, f.Span.Start)
		k := keyFoldFinding{code: f.Code, file: strings.TrimPrefix(res.Files.Path(f.Span.File), shopDir+"/"), line: line, layer: f.Layer}
		if f.Code == diag.E1905.Def().Code {
			k.message = f.Message
		}
		out = append(out, k)
	}
	return out
}

// tableKeyText is E1905 tableKey's message for the path inner[key] and computedKey, rendered by the registry.
func tableKeyText(t *testing.T, key string) string {
	t.Helper()
	set := &source.FileSet{}
	src, err := set.Add(layerFile, "/"+layerFile, []byte(key))
	if err != nil {
		t.Fatal(err)
	}
	bag := diag.NewBag(set, builtPackage)
	diag.E1905.AtTableKey(source.Span{File: src.ID, End: 1}, "inner["+key+"]", &value.Str{V: computedKey, T: types.StringType}).Report(bag)
	return bag.Findings()[0].Message
}

// keyFoldWorld is keyFoldBase's table let, a computed constant K that is no word, a layer naming it, and a let of its own file.
var keyFoldWorld = map[string]string{
	"a/a.canon":         "package a\n\nlocal record Node {\n  n: Int = 0\n}\n\nlocal record Cfg {\n  inner: table Node = { a { n: 1 } }\n}\n\nlocal let h: Cfg = {}\n",
	"a/k.canon":         "package a\n\nlocal const K = \"a\" + \" b\"\n",
	"a/dev.layer.canon": "package a\nlayer dev\n\namend h {\n  inner[K]: { n: 2 }\n}\n",
	"a/x.canon":         "package a\n\nlocal let other: Int = 1\n",
}

// EVALUATION.md §9.2, IMPLEMENTATION-PLAN §7.6 NFR-02, DECISIONS 564: across an edit elsewhere, a session keeps a computed key's E1905 and its fold, equal to a cold check.
func TestAmendKeyComputedConstRecheck(t *testing.T) {
	w := newWorld(t, keyFoldWorld)
	_, s, _ := w.session()
	for _, st := range []step{
		{"a/x.canon", "= 1", "= 2", true},
		{"a/x.canon", "= 2", "= 3", true},
	} {
		s = w.step(s, st)
	}
	if got := w.cold(); strings.Count(got, string(diag.E1905.Def().Code)) != 1 {
		t.Errorf("the key is not refused once:\n%s", got)
	}
}
