package canon_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// replacedOnlySrc is p: second's oo holds one entry, x (w 3), bb spreads second; {more} reads x beside them.
const replacedOnlySrc = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\n" +
	"record A {\n  id: String\n  oo: [S] keyed by name\n}\n\n" +
	"let aa: [A] keyed by id = [\n  { id: \"first\", oo: [{ name: \"x\", w: 2 }] },\n" +
	"  { id: \"second\", oo: [{ name: \"x\", w: 3 }] },\n]\n\n" +
	"let bb: A = { ...aa.second, id: \"third\" }\n\n{more}"

// replacedTwoSrc is replacedOnlySrc with second's oo holding y beside x: bb's copy keeps y shared.
var replacedTwoSrc = strings.Replace(replacedOnlySrc, "oo: [{ name: \"x\", w: 3 }] }", "oo: [{ name: \"x\", w: 3 }, { name: \"y\" }] }", 1)

// replacedIntSrc is replacedOnlySrc keyed by an Int: second's oo holds the one entry 1.
const replacedIntSrc = "package p\n\nrecord S {\n  n: Int\n  w: Int = 0\n}\n\n" +
	"record A {\n  id: String\n  oo: [S] keyed by n\n}\n\n" +
	"let aa: [A] keyed by id = [\n  { id: \"first\", oo: [{ n: 1, w: 2 }] },\n" +
	"  { id: \"second\", oo: [{ n: 1, w: 3 }] },\n]\n\n" +
	"let bb: A = { ...aa.second, id: \"third\" }\n\n{more}"

// replacedTableSrc is replacedOnlySrc with oo a table: second's holds the one entry x.
const replacedTableSrc = "package p\n\nrecord S {\n  w: Int = 0\n}\n\n" +
	"record A {\n  id: String\n  oo: table S\n}\n\n" +
	"let aa: [A] keyed by id = [\n  { id: \"first\", oo: { x { w: 2 } } },\n" +
	"  { id: \"second\", oo: { x { w: 3 } } },\n]\n\n" +
	"let bb: A = { ...aa.second, id: \"third\" }\n\n{more}"

// replacedLibSrc is q, the package holding aa in the cross-package row; replacedLibUse is p's bb spreading it.
const (
	replacedLib    = "q/q.canon"
	replacedLibSrc = "package q\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\n" +
		"record A {\n  id: String\n  oo: [S] keyed by name\n}\n\n" +
		"let aa: [A] keyed by id = [\n  { id: \"first\", oo: [{ name: \"x\", w: 2 }] },\n" +
		"  { id: \"second\", oo: [{ name: \"x\", w: 3 }] },\n]\n"
	replacedLibUse = "package p\n\nimport q\n\nlet bb: q.A = { ...q.aa.second, id: \"third\" }\n\n{more}"
)

// The layers amending bb: each replaces, in place, the entry x bb's copy shared with second
// (DECISIONS 486, 491, 574), with a literal or with an existing value.
const (
	replacedOnlyLayer  = "package p\nlayer dev\n\namend bb {\n  oo.x: { name: \"x\", w: 5 }\n}\n"
	replacedValueLayer = "package p\nlayer dev\n\namend bb {\n  oo.x: aa.first.oo.x\n}\n"
	replacedIntLayer   = "package p\nlayer dev\n\namend bb {\n  oo[1]: { n: 1, w: 5 }\n}\n"
	replacedTableLayer = "package p\nlayer dev\n\namend bb {\n  oo.x: { w: 5 }\n}\n"
)

// replacedWith is src with more, formatted, beside layer as p/dev.layer.canon.
func replacedWith(t *testing.T, src, layer, more string) map[string]string {
	t.Helper()
	text := formatted(t, srcMain, strings.ReplaceAll(src, "{more}", more))
	return map[string]string{srcMain: text, sharedLayer: layer}
}

// replacedFiles is replacedOnlySrc with more beside replacedOnlyLayer.
func replacedFiles(t *testing.T, more string) map[string]string {
	t.Helper()
	return replacedWith(t, replacedOnlySrc, replacedOnlyLayer, more)
}

