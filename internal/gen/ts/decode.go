package tsgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// Generated text of two or more lines, read from text/.
var (
	//go:embed text/public_decoder_format.txt
	publicDecoderFormat string
	//go:embed text/foreign_row_format.txt
	foreignRowFormat string
	//go:embed text/parse_format.txt
	parseFormat string
)

// schemas writes each emitted value's schema constant: the fingerprint its data file must carry (CODEGEN.md §3.3, FINGERPRINT.md §2).
func (g *gen) schemas() {
	for _, v := range g.emitted {
		name := g.declare(ir.TSEffective(v.TS, v.Name)+schemaSuffix, v.Name)
		g.add(fmt.Sprintf(constFormat, name, quote(v.Schema)))
	}
}

// decoders writes the readers of every class a decoder reaches and the public decoders: `open<V>` per emitted value, reading binary data, in data mode, `decode<T>` and `parse<T>` per public record and variant in types mode (CODEGEN.md §5.9, §5.13, §8.1, §8.3); this package's classes in declaration order, then this file's readers of other packages' classes (§2.7, §2.8).
func (g *gen) decoders() {
	g.decoderStart = len(g.items)
	if g.isData() {
		g.binOpeners()
	}
	g.needPublic()
	texts := g.textDecoders()
	readers := g.readers()
	for _, t := range g.p.Types {
		if text, ok := readers[t]; ok {
			g.add(text)
			if g.isTypes() && docOwner(t) {
				g.add(g.publicDecoder(t))
			}
		}
	}
	for _, text := range texts {
		g.add(text)
	}
	for _, c := range g.unionConsts {
		g.add(c)
	}
	for _, t := range g.foreignClasses() {
		g.add(readers[t])
	}
}

// needPublic marks the classes of the public decoders of a types-mode emit as read.
func (g *gen) needPublic() {
	if !g.isTypes() {
		return
	}
	for _, t := range g.p.Types {
		if docOwner(t) {
			g.need(t)
		}
	}
}

// readers writes the reader of each needed class once, until no new class is needed: a reader may need others; a class whose reader came out empty (malformed IR, g.err set) is not written again.
func (g *gen) readers() map[ir.Type]string {
	out := map[ir.Type]string{}
	for grown := true; grown; {
		grown = false
		for _, t := range append(slices.Clone(g.p.Types), g.foreignClasses()...) {
			if _, done := out[t]; done || !g.decoded[t] {
				continue
			}
			out[t], grown = g.reader(t), true
		}
	}
	return out
}

// foreignClasses are the classes of other packages this file reads, each once: in the order ir.ForeignUses reaches them, then any other in the order the readers needed them (CODEGEN.md §2.7).
func (g *gen) foreignClasses() []ir.Type {
	if !g.foreignDone {
		g.foreignRead, g.foreignDone = ir.ForeignUses(g.p, g.e).Read, true
	}
	var out []ir.Type
	for _, c := range g.foreignRead {
		if t, ok := c.(ir.Type); ok && g.decoded[t] && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	for _, t := range g.needed {
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// reader is the private reader of a class: the object it reads, a variant's tag, a dependent type's discriminant; in data mode, from binary data. While it is written, foreignReader tells whether the class is another package's (CODEGEN.md §2.8, §5.8).
func (g *gen) reader(t ir.Type) string {
	defer g.enter(t.QName())()
	g.temps = 0
	prev := g.foreignReader
	g.foreignReader = ir.PkgOf(t) != g.p.Name
	defer func() { g.foreignReader = prev }()
	if g.isData() {
		return g.binReader(t)
	}
	switch x := t.(type) {
	case *ir.Record:
		return g.recordReader(x)
	case *ir.Variant:
		return g.variantReader(x)
	case *ir.Dependent:
		return g.dependentReader(x)
	}
	return ""
}

// publicDecoder is `export function decodeT(json: unknown): T` of a types-mode emit, then `parseT(text: string)`, which reads the text with the file's own tokenizer (CODEGEN.md §5.13, §8.1, DECISIONS 278).
func (g *gen) publicDecoder(t ir.Type) string {
	name := g.declare(decodePrefix+typeName(t), t.QName())
	call := fmt.Sprintf(callFormat, g.readerName(t), joinArgs([]string{jsonParam, quote(fmt.Sprintf(rootFormat, typeName(t)))}))
	g.use(decParseName)
	parse := fmt.Sprintf(parseFormat, g.declare(parsePrefix+typeName(t), t.QName()), typeName(t), name, quote(typeName(t)), quote(dollarKey))
	return docComment("", docOf(t)) + fmt.Sprintf(publicDecoderFormat, name, typeName(t), g.helper(canonFreezeName), call) + newline + parse
}

// docOwner reports a record or variant: the types a types-mode emit decodes publicly (CODEGEN.md §5.13).
func docOwner(t ir.Type) bool {
	switch t.(type) {
	case *ir.Record, *ir.Variant:
		return true
	}
	return false
}

// docOf is the doc of a record or variant.
func docOf(t ir.Type) string {
	switch x := t.(type) {
	case *ir.Record:
		return x.Doc
	case *ir.Variant:
		return x.Doc
	}
	return ""
}

// call1 is a call with its arguments joined.
func call1(fn string, args ...string) string {
	return fmt.Sprintf(callFormat, fn, joinArgs(args))
}

func joinArgs(args []string) string { return strings.Join(args, listSep) }

// getKey reads a key of an object, own properties only.
func (g *gen) getKey(obj, key string) string {
	return g.call(decGetName, obj, quote(key))
}

// foreignRowRead is the block reading a row of a nested table of another package's record in types mode: the record through this file's reader, then the row's id (id, an expression of the block) and `$retired` (WIRE.md §5.7).
func (g *gen) foreignRowRead(rec *ir.Record, id string) string {
	g.need(rec)
	g.use(decObjectName, decGetName, decFailName)
	return fmt.Sprintf(foreignRowFormat, g.readerName(rec), id)
}

// binReader is the binary reader of a class (BINARY.md §4.5-§4.11): a record's, a variant's with its cases', a dependent type's.
func (g *gen) binReader(t ir.Type) string {
	switch x := t.(type) {
	case *ir.Record:
		return g.binRecordReader(x)
	case *ir.Variant:
		return g.binVariantReader(x)
	case *ir.Dependent:
		return g.binDependentReader(x)
	}
	return ""
}
