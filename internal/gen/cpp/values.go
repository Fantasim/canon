package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/translated_doc.txt
	translatedDocText string
	//go:embed text/snapshot_doc.txt
	snapshotDocText string
	//go:embed text/snapshot_load_doc.txt
	snapshotLoadDocText string
	//go:embed text/store.txt
	storeText string
	//go:embed text/conformance_decl.txt
	conformanceDeclText string
	//go:embed text/move_only.txt
	moveOnlyText string
	//go:embed text/access_decls.txt
	accessDeclsText string
	//go:embed text/rows_access.txt
	rowsAccessText string
	//go:embed text/baked_rows_access.txt
	bakedRowsAccessText string
	//go:embed text/find_by_def.txt
	findByDefText string
	//go:embed text/bin/coded_get.txt
	binCodedGetText string
	//go:embed text/bin/row_of.txt
	binRowOfText string
	//go:embed text/bin/rows_member.txt
	binRowsMemberText string
	//go:embed text/bin/open_decl.txt
	openDeclText string
	//go:embed text/bin/free_open_decl.txt
	freeOpenDeclText string
)

// detailDecls: package fn prototypes when a pure fn calls one (log-2026-09-24), then §2.7 step 4, the key reads' helpers declared before the pure functions calling them.
func (g *gen) detailDecls() {
	if g.callsPackageFn() {
		for _, fn := range g.p.Fns {
			leave := g.enter(fn.Name)
			switch {
			case g.pl.SplitPureName(fn) != "": // its pure function is in detail (pureDecls; splitProtos declares a called one)
			case fn.Kind == ir.FnTranslated:
				g.h.printf(protoFormat, g.pureSignature(g.pl.FnName(fn), fn))
			case g.pl.Constexpr(fn):
				r := g.fnProto(fn)
				g.h.printf(declFormat, fmt.Sprintf(signatureFormat, r.typ, r.name, r.params))
			default:
				r := g.fnReader(fn)
				g.h.printf(declFormat, fmt.Sprintf(signatureFormat, r.typ, r.name, r.params))
			}
			leave()
		}
		g.h.blank()
	}
	g.h.textf(0, accessDeclsText, g.pl.AccessName(), g.pl.MakeStruct(g.p.Name))
	g.noDefaultsDecl()
	for _, c := range g.declared() {
		if !g.types() {
			break // nothing is decoded from JSON (CODEGEN.md §2.2)
		}
		if c.dependent != nil {
			g.dependentDecodeDecl(c.dependent)
		} else {
			g.h.printf(decodeDeclFormat, g.className(c))
		}
	}
	g.keyHelperDecls()
	g.pureDecls()
	g.inputSlots()
	g.h.line(detailClose)
	g.h.blank()
}

// packageFns are the package-level export fns in declaration order: a translated one public and pure at once unless split, a baked stored one constexpr in the header or declared here and defined in the source (CODEGEN.md §5.10, decision 293).
func (g *gen) packageFns() {
	for _, fn := range g.p.Fns {
		leave := g.enter(fn.Name)
		switch {
		case g.pl.SplitPureName(fn) != "":
			g.doc(0, fn.Doc)
			g.splitFn(fn)
		case fn.Kind == ir.FnTranslated:
			g.doc(0, fn.Doc)
			g.pureFn(g.pl.FnName(fn), fn)
		case g.pl.Constexpr(fn):
			g.constexprFn(fn)
		default:
			g.storedFnDecl(fn)
		}
		g.h.blank()
		leave()
	}
}

// containers are the classes of table and keyed-list values (CODEGEN.md §5.9, T8).
func (g *gen) containers() {
	for _, v := range g.values {
		if !ir.IsContainer(v) {
			continue
		}
		leave := g.enter(v.Name)
		g.container(v)
		leave()
	}
}

// containerSpec is what a container's text needs: element, key, @stable fields, wireKey (empty for a table's fixed row id, else the keyed-by field's full wire path) and render, the duplicate-id token renderer (WIRE.md §5.7, §7.2, §7.3); a coded table's code field and id (codedSpec).
type containerSpec struct {
	name, elem, key, keyName, wireKey, render, id string
	stable                                        []*ir.Field
	code                                          *ir.Field
	codeSet                                       *ir.IDSet
}

func (g *gen) containerSpec(v *ir.Value) containerSpec {
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok {
		g.fail(fmt.Errorf("%w: value %s of no record", ErrMalformed, v.Name))
		return containerSpec{}
	}
	s := containerSpec{name: g.pl.ContainerName(v), elem: g.valueElem(v), key: cppString, keyName: idKeyName}
	if v.Type.KeyedBy != nil {
		kf := g.keyField(v.Type)
		if kf == nil {
			return s
		}
		s.key, s.keyName = g.storage(kf.Type), kf.Name
		s.wireKey, s.render = strings.Join(kf.WirePath, qnameSep), g.keyRenderer(kf.Type)
	}
	for _, f := range rec.Fields {
		if f.Stable && f.Optional {
			// check's stableFields (E6003) already refuses an optional @stable field: unreachable.
			g.fail(fmt.Errorf("%w: optional @stable field %s", ErrMalformed, f.Name))
		} else if f.Stable {
			s.stable = append(s.stable, f)
		}
	}
	g.codedSpec(&s, v, rec)
	return s
}

