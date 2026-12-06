package canon

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The copy-chain rows' target, and their p: src's oo holds x (w 3) and y; {chain} copies src or its oo
// into the lets hk's {reader} reads through, none of them amended in p's own files.
const (
	ccTarget = "p:src.oo[x]"
	ccHead   = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\nrecord A {\n  oo: [S] keyed by name\n}\n\n" +
		"let src: A = { oo: [{ name: \"x\", w: 3 }, { name: \"y\" }] }\n\n{chain}\n"
	ccSrc = ccHead + "let hk: Bool = {reader}.hasKey(\"x\")\n\nlet hw: Int = {reader}.get(\"x\")?.w ?? 0\n"
)

// ccIndexSrc is ccHead with hi reading x's w by an index instead of hk and hw's key tests.
const ccIndexSrc = ccHead + "let hi: Int = {reader}[\"x\"].w\n"

// ccDev is layer dev amending let with line: replacing its oo whole with z and q, or amending y's w.
func ccDev(let, line string) string {
	return "package p\nlayer dev\n\namend " + let + " {\n  " + line + "\n}\n"
}

// The lines of dev: oo replaced whole by z and q, which holds no x, by z and its own x, or by src's oo
// restated; y's w amended, every x kept.
const (
	ccZQ = "oo: [{ name: \"z\", w: 1 }, { name: \"q\", w: 9 }]"
	ccZX = "oo: [{ name: \"z\", w: 1 }, { name: \"x\", w: 9 }]"
	ccSO = "oo: src.oo"
	ccYW = "oo.y.w: 4"
)

// ccChain is a copy chain of src: chain's lets, the one dev amends, the collection hk reads, and the
// line of dev that keeps x.
type ccChain struct {
	name, chain, amended, reader, keep string
}

// The two- and three-level chains: mid copies src, bb copies mid; m1 copies src, m2 copies m1, bb copies m2.
const (
	ccTwo   = "let mid: A = src\n\nlet bb: A = mid\n"
	ccThree = "let m1: A = src\n\nlet m2: A = m1\n\nlet bb: A = m2\n"
)

// ccChains are the copy chains: mid copying src, read itself; mid copying src, read through bb, amended
// at mid or at bb; m1 copying src, read through m2 and bb, amended at m1 or at m2.
func ccChains() []ccChain {
	return []ccChain{
		{"one-level", "let mid: A = src\n", "mid", "mid.oo", ccYW},
		{"two-level", ccTwo, "mid", "bb.oo", ccYW},
		{"two-level, the top copy amended", ccTwo, "bb", "bb.oo", ccYW},
		{"three-level, the first copy amended", ccThree, "m1", "bb.oo", ccYW},
		{"three-level, the second copy amended", ccThree, "m2", "bb.oo", ccYW},
	}
}

// ccFiles is the project of chain c reading by tmpl, with dev amending its amended let by line, or no
// layer for "".
func ccFiles(t *testing.T, tmpl string, c ccChain, line string) map[string][]byte {
	t.Helper()
	src := strings.NewReplacer("{chain}", c.chain, "{reader}", c.reader).Replace(tmpl)
	layers := map[string]string{}
	if line != "" {
		layers[inlDev] = ccDev(c.amended, line)
	}
	return inlLaw(t, src, layers)
}

// ccRefusedRow is a refused rename's source template, chain, dev's line, the active layers and the Detail.
type ccRefusedRow struct {
	name   string
	tmpl   string
	chain  ccChain
	line   string
	active []string
	detail string
}

// ccRefusedRows are each chain reading by tmpl, dev leaving no x, its own x or src's oo restated whole
// (DECISIONS 574), active or not; Detail lists the path the reads take, naming dev when inactive (506, 652).
func ccRefusedRows(tmpl string) []ccRefusedRow {
	lines := []struct{ name, line, read string }{{"no x", ccZQ, ".x"}, {"its own x", ccZX, "[x]"}, {"src's oo restated", ccSO, "[x]"}}
	worlds := []struct {
		name, under string
		active      []string
	}{{"dev active", "", []string{"dev"}}, {"dev inactive", ", under layer dev, which is not active", nil}}
	var rows []ccRefusedRow
	for _, c := range ccChains() {
		for _, l := range lines {
			for _, w := range worlds {
				rows = append(rows, ccRefusedRow{c.name + ", " + l.name + ", " + w.name, tmpl, c, l.line, w.active, "p:" + c.reader + l.read + w.under})
			}
		}
	}
	return rows
}

// API.md E12 (DECISIONS 506, 652): hk and hw read x through copies of src that dev, amending one, leaves
// with no x or its own: the rename, which would move hk under dev to true or hw from 9 to 1, is refused
// `computed` with dev active (506) or inactive (652, Detail naming dev), Layer empty, nothing written.
func TestRenameRefusedThroughCopyChain(t *testing.T) {
	for _, r := range ccRefusedRows(ccSrc) {
		t.Run(r.name, func(t *testing.T) { ccRefused(t, ccFiles(t, r.tmpl, r.chain, r.line), r.active, r.detail) })
	}
}

// API.md E12 (DECISIONS 506, 652): hi reads x's w by an index through the same copies: the rename, which
// would move hi under dev from 9 to 1 (or from an error to 1), is refused `computed` alike.
func TestRenameRefusedIndexThroughCopyChain(t *testing.T) {
	for _, r := range ccRefusedRows(ccIndexSrc) {
		t.Run(r.name, func(t *testing.T) { ccRefused(t, ccFiles(t, r.tmpl, r.chain, r.line), r.active, r.detail) })
	}
}