// API.md R7, E11 (DECISIONS 489, 506, 574): with the layer replacing the only entry bb shared with second,
// Refs of second's x lists rw's read, which Rename rewrites, beside the layer line's two key refs.
func TestRefsListsReadUnderReplacedOnlyEntry(t *testing.T) {
	p, _ := sharedOpen(t, replacedFiles(t, "let rw: Int = bb.oo.x.w\n"), []string{"dev"})
	refs, err := p.Refs(context.Background(), secondX)
	if err != nil {
		t.Fatalf("API.md R7: Refs: %v", err)
	}
	const want = "layer p/dev.layer.canon:5, layer p/dev.layer.canon:5, code p/p.canon:20"
	if got := sharedRefs(refs.Refs); got != want {
		t.Errorf("API.md R7 (DECISIONS 489, 506, 574): the refs of %s are\n%q, want\n%q", secondX, got, want)
	}
}

// replacedRow is a read beside src, under layer (or layers by file, active the stack), of the entry target
// renamed to to (a string key z when nil).
type replacedRow struct {
	name, src, layer, more string
	layers                 map[string]string
	active                 []string
	lib                    string // q's source, when the target is q's
	target                 string
	to                     canon.Lit
	rejected               bool // the re-check refuses the rename (E19), as a layer value read keyed x does
	stuck                  bool // active, the rename is refused `computed` (E12)
	keyed                  bool // the read's value holds the key, which the rename follows
}

// The read forms of x through bb, or a copy of it.
const (
	readSelector = "let rw: Int = bb.oo.x.w\n"
	readIndex    = "let ix: Int = bb.oo[\"x\"].w\n"
	readHasKey   = "let hk: Bool = bb.oo.hasKey(\"x\")\n"
	readGet      = "let g: Bool = bb.oo.get(\"x\") != none\n"
	readFind     = "let g: Bool = bb.oo.find(\"x\") != none\n"
	readValueRef = "let rv: ref bb.oo = \"x\"\n"
	readMapKey   = "let mk: {ref bb.oo: Int} = { x: 1 }\n"
)

// twiceLayer replaces bb's x in place after stackedEntry did: two layers each replacing x in place.
const twiceLayer = "package p\nlayer c\n\namend bb {\n  oo.x: { name: \"x\", w: 6 }\n}\n"

// replacedRows are the read forms the parity test renames under (DECISIONS 574's list).
func replacedRows() []replacedRow {
	one := func(name, more string) replacedRow {
		return replacedRow{name: name, src: replacedOnlySrc, layer: replacedOnlyLayer, more: more}
	}
	two := func(name, more string) replacedRow {
		return replacedRow{name: name, src: replacedTwoSrc, layer: replacedOnlyLayer, more: more}
	}
	keyed := func(r replacedRow) replacedRow { r.keyed = true; return r }
	rows := []replacedRow{
		one("selector", readSelector), one("string index", readIndex), one("hasKey", readHasKey),
		one("get", readGet), one("find", readFind),
		keyed(one("map key", readMapKey)), keyed(one("value ref", readValueRef)),
		one("through a copy", "let dd: A = { ...bb }\n\nlet rd: Int = dd.oo.x.w\n"),
		one("through a copy's entry (a pin: right at HEAD)", "let ee: [A] keyed by id = [{ ...bb, id: \"e\" }]\n\nlet re: Int = ee.e.oo.x.w\n"),
		two("two entries string index", readIndex), two("two entries hasKey", readHasKey),
		{name: "replaced by an existing value", src: replacedOnlySrc, layer: replacedValueLayer, more: readSelector, rejected: true},
		{name: "Int key", src: replacedIntSrc, layer: replacedIntLayer, more: "let rw: Int = bb.oo[1].w\n", target: "p:aa[second].oo[1]", to: canon.Int(2)},
		{name: "table", src: replacedTableSrc, layer: replacedTableLayer, more: readSelector},
		{name: "another package's entry", src: replacedLibUse, layer: replacedOnlyLayer, more: readSelector, lib: replacedLibSrc, target: "q:aa[second].oo[x]"},
		{name: "a map value's keyed list (a pin: right at HEAD)", src: replacedOnlySrc, layer: mapValueLayer, more: readMapValue},
		{name: "two layers each in place", src: replacedOnlySrc, more: readSelector,
			layers: map[string]string{stackedB: stackedEntry, stackedC: twiceLayer}, active: []string{"b", "c"}},
	}
	for _, f := range readForms {
		rows = append(rows, replacedRow{name: "in place then whole " + f.name, src: replacedOnlySrc, more: f.more, stuck: true,
			layers: map[string]string{stackedA: stackedWhole, stackedB: stackedEntry}, active: []string{"b", "a"}})
	}
	for _, f := range fieldForms {
		fieldThen := map[string]string{stackedA: fieldLayer, stackedB: stackedEntry}
		rows = append(rows,
			replacedRow{name: "field then in place " + f.name, src: replacedOnlySrc, more: f.more, keyed: f.keyed, layers: fieldThen, active: []string{"a", "b"}},
			replacedRow{name: "in place then field " + f.name, src: replacedOnlySrc, more: f.more, keyed: f.keyed, layers: fieldThen, active: []string{"b", "a"}})
	}
	return rows
}

