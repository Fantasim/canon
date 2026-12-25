//go:build linux

package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// valueShape is what the bench reads of a value of any kind (log 2026-12-14 04:05, R4): a table or keyed list has rows,
// counted per row and looked up by key (B3); any other value, a record holding a table's rows included, is measured
// whole, per value, with no B3.
type valueShape struct {
	rows    int    // the rows; 1 for a value measured whole
	hasRows bool   // a table or a keyed list
	table   bool   // a table, whose rows carry their id
	key     string // the last row's key, "" when there is none to look up (no rows, an enum key)
	intKey  bool   // the key is an integer
}

// shapeOf is the shape of value v, read before the package is made light.
func shapeOf(v *ir.Value) valueShape {
	switch x := v.V.(type) {
	case *value.Table:
		s := valueShape{rows: len(x.Entries), hasRows: true, table: true}
		if n := len(x.Entries); n > 0 {
			s.key, s.intKey = keyText(x.Entries[n-1].Ident)
		}
		return s
	case *value.List:
		if l, ok := x.T.Base().(*types.ListType); ok && l.KeyedBy != nil {
			s := valueShape{rows: len(x.Elems), hasRows: true}
			last, ok := lastRecord(x)
			if ok && l.KeyedBy.Type.Base().Kind() != types.Enum {
				s.key, s.intKey = keyText(last.Ident)
			}
			return s
		}
	}
	return valueShape{rows: 1}
}

// lastRecord is the last element of a keyed list, a record.
func lastRecord(l *value.List) (*value.Record, bool) {
	if len(l.Elems) == 0 {
		return nil, false
	}
	r, ok := l.Elems[len(l.Elems)-1].(*value.Record)
	return r, ok && r.Ident != nil
}

// keyText is the text of an entry's key and whether it is an integer.
func keyText(id *value.Identity) (string, bool) {
	if id == nil {
		return "", false
	}
	return id.Key.Text(), id.Key.IsInt
}

// orderBytes is the bytes of the head's key order the reader keeps (a uint32 per row of a table or keyed list), which
// B6 (a) leaves out.
func (s valueShape) orderBytes(rows int64) int64 {
	if !s.hasRows {
		return 0
	}
	return orderBytesPerRow * rows
}

// goTokens are the harness's Go expressions for the value: the row lookup, the row count and the bytes of the rows'
// ids (a table's).
func (s valueShape) goTokens() []string {
	find, rows, ids := goFindWhole, goRowsWhole, goIDsNone
	if s.hasRows {
		find, rows = goFindRows, goRowsRows
	}
	if s.table {
		ids = goIDsTable
	}
	return []string{tokFind, find, tokRows, rows, tokIDs, ids}
}

// cxxTokens are the harness's C++ expressions for the value, as goTokens; open is its from-bytes entry.
func (s valueShape) cxxTokens(open string) []string {
	find, rows, ids := cxxFindWhole, cxxRowsWhole, cxxIDsNone
	switch {
	case s.key != "" && s.intKey:
		find = cxxFindInt
	case s.key != "":
		find = cxxFindStr
	}
	if s.hasRows {
		rows = cxxRowsRows
	}
	if s.table {
		ids = cxxIDsTable
	}
	return []string{tokOpen, open, tokFind, find, tokRows, rows, tokIDs, ids}
}

// tsTokens are the harness's TypeScript key conversion and whether the value has rows.
func (s valueShape) tsTokens() []string {
	key := tsKeyStr
	if s.intKey {
		key = tsKeyInt
	}
	return []string{tokKey, key, tokHasRows, strconv.FormatBool(s.hasRows)}
}