// ccRefused fails unless renaming src's x on files, active layers active, is refused `computed`, Layer
// empty, with detail, nothing written.
func ccRefused(t *testing.T, files map[string][]byte, active []string, detail string) {
	t.Helper()
	fsys := newWriteFS(files, nil)
	p, _ := logged(t, fsys, active...)
	_, err := p.Edit(context.Background(), Edit{Ops: []Op{Rename(ccTarget, Key("z"))}})
	var ne *NotEditableError
	if !errors.As(err, &ne) || ne.Reason != ReasonComputed || ne.Layer != "" || ne.Detail != detail {
		t.Errorf("API.md E12 (DECISIONS 506, 652): the rename gives %v, want computed, Layer empty, Detail %q", err, detail)
	}
	inlSame(t, fsys, files)
}

// API.md E11, E12 (DECISIONS 315, 506, 652): a pin. Every copy keeping x (no layer, or dev amending y's w),
// the rename applies, rewrites hk's and hw's tokens, and hk stays true and hw 3 in every world. s2 re-adopts
// src's oo: a judge reading any copy a layer amends without its initializer refuses it, failing this.
func TestRenameAppliesThroughKeptCopyChain(t *testing.T) {
	rows := []struct {
		name   string
		layer  bool
		active []string
	}{
		{"no layer", false, nil},
		{"dev keeping x, inactive", true, nil},
		{"dev keeping x, active", true, []string{"dev"}},
	}
	chains := append(ccChains(), ccChain{"a re-adopted collection", "let s2: [S] keyed by name = src.oo\n", "s2", "s2", "[y].w: 4"})
	for _, c := range chains {
		for _, r := range rows {
			t.Run(c.name+", "+r.name, func(t *testing.T) {
				line := ""
				if r.layer {
					line = c.keep
				}
				files := ccFiles(t, ccSrc, c, line)
				fsys := newWriteFS(files, nil)
				p, _ := logged(t, fsys, r.active...)
				res, err := p.Edit(context.Background(), Edit{Ops: []Op{Rename(ccTarget, Key("z"))}})
				if err != nil || !res.Applied {
					t.Fatalf("API.md E11 (DECISIONS 506): the rename gives %+v, %v, want it applied", res, err)
				}
				main, _ := fsys.ReadFile(inlMain)
				for _, want := range []string{c.reader + ".hasKey(\"z\")", c.reader + ".get(\"z\")"} {
					if !strings.Contains(string(main), want) {
						t.Errorf("API.md E11: p after the rename is\n%s\nwant it to hold %s", main, want)
					}
				}
				ccTrue(t, fsys, r.layer)
			})
		}
	}
}

// API.md E11, E12 (DECISIONS 315, 506, 652): a pin. hi reads x by an index through copies keeping x: the
// rename applies with dev active or not, rewrites hi's key, and hi stays 3 in the base and under dev.
func TestRenameIndexAppliesThroughKeptCopyChain(t *testing.T) {
	chains := append(ccChains(), ccChain{"a re-adopted collection", "let s2: [S] keyed by name = src.oo\n", "s2", "s2", "[y].w: 4"})
	for _, c := range chains {
		for _, active := range [][]string{nil, {"dev"}} {
			t.Run(c.name+", layers ["+strings.Join(active, "")+"]", func(t *testing.T) {
				fsys := newWriteFS(ccFiles(t, ccIndexSrc, c, c.keep), nil)
				p, _ := logged(t, fsys, active...)
				if res, err := p.Edit(context.Background(), Edit{Ops: []Op{Rename(ccTarget, Key("z"))}}); err != nil || !res.Applied {
					t.Fatalf("API.md E11 (DECISIONS 506): the rename gives %+v, %v, want it applied", res, err)
				}
				if main, _ := fsys.ReadFile(inlMain); !strings.Contains(string(main), c.reader+"[\"z\"].w") {
					t.Errorf("API.md E11: p after the rename is\n%s\nwant hi's index rewritten", main)
				}
				ccIndexKept(t, fsys)
			})
		}
	}
}

// ccIndexKept fails unless hi is 3 in the base and under dev.
func ccIndexKept(t *testing.T, fsys *writeFS) {
	t.Helper()
	for _, layers := range [][]string{nil, {"dev"}} {
		fresh, err := Open("/law", Options{FS: fsys, Layers: layers})
		if err != nil {
			t.Fatal(err)
		}
		if hi := valueText(t, fresh, "p:hi"); hi != "3" {
			t.Errorf("API.md E12 (DECISIONS 652): under %v, hi is %s after the rename, want 3", layers, hi)
		}
		_ = fresh.Close()
	}
}

// ccTrue fails unless hk is true and hw 3 in the base, and under dev when layered.
func ccTrue(t *testing.T, fsys *writeFS, layered bool) {
	t.Helper()
	worlds := [][]string{nil}
	if layered {
		worlds = append(worlds, []string{"dev"})
	}
	for _, layers := range worlds {
		fresh, err := Open("/law", Options{FS: fsys, Layers: layers})
		if err != nil {
			t.Fatal(err)
		}
		if hk, hw := valueText(t, fresh, inlHK), valueText(t, fresh, "p:hw"); hk != "true" || hw != "3" {
			t.Errorf("API.md E12 (DECISIONS 652): under %v, hk is %s and hw %s after the rename, want true and 3", layers, hk, hw)
		}
		_ = fresh.Close()
	}
}