// readMapValue reads x through a map value, a copy of second held in hh's map; mapValueLayer replaces that
// copy's x in place (an amend path starts with a field name: GRAMMAR.md amendPath, so the map is a field's).
const (
	readMapValue = "record H {\n  id: String\n  mp: {String: A}\n}\n\n" +
		"let hh: H = { id: \"h\", mp: { \"k\": { ...aa.second, id: \"m\" } } }\n\nlet rm: Int = hh.mp[\"k\"].oo.x.w\n"
	mapValueLayer = "package p\nlayer dev\n\namend hh {\n  mp[\"k\"].oo.x: { name: \"x\", w: 5 }\n}\n"
)

// fieldLayer amends a field of bb's x: a copy of second's x that is bb's own (DECISIONS 486).
const fieldLayer = "package p\nlayer a\n\namend bb {\n  oo.x.w: 9\n}\n"

// fieldForms are the reads stacked with fieldLayer: a selector, a value ref and a map key.
var fieldForms = []struct {
	name, more string
	keyed      bool
}{
	{"selector", readSelector, false}, {"value ref", readValueRef, true}, {"map key", readMapKey, true},
}

// readForms are the key reads of x through bb, each form once.
var readForms = []struct{ name, more string }{
	{"selector", readSelector}, {"string index", readIndex}, {"hasKey", readHasKey}, {"get", readGet}, {"find", readFind},
}

// API.md R7, E11, E12, E19, E22 (DECISIONS 489, 506, 574): Refs lists exactly the lines, in every file, that
// Rename rewrites (the target's key line aside) and the read keeps its value under the same layers, or the
// rename is refused and writes nothing; the Undo gives every file back.
func TestRefsRenameParityUnderReplacedEntry(t *testing.T) {
	for _, r := range replacedRows() {
		for _, on := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s active %v", r.name, on), func(t *testing.T) {
				replacedParity(t, r, on)
			})
		}
	}
}

// files are r's files, formatted, and its active layers when on.
func (r replacedRow) files(t *testing.T, on bool) (map[string]string, []string) {
	t.Helper()
	files := replacedWith(t, r.src, r.layer, r.more)
	if r.layers != nil {
		delete(files, sharedLayer)
		maps.Copy(files, r.layers)
	}
	if r.lib != "" {
		files[replacedLib] = formatted(t, replacedLib, r.lib)
	}
	if !on {
		return files, nil
	}
	if r.active == nil {
		return files, []string{"dev"}
	}
	return files, r.active
}