// cxxOpenOf is v's from-bytes entry in data emit e of p, as the C++ driver opens it (CODEGEN.md §5.9): its container's Open, its own record's static Open when v is its only value, or the free Open<V> of a value FreeLoader names (another package's record, or an own class two or more values share).
func cxxOpenOf(p *ir.Package, e *ir.Emit, v *ir.Value) string {
	pl := ir.PlanCppNames(p, e)
	ns := e.Namespace + scopeSep
	rec, ok := v.Type.Named.(*ir.Record)
	switch {
	case v.Type.Kind != types.Record || !ok:
		return ns + pl.ContainerName(v) + scopeSep + ir.CppOpen
	case pl.FreeLoader(v) != "":
		return ns + pl.OpenName(v)
	}
	return ns + pl.TypeName(rec) + scopeSep + ir.CppOpen
}

// DECISIONS 692, CODEGEN.md §3.3, §5.9: the harness opens a value of a record class two or more values share by its free Open<V>, and a class's only value by the class's static Open.
func TestCxxOpenOfShared(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, projectFileName, []byte(text(t, textSharedProject)))
	write(t, dir, sharedSource, []byte(text(t, textSharedSource)))
	p := packageNamed(t, analyseAll(t, dir), sharedPackage)
	e := need(t, emitOf(p, ir.TargetCpp, ir.ModeData), p, "cpp data emit")
	want := map[string]string{"alpha": "sh::shared::OpenAlpha", "beta": "sh::shared::OpenBeta", "solo": "sh::shared::Lone::Open"}
	for _, v := range p.Values {
		w, ok := want[v.Name]
		if !ok {
			continue
		}
		if got := cxxOpenOf(p, e, v); got != w {
			t.Errorf("%s: opened by %s, want %s", v.Name, got, w)
		}
		delete(want, v.Name)
	}
	if len(want) > 0 {
		t.Errorf("values not found: %v", want)
	}
}

// cxxSlackOf is the C++ types harness's sum of the spare capacity of record's list-of-record fields in p, the decoder's growth slack B6 (a) leaves out (log 2026-12-15); "0LL" when it has none.
func cxxSlackOf(p *ir.Package, e *ir.Emit, record string) string {
	pl := ir.PlanCppNames(p, e)
	var terms []string
	for _, t := range p.Types {
		r, ok := t.(*ir.Record)
		if !ok || r.Name != record {
			continue
		}
		for _, f := range r.Fields {
			if listOfRecords(f.Type) {
				getter, _ := pl.FieldGetter(f)
				terms = append(terms, fmt.Sprintf(cxxSlackFmt, getter))
			}
		}
	}
	if len(terms) == 0 {
		return cxxIDsNone
	}
	return strings.Join(terms, cxxPlus)
}

// listOfRecords reports whether a field's type t is a list whose elements are records, rows (an optional field's type
// is its list's, the field marked Optional).
func listOfRecords(t ir.TypeRef) bool {
	return t.Kind == types.List && t.Elem != nil && t.Elem.Kind == types.Record
}

// shapesFixture is the shapes fixture written in dir: a record holding lists and an enum-keyed list; the IR of its package.
func shapesFixture(t *testing.T, dir string) *ir.Package {
	t.Helper()
	write(t, dir, projectFileName, []byte(text(t, textFixtureProject)))
	write(t, dir, fixtureSource, []byte(text(t, textFixtureShapes)))
	return packageNamed(t, analyseAll(t, dir), fixturePackage)
}

