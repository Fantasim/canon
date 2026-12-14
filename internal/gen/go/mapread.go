package gogen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/key_none_format.txt
	keyNoneFormat string
)

// mapRead is the data of the mapRead template: one map the loader reads in file order.
type mapRead struct {
	Keys, KRaws, Vals, Err, Name, Loc, Raw, KS, VS, KT, VT, I, KP, KeyCheck, KCode, VCode, KX, VX string
	Numeric                                                                                       bool
}

// readMap reads an object as an rt.Map, its members in file order, each key as the wire key WIRE.md §5.8 gives its type (CODEGEN.md §5.9, DECISIONS 312).
func (g *gen) readMap(b *strings.Builder, l leaf, raw string, loc location) string {
	key, elem := g.sub(l.t.Key), g.sub(l.t.Elem)
	g.called[helperMap] = true
	m := mapRead{
		Keys: g.temp(tempKey), KRaws: g.temp(tempRaw), Vals: g.temp(tempValue), Err: g.lc.Err, Name: g.lc.Name,
		Loc: g.locExpr(loc.dot()), Raw: raw, KS: g.temp(tempKey), VS: g.temp(tempValue), KT: g.goType(key), VT: g.goType(elem),
		I: g.temp(tempIndex), KP: g.temp(tempPath), Numeric: ir.NumericMapKey(key),
	}
	at := heldAt(m.KP)
	if m.Numeric { // the entry's key is judged when it is read, before its value (CODEGEN.md §5.13)
		m.KeyCheck = fmt.Sprintf(keyNoneFormat, m.KRaws, m.I, g.errAt(at, canonicalKeyText, ""))
	}
	var k, v strings.Builder
	m.KX = g.readValue(&k, leaf{t: key}, m.KRaws+lbracket+m.I+rbracket, at)
	m.VX = g.readValue(&v, leaf{t: elem, unit: l.unit, enc: l.enc, disc: l.disc}, m.Vals+lbracket+m.I+rbracket, at)
	m.KCode, m.VCode = k.String(), v.String()
	g.execTo(b, tmplMapRead, m)
	return g.rt() + makeMap + m.KS + listSep + m.VS + rparen
}