// replacedParity renames r's target, its layers active when on, and checks Refs and the read against the rewrite.
func replacedParity(t *testing.T, r replacedRow, on bool) {
	t.Helper()
	files, layers := r.files(t, on)
	target, to := cmp.Or(r.target, secondX), r.to
	if to == nil {
		to = canon.Key("z")
	}
	p, m := sharedOpen(t, files, layers)
	ctx := context.Background()
	refs, err := p.Refs(ctx, target)
	if err != nil {
		t.Fatalf("API.md R7: Refs: %v", err)
	}
	listed, readAt := refLines(refs.Refs), "p:"+readLet(r.more)
	before := valueText(t, p, readAt)
	worlds := activeWorlds(layers)
	inWorlds := worldValues(t, files, worlds, readAt)
	res, err := p.Edit(ctx, canon.Edit{Ops: []canon.Op{canon.Rename(target, to)}})
	if refusedRename(t, r, on, err) {
		if len(listed) == 0 {
			t.Errorf("API.md R7 (DECISIONS 574): Refs of %s lists no read", target)
		}
		sameFiles(t, "API.md E19: refused, yet written", m, files)
		return
	}
	if changed := changedLines(t, m, files); !slices.Equal(listed, changed) {
		t.Errorf("API.md R7, E11 (DECISIONS 489, 574): Refs lists lines %v, the rename changes %v", listed, changed)
	}
	after := worldValues(t, written(t, m, files), worlds, readAt)
	for i, w := range append([][]string{layers}, worlds...) {
		was, now := before, valueText(t, p, readAt)
		if i > 0 {
			was, now = inWorlds[i-1], after[i-1]
		}
		if r.keyed {
			was = strings.ReplaceAll(was, "x", "z")
		}
		if now != was {
			t.Errorf("API.md E12 (DECISIONS 506, 574): under layers %v, %s is %s after the rename, %s before: the read was retargeted", w, readAt, now, was)
		}
	}
	if _, err := p.Edit(ctx, canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil {
		t.Fatalf("API.md E22: the Undo: %v", err)
	}
	sameFiles(t, "API.md E22: after the Undo", m, files)
}

// activeWorlds are the worlds beside the session's stack whose reads an edit must keep: no layer, and each
// active layer alone (API.md E12, E18; DECISIONS 506). An inactive layer's world is re-checked for errors only.
func activeWorlds(layers []string) [][]string {
	if len(layers) == 0 {
		return nil
	}
	worlds := [][]string{nil}
	if len(layers) == 1 {
		return worlds // the one layer alone is the session's stack
	}
	for _, l := range layers {
		worlds = append(worlds, []string{l})
	}
	return worlds
}

// worldValues is the value at path in files under each world, each opened apart.
func worldValues(t *testing.T, files map[string]string, worlds [][]string, path string) []string {
	t.Helper()
	var out []string
	for _, w := range worlds {
		p, _ := sharedOpen(t, files, w)
		out = append(out, valueText(t, p, path))
	}
	return out
}

// written is every file of files as m now holds it.
func written(t *testing.T, m *memFS, files map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		out[name] = read(t, m, name)
	}
	return out
}

// readLet is the last let more declares: the read a row renames under.
func readLet(more string) string {
	all := letName.FindAllStringSubmatch(more, -1)
	return all[len(all)-1][1]
}

// refusedRename reports err a refusal, failing unless it is the one r allows: the re-check's rejection for
// a rejected row, whose layer file E18 re-checks active or not, and for a stuck row inactive, whose whole
// layer alone the rewritten read breaks (E18); `computed` for a stuck row, active; else none.
func refusedRename(t *testing.T, r replacedRow, on bool, err error) bool {
	t.Helper()
	var rej *canon.RejectedError
	var ne *canon.NotEditableError
	switch {
	case err == nil:
		if r.rejected || r.stuck && on {
			t.Errorf("API.md E12, E19: the rename applies, want it refused")
		}
		return false
	case (r.rejected || r.stuck && !on) && errors.As(err, &rej), r.stuck && on && errors.As(err, &ne) && ne.Reason == canon.ReasonComputed:
		return true
	}
	t.Fatalf("API.md E11: the rename: %v", err)
	return true
}