// keyRenderer is the C++ lambda CheckUnique renders a duplicate key's token with: generic KeyToken for String, an integer or a ref, else an enum's wire string or, under @json(codes), its code; a ref held as its table's id enum renders that enum's wire string (WIRE.md §5.3, §7.2, §7.3; CODEGEN.md §5.8).
func (g *gen) keyRenderer(t ir.TypeRef) string {
	if id, ok := g.idEnum(ir.RefLeaf(t)); ok {
		return fmt.Sprintf(wireKeyRenderFormat, id)
	}
	if id, ok := g.openIDRef(ir.RefLeaf(t)); ok { // an opened coded id, by its wire (CODEGEN.md §5.3)
		return fmt.Sprintf(wireKeyRenderFormat, id)
	}
	t = keyBase(t)
	e, ok := t.Named.(*ir.Enum)
	if t.Kind != types.Enum || !ok {
		return genericKeyRender
	}
	if e.JSONCodes && g.open(e) {
		return fmt.Sprintf(openCodeKeyFormat, g.typeName(t.Named), g.storage(*e.Codes))
	}
	if e.JSONCodes {
		return fmt.Sprintf(codeKeyRenderFormat, g.typeName(t.Named), g.storage(*e.Codes))
	}
	return fmt.Sprintf(wireKeyRenderFormat, g.typeName(t.Named))
}

func (g *gen) container(v *ir.Value) {
	s := g.containerSpec(v)
	sc := newScope(s.name)
	for _, n := range containerNames {
		g.fail(sc.add(n, s.name))
	}
	g.doc(0, v.Doc)
	g.h.printf(classOpenFormat, s.name)
	g.h.printf(moveOnlyText, s.name)
	if !v.Reload && !g.baked() {
		g.fail(sc.add(ir.CppLoad, v.Name))
		g.fail(sc.add(ir.CppOpen, v.Name))
		g.h.linef(1, loadDeclFormat, s.name)
		g.h.textf(1, openDeclText, s.name)
	}
	g.h.textf(1, g.form(rowsAccessText, bakedRowsAccessText), s.elem)
	g.containerGet(sc, v, s)
	g.containerFind(v, s)
	for _, f := range s.stable {
		g.findBy(sc, s, f)
	}
	g.h.blank()
	g.h.line(privateLabel)
	g.h.linef(1, friendAccessFormat, g.pl.AccessName())
	g.h.blank()
	g.rowsMembers(s)
	g.h.line(closeClass)
	g.h.blank()
}

// containerGet is a container's Get: a baked table's by its id, a coded table's by its id through rowOf_ (CODEGEN.md §5.3, §5.9).
func (g *gen) containerGet(sc *scope, v *ir.Value, s containerSpec) {
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	switch {
	case ok && g.baked() && v.Type.Kind == types.Table && s.code != nil:
		g.fail(sc.add(ir.GoGet, v.Name))
		g.codedGet(s)
	case ok && g.baked() && v.Type.Kind == types.Table:
		g.fail(sc.add(ir.GoGet, v.Name))
		g.h.linef(1, getFormat, s.elem, g.pl.IDName(rec))
	case ok && s.code != nil:
		g.fail(sc.add(ir.GoGet, v.Name))
		g.h.textf(1, binCodedGetText, s.elem, s.id, detailPrefix+g.pl.EnumHelpers(s.id).Ordinal)
	}
}

// containerFind is a container's Find by its key: a coded table's through its id, a baked one's over its rows, a loaded one's over order_ (CODEGEN.md §5.9).
func (g *gen) containerFind(v *ir.Value, s containerSpec) {
	g.h.linef(1, findDocFormat, s.keyName)
	switch {
	case s.code != nil && !g.baked():
		g.codedFind(s, findName, verbatim(s.keyName), cppStringView, g.pl.EnumHelpers(s.id).FromWire)
	case g.baked():
		g.h.linef(1, bakedFindFormat, s.elem, lookupType(s.key), verbatim(s.keyName))
	default:
		g.binFindDecl(v, s)
	}
}

// form is the format a baked container uses where a loaded one uses its own (CODEGEN.md §5.9, DECISIONS 432).
func (g *gen) form(keyed, baked string) string {
	if g.baked() {
		return baked
	}
	return keyed
}