// slackProbe builds the shapes fixture in dir and runs the probe of the harness's Slack, compiled by g++, over a
// Holder whose optional list of rows has spare capacity: the slack Slack gives and the vector's own.
func slackProbe(t *testing.T, dir string, fx *ir.Package) (got, direct int64) {
	t.Helper()
	p, err := build.Open(build.OS(), dir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Build(context.Background(), build.BuildOptions{}); err != nil {
		t.Fatal(err)
	}
	e := need(t, emitOf(fx, ir.TargetCpp, ir.ModeTypes), fx, fixturePackage)
	work := t.TempDir()
	write(t, work, cxxProbeMain, []byte(replaced(text(t, textCxxProbe), tokTypesHeader, headerOf(fx),
		tokTypesClass, e.Namespace+scopeSep+fixtureHolder, tokSlackFns, text(t, textCxxSlack), tokJSON, fixtureHolderJSON)))
	sources, includes := (&subject{dir: dir, all: []*ir.Package{fx}}).cxxSources(fx, e)
	exe := filepath.Join(work, cxxProbeExe)
	if _, err := exec.LookPath(cxxCompilers[0]); err != nil {
		t.Fatalf("%s is required: %v", cxxCompilers[0], err)
	}
	linkCxx(t, cxxJob{cxxCompilers[0], work, exe, includes}, append(sources, filepath.Join(work, cxxProbeMain))...)
	l := fields(t, start(t, exec.Command(exe), ""), keySlack, fixtureMaybe, fixtureDirect)[0]
	return l[fixtureMaybe], l[fixtureDirect]
}

// R4 of log 2026-12-14 04:05: a table is looked up by its last row's string key, a keyed list by its last element's integer key, a record value is one value with nothing to look up; the harnesses get the matching expressions.
func TestShapeOf(t *testing.T) {
	dir := t.TempDir()
	writeStandIn(t, dir)
	all := analyseAll(t, dir)
	p := packageNamed(t, all, standInPackageName)
	want := map[string]valueShape{
		tableName:   {rows: standInItems, hasRows: true, table: true, key: standInLastItem},
		standInList: {rows: standInBigRows, hasRows: true, key: standInLastBig, intKey: true},
		standInTree: {rows: 1},
	}
	for _, v := range p.Values {
		w, ok := want[v.Name]
		if !ok {
			continue
		}
		if got := shapeOf(v); got != w {
			t.Errorf("%s: shape %+v, want %+v", v.Name, got, w)
		}
		delete(want, v.Name)
	}
	if len(want) > 0 {
		t.Errorf("values not found: %v", want)
	}
	if got := (valueShape{rows: 1}).cxxTokens(""); got[3] != cxxFindWhole || got[7] != cxxIDsNone {
		t.Errorf("a value read whole: C++ tokens %q", got)
	}
	fx := shapesFixture(t, t.TempDir())
	tints := fx.Values[slices.IndexFunc(fx.Values, func(v *ir.Value) bool { return v.Name == fixtureTints })]
	if got, want := shapeOf(tints), (valueShape{rows: fixtureTintRows, hasRows: true}); got != want {
		t.Errorf("an enum-keyed list (owed 157): shape %+v, want %+v, no key and so no B3", got, want)
	}
}

// Log 2026-12-15: the C++ types harness subtracts the spare capacity of each list of rows the JSON text's record holds, and of nothing else.
func TestCxxSlackOf(t *testing.T) {
	dir := t.TempDir()
	writeStandIn(t, dir)
	all := analyseAll(t, dir)
	for _, c := range []struct{ pkg, record, want string }{
		{standInFilePackage, itemFileRecord, standInItemsSlack},
		{standInPackageName, standInNode, standInKidsSlack},
		{standInPackageName, standInLevel, cxxIDsNone},
	} {
		p := packageNamed(t, all, c.pkg)
		e := need(t, emitOf(p, ir.TargetCpp, ir.ModeTypes), p, c.pkg)
		if got := cxxSlackOf(p, e, c.record); got != c.want {
			t.Errorf("%s.%s: %q, want %q", c.pkg, c.record, got, c.want)
		}
	}
	fxDir := t.TempDir()
	fx := shapesFixture(t, fxDir)
	if got := cxxSlackOf(fx, need(t, emitOf(fx, ir.TargetCpp, ir.ModeTypes), fx, fixturePackage), fixtureHolder); got != fixtureHolderSlack {
		t.Errorf("a list of rows, an optional one and a list of numbers: %q, want %q", got, fixtureHolderSlack)
	}
	if got, direct := slackProbe(t, fxDir, fx); direct <= 0 || got != direct {
		t.Errorf("Slack over an optional list's getter (a pointer) gives %d, its vector has %d spare", got, direct)
	}
}