// refLines are the sorted `file:line` places of refs, any kind.
func refLines(refs []canon.Ref) []string {
	var out []string
	for _, r := range refs {
		out = append(out, fmt.Sprintf("%s:%d", r.File, r.Line))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// changedLines are the sorted `file:line` places where m's files differ from before, the target's own
// key line aside.
func changedLines(t *testing.T, m *memFS, before map[string]string) []string {
	t.Helper()
	var out []string
	for _, name := range slices.Sorted(maps.Keys(before)) {
		b, a := strings.Split(before[name], "\n"), strings.Split(read(t, m, name), "\n")
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] && !strings.Contains(b[i], "id: \"second\"") {
				out = append(out, fmt.Sprintf("%s:%d", name, i+1))
			}
		}
	}
	slices.Sort(out)
	return out
}

// API.md R11 (DECISIONS 489, 574): with the layer replacing the only entry bb shared, alone or after a field
// amendment of it, a value ref and a map key keyed x are edges to bb's own x and to second's x, the entry it
// replaced: both refs, both edges, each edge a value or key ref Refs lists for its target.
func TestGraphEdgesUnderReplacedEntry(t *testing.T) {
	rows := []struct{ more, edge string }{{readValueRef, "p:rv false"}, {readMapKey, "p:mk[x] false"}}
	for _, r := range rows {
		single := replacedFiles(t, r.more)
		fieldThen := map[string]string{srcMain: single[srcMain], stackedA: fieldLayer, stackedB: stackedEntry}
		bothEdges(t, single, []string{"dev"}, r.edge)
		bothEdges(t, fieldThen, []string{"a", "b"}, r.edge)
	}
}

// bothEdges fails unless, under layers, edge is the one edge to bb's x and the one to second's x.
func bothEdges(t *testing.T, files map[string]string, layers []string, edge string) {
	t.Helper()
	p, _ := sharedOpen(t, files, layers)
	got := edgesTo(t, p, bbX, secondX)
	for _, id := range []string{bbX, secondX} {
		if !slices.Equal(got[id], []string{edge}) {
			t.Errorf("API.md R11 (DECISIONS 489, 574): under %v the edges to %s are %v, want [%s]", layers, id, got[id], edge)
		}
	}
}

// The pins: a read through a collection a line replaced whole stays stuck (DECISIONS 506, 574).
const (
	stackedA     = "p/a.layer.canon"
	stackedB     = "p/b.layer.canon"
	stackedC     = "p/c.layer.canon"
	stackedWhole = "package p\nlayer a\n\namend bb {\n  oo: [{ name: \"x\" }]\n}\n"
	stackedEntry = "package p\nlayer b\n\namend bb {\n  oo.x: { name: \"x\", w: 5 }\n}\n"
	mixedLayer   = "package p\nlayer dev\n\namend bb {\n  oo: [aa.second.oo.y, { name: \"x\" }]\n}\n"
)

// API.md R7, E12, E19 (DECISIONS 506, 574): a pin. Layer a replaces bb's oo whole, layer b then replaces
// its x in place: b's x stands for a's, never for second's, so rw's read stays stuck and the rename is
// refused `computed` naming bb's x, nothing written. Routing an entry's ancestors' history in lists it.
func TestRenameRefusedUnderStackedWholeLayer(t *testing.T) {
	src := formatted(t, srcMain, strings.ReplaceAll(replacedOnlySrc, "{more}", readSelector))
	files := map[string]string{srcMain: src, stackedA: stackedWhole, stackedB: stackedEntry}
	replacedRefused(t, files, []string{"a", "b"}, "p:bb.oo[x]")
}

// API.md R7, E12, E19 (DECISIONS 506, 574): a pin. A line replacing bb's oo whole with a literal holding
// second's y beside its own x leaves rw's read stuck: refused `computed`, nothing written.
func TestRenameRefusedUnderMixedLiteral(t *testing.T) {
	files := replacedWith(t, replacedTwoSrc, mixedLayer, readSelector)
	replacedRefused(t, files, []string{"dev"}, "p:bb.oo[x]")
}

