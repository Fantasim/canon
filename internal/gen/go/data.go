package gogen

import (
	_ "embed"
	"fmt"
	"io"
	"strconv"
	"text/template"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/schema_doc_format.txt
	schemaDocFormat string
	//go:embed text/data.txt
	dataText string
	//go:embed text/translated.txt
	translatedText string
	//go:embed text/conformance.txt
	conformanceText string
	//go:embed text/hooks.txt
	hooksText string
	//go:embed text/types.txt
	typesText string
	//go:embed text/enums.txt
	enumsText string
)

// dataTemplates are the fixed code shapes of every text/ template file.
var dataTemplates = parseTemplates(dataText, translatedText, conformanceText, hooksText, typesText, enumsText, binText)

// parseTemplates parses texts of `define`s into one set.
func parseTemplates(texts ...string) *template.Template {
	set := template.New(dataTemplateSet)
	for _, text := range texts {
		set = template.Must(set.Parse(text))
	}
	return set
}

// members are the fixed member and method names of a container, ir's (CODEGEN.md §5.9).
type members struct{ Rows, Len, At, All, Find string }

var containerMembers = members{Rows: ir.GoRows, Len: ir.GoLen, At: ir.GoAt, All: ir.GoAll, Find: ir.GoFind}

// index is a table's FindBy<F>: its container member, method, key type and the entry's storage.
type index struct{ Member, Method, Type, Store string }

// dataSections are a data-mode file's sections in CODEGEN.md §2.7's order: the binary readers last (ADR-0028 §7).
func (g *gen) dataSections() []func() {
	return []func(){
		g.constants, g.schemas, g.enums, g.kindEnums, g.branchEnums, g.idEnums, g.types, g.rowTypes, g.hooks, g.defineTables, g.binContainers,
		g.binMinRows, g.binOpens, g.binSnapshot, g.fns, g.runtimeInputs, g.binDecoders,
	}
}

// exec writes one template of dataTemplates to the main file.
func (g *gen) exec(name string, data any) { g.execTo(&g.body, name, data) }

func (g *gen) execTo(w io.Writer, name string, data any) {
	if err := dataTemplates.ExecuteTemplate(w, name, data); err != nil {
		g.fail(fmt.Errorf("%w: %w", errFormat, err))
	}
}

// schemas writes each emitted value's schema constant, T2, and <V>AllocPerByte (CODEGEN.md §3.3, BINARY.md §7).
func (g *gen) schemas() {
	for _, v := range g.emitted {
		name := g.names.SchemaName(v)
		g.printf(schemaDocFormat, name, dataFile(v))
		g.printf(constDeclFormat, name, strconv.Quote(v.Schema))
		g.printf(binAllocDocFormat, g.names.AllocName(v), dataFile(v), g.allocPerByte(v))
	}
}

// dataFile is the binary data file the package's emit bin writes v to (WIRE.md §8.6, BINARY.md §5.1).
func dataFile(v *ir.Value) string { return v.Name + types.BinaryDataExt }

// indexes are the FindBy<F> indexes of table or keyed list v of rec: every @stable field's but a coded table's code field (CODEGEN.md §5.9, DECISIONS 619).
func (g *gen) indexes(v *ir.Value, rec *ir.Record) []index {
	var out []index
	code, coded := ir.CodeField(v)
	for i, f := range rec.Fields {
		if f.Stable && (!coded || i != code) {
			out = append(out, index{
				Member: g.names.FindByIndex(v, f), Method: g.names.FindByName(f),
				Type: g.goType(f.Type), Store: g.fieldRead(rec, f),
			})
		}
	}
	return out
}

// valueType is the Go type a value loads into: its container, or its record (CODEGEN.md §5.9).
func (g *gen) valueType(v *ir.Value) string {
	if isContainer(v) {
		return g.names.ContainerName(v)
	}
	return g.typeName(v.Type.Named)
}