// rowsMembers are a container's private members: its rows, a baked one's alone; a loaded one's rows, never moved once read, the head's order, a coded table's row of each id position, and a @stable field's keys and index (CODEGEN.md §5.9; ADR-0028 §6.7, §6.8).
func (g *gen) rowsMembers(s containerSpec) {
	if g.baked() {
		g.h.linef(1, bakedRowsFormat, s.elem)
		return
	}
	g.h.textf(1, binRowsMemberText, s.elem)
	g.h.linef(1, vectorDeclFormat, cppUint32, ir.CppOrderMember)
	if s.code != nil {
		g.h.textf(1, binRowOfText, len(s.codeSet.Codes))
	}
	for _, f := range s.indexed() {
		fb := g.pl.FindBy(f)
		g.h.linef(1, vectorDeclFormat, g.storage(f.Type), fb.Keys)
		g.h.linef(1, vectorDeclFormat, cppUint32, fb.Index)
	}
}

// findBy is FindBy<F>: escaped parameter, a local apart from it, names declared (§3.4, §5.9).
func (g *gen) findBy(sc *scope, s containerSpec, f *ir.Field) {
	fb := g.pl.FindBy(f)
	param, local := verbatim(f.Name), indexLocal
	for local == param {
		local += underscore
	}
	names := []string{fb.Func}
	if !g.baked() && f != s.code {
		names = append(names, fb.Keys, fb.Index)
	}
	for _, n := range names {
		g.fail(sc.add(n, f.Name))
	}
	switch {
	case g.baked():
		g.h.linef(1, bakedFindByFormat, s.elem, fb.Func, lookupType(g.storage(f.Type)), param)
		return
	case f == s.code: // through <Id>FromCode, no index (CODEGEN.md §5.9, DECISIONS 619)
		g.codedFind(s, fb.Func, param, g.storage(f.Type), g.pl.EnumHelpers(s.id).FromCode)
		return
	}
	g.h.textf(1, findByDefText, s.elem, fb.Func, lookupType(g.storage(f.Type)), param, local, fb.Keys, fb.Index)
}

// lookupType is what a lookup takes: std::string_view for a string key (canon::LookupKey).
func lookupType(key string) string {
	if key == cppString {
		return cppStringView
	}
	return key
}

// snapshot is <P>Snapshot and <P>Store over every @reload value (CODEGEN.md §5.11, T4–T6, T9).
func (g *gen) snapshot() {
	if g.reloads() == 0 {
		return
	}
	snap, store := g.pl.SnapshotName(), g.pl.StoreName()
	var files []string
	for _, v := range g.values {
		if v.Reload {
			files = append(files, binFile(v))
		}
	}
	g.h.printf(snapshotDocText, g.p.Name)
	g.h.printf(classOpenFormat, snap)
	g.h.printf(moveOnlyText, snap)
	g.h.textf(1, snapshotLoadDocText, strings.Join(files, listSep), snap, ir.CppLoad)
	sc := newScope(snap)
	var members []string
	for _, v := range g.values {
		if !v.Reload {
			continue
		}
		m, err := g.member(v.Name)
		g.fail(err)
		name := g.pl.SnapshotGetter(v)
		g.h.blank()
		g.doc(1, v.Doc)
		g.getter(sc, name, fmt.Sprintf(getterFormat, fmt.Sprintf(constRefFormat, g.valueClass(v)), name, "", fmt.Sprintf(returnFormat, m)), m, v.Name)
		members = append(members, fmt.Sprintf(memberFormat, g.valueClass(v), m, g.blankInit(g.valueClass(v), v.Type.Named, "")))
	}
	g.h.blank()
	g.h.line(privateLabel)
	g.h.linef(1, friendAccessFormat, g.pl.AccessName())
	g.h.blank()
	for _, m := range members {
		g.h.lineAt(1, m)
	}
	g.h.line(closeClass)
	g.h.blank()
	g.h.printf(storeText, g.p.Name, store, snap, g.pl.AccessName())
}

// valueClass is a value's container class, or its record type (CODEGEN.md §5.9).
func (g *gen) valueClass(v *ir.Value) string {
	if v.Type.Kind == types.Record {
		return g.typeName(v.Type.Named)
	}
	return g.pl.ContainerName(v)
}

// conformanceDecl declares Run<P>Conformance with T10 (CODEGEN.md §2.7 step 6).
func (g *gen) conformanceDecl() {
	if g.translated() {
		g.h.printf(conformanceDeclText, g.last, g.pl.RunConformanceName())
	}
}

// freeLoaderDecls declare the free Load<V> and Open<V> of each data-mode value FreeLoader names: a value of another package's record, whose class cannot take a static member of this package, or of an own record class two or more values share (CODEGEN.md §5.9, §7.6; log-2026-12-15 "CPP-VALUELABEL").
func (g *gen) freeLoaderDecls() {
	wrote := false
	for _, v := range g.values {
		if name := g.pl.FreeLoader(v); name != "" {
			g.h.linef(0, freeLoadDeclFormat, g.valueClass(v), name)
			g.h.textf(0, freeOpenDeclText, g.valueClass(v), g.pl.OpenName(v))
			wrote = true
		}
	}
	if wrote {
		g.h.blank()
	}
}