// API.md R7, R11, E12 (DECISIONS 489, 574): a pin. rr, a ref converted from bb's x, which the layer
// replaced in place, is a computed ref of bb's x and of second's, an edge to each, and refuses the
// rename `computed` naming it, nothing written.
func TestRenameRefusedForComputedUnderReplacedEntry(t *testing.T) {
	files := replacedFiles(t, "let rr: ref bb.oo = bb.oo.x\n")
	replacedRefused(t, files, []string{"dev"}, "p:rr")
	p, _ := sharedOpen(t, files, []string{"dev"})
	got := edgesTo(t, p, bbX, secondX)
	for _, id := range []string{bbX, secondX} {
		if !slices.Equal(got[id], []string{"p:rr true"}) {
			t.Errorf("API.md R11 (DECISIONS 489, 574): the edges to %s are %v, want [p:rr true]", id, got[id])
		}
	}
}

// replacedRefused renames second's x to z under layers in files: refused `computed` with Detail detail,
// nothing written (API.md E12, E19).
func replacedRefused(t *testing.T, files map[string]string, layers []string, detail string) {
	t.Helper()
	p, m := sharedOpen(t, files, layers)
	_, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Rename(secondX, canon.Key("z"))}})
	var ne *canon.NotEditableError
	if !errors.As(err, &ne) || ne.Reason != canon.ReasonComputed || ne.Detail != detail {
		t.Errorf("API.md E12 (DECISIONS 506, 574): the rename gives %v, want computed with Detail %q", err, detail)
	}
	sameFiles(t, "API.md E19: refused, yet written", m, files)
}

// API.md R7, E12, E19 (DECISIONS 506, 574): layer b replaces bb's x in place, then layer a replaces bb's oo
// whole. b's x, which a's list replaced, stands in its own place for second's x, a's for none: each read
// form is listed, stays stuck, and the rename is refused `computed` naming bb's x, nothing written.
func TestRenameRefusedUnderInPlaceThenWhole(t *testing.T) {
	for _, f := range readForms {
		t.Run(f.name, func(t *testing.T) {
			src := formatted(t, srcMain, strings.ReplaceAll(replacedOnlySrc, "{more}", f.more))
			files := map[string]string{srcMain: src, stackedA: stackedWhole, stackedB: stackedEntry}
			stack := []string{"b", "a"}
			p, _ := sharedOpen(t, files, stack)
			refs, err := p.Refs(context.Background(), secondX)
			if read := fmt.Sprintf("%s:%d", srcMain, lineOf(src, "let "+readLet(f.more)+":")); err != nil || !slices.Contains(refLines(refs.Refs), read) {
				t.Errorf("API.md R7 (DECISIONS 574): Refs of %s = %v, %v, want the read at %s", secondX, refs, err, read)
			}
			replacedRefused(t, files, stack, "p:bb.oo[x]")
		})
	}
}

// keyChangeLayer replaces bb's x in place with an entry keyed q.
const keyChangeLayer = "package p\nlayer dev\n\namend bb {\n  oo.x: { name: \"q\" }\n}\n"

// API.md R7, E19 (DECISIONS 574): a replacement that changes the key leaves no entry of bb at x: Refs
// lists nothing, and the rename, whose re-check finds the read broken, is rejected with nothing written.
func TestRenameRejectedUnderKeyChangingReplacement(t *testing.T) {
	files := replacedWith(t, replacedOnlySrc, keyChangeLayer, readSelector)
	p, m := sharedOpen(t, files, []string{"dev"})
	ctx := context.Background()
	if refs, err := p.Refs(ctx, secondX); err != nil || len(refs.Refs) != 0 {
		t.Errorf("API.md R7 (DECISIONS 574): Refs of %s = %v, %v, want none", secondX, refs, err)
	}
	_, err := p.Edit(ctx, canon.Edit{Ops: []canon.Op{canon.Rename(secondX, canon.Key("z"))}})
	var rej *canon.RejectedError
	if !errors.As(err, &rej) {
		t.Errorf("API.md E19: the rename gives %v, want it rejected", err)
	}
	sameFiles(t, "API.md E19: rejected, yet written", m, files)
}
