package gogen

import (
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// loadView is one load<V>: read, check $schema, decode rows or value, build (CODEGEN.md §5.9, §6.1).
type loadView struct {
	Func, Type, Schema, Decode, RT, JSON, FMT  string
	Elem, Key, KeyStore, IDStore, RetiredStore string
	Resolve, Target, Parse, IDValue            string
	Code                                       *codeFinder
	DupKey, DupToken                           string
	Count, CountFail                           string
	Record, Table                              bool
	Indexes                                    []index
	L                                          locals
	M                                          members
}

// loads writes load<V> for every emitted value, in declaration order.
func (g *gen) loads() {
	for _, v := range g.emitted {
		if isContainer(v) || v.Type.Kind == types.Record {
			g.load(v)
		}
	}
}

func (g *gen) load(v *ir.Value) {
	defer g.enter(v.Name)()
	rec, ok := ir.GoRootClass(v).(*ir.Record)
	if !ok {
		g.failf(ErrMalformed, "value %s without its record", v.Name)
		return
	}
	view := loadView{
		Func: g.names.LoadFunc(v), Type: g.valueType(v), Schema: g.names.SchemaName(v), Decode: g.decodeFunc(rec),
		RT: g.rt(), L: g.lc, M: containerMembers, Record: !isContainer(v),
	}
	if !view.Record {
		g.rows(&view, v, rec)
	}
	g.exec(loadTemplate, view)
}

// rows fills a container's loader: its rows, keys, FindBy indexes and its own refs' resolver (CODEGEN.md §5.8).
func (g *gen) rows(view *loadView, v *ir.Value, rec *ir.Record) {
	view.JSON, view.FMT = g.use(jsonPath, jsonPkg), g.use(fmtPkg, fmtPkg)
	view.Table = v.Type.Kind == types.Table
	view.Elem = g.rowElem(rec, view.Table)
	if view.Table && rec.Pkg != g.p.Name {
		view.Target = dot + rowRecordStore // this package's row holds the record (CODEGEN.md §5.9)
	}
	keyExpr := view.L.Keys + lbracket + view.L.At + rbracket
	if view.Table {
		view.Key, view.KeyStore = g.idType(rec), ir.GoIDStore
		view.IDStore, view.RetiredStore = ir.GoIDStore, ir.GoRetiredStore
		view.Indexes = g.indexes(v, rec)
		view.DupKey = strconv.Quote("$id") // where jsonRowID (text/data.txt) writes it
		view.DupToken = g.keyTokenExpr(ir.TypeRef{Kind: types.String}, keyExpr)
		view.IDValue = view.Key + lparen + view.L.ID + rparen
		if v.Type.Coded != nil { // a key the closed coded id lacks is refused (CODEGEN.md §5.3, DECISIONS 619)
			view.Parse, view.IDValue, view.DupToken = g.names.ParseName(view.Key), view.L.K, g.idToken(keyExpr)
			view.Code = g.codeFinder(v, rec)
		}
	} else {
		kf := g.keyField(v.Type)
		view.Key, view.KeyStore = g.goType(kf.Type), g.keyMember(rec, kf)
		view.DupKey = strconv.Quote(strings.Join(kf.WirePath, dot))
		view.DupToken = g.keyTokenExpr(kf.Type, keyExpr)
	}
	view.Count, view.CountFail = g.rowsRange(v, view.L.Values)
	if !v.Reload && g.names.NeedsWalk(rec) {
		view.Resolve = g.resolveFunc(rec)
	}
}
