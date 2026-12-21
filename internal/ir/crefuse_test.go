package ir_test

import (
	"strings"
	"testing"
)

// cRefuseRow is a package a (and b, when set) and the refusal text its findings must hold or lack.
type cRefuseRow struct {
	name, a, b, text string
	refused          bool
}

const (
	cStructText  = "a list or map constant of structured elements"
	cNoIDText    = "a ref parameter or precomputed ref result with no C id type"
	cForeignText = "a lookup whose parameter is a ref into another package's table without an id enum"
	cCheckError  = "error[E1"
	cTypeError   = "error[E3"
	cEmitCpp     = "emit cpp { out: \"@features/a/cpp\" }"
	cCostFn      = "/// A thing's cost.\nexport fn cost(t: ref things) -> Int { return 2 }"
	cFirstFn     = "/// The first thing.\nexport fn first() -> ref things { return things[%s] }"
)

// cRefuseConst is a package holding the constant decl, with the emit line emit.
func cRefuseConst(decl, emit string) string {
	return "package a\n\n/// A constant.\nconst " + decl + "\n\n" + emit + "\n"
}

// cRefuseTable is a package holding a table of two things, decl, and the emit line emit; imports is its import line.
func cRefuseTable(imports, decl, emit string) string {
	return "package a\n" + imports + "\n/// A thing.\nrecord Thing {\n  /// Its price.\n  price: Int\n}\n\n/// The things.\nlet things: table Thing = {\n  a { price: 1 }\n  b { price: 2 }\n}\n\n" + decl + "\n\n" + emit + "\n"
}

// cRefuseKeyed is a package holding a list of things keyed by k of type key, with the entry value, then decl and the emit line emit.
func cRefuseKeyed(key, entry, decl, emit string) string {
	return "package a\n\n/// A thing.\nrecord Thing {\n  /// Its key.\n  k: " + key + "\n}\n\n/// The things.\nlet things: [Thing] keyed by k = [{ k: " + entry + " }]\n\n" + decl + "\n\n" + emit + "\n"
}

// cRefuseOwner is a package b holding a table of one thing, with the emit line emit.
func cRefuseOwner(emit string) string {
	return "package b\n\n/// A thing.\nrecord Thing {\n  /// Its price.\n  price: Int\n}\n\n/// The things.\nlet things: table Thing = {\n  a { price: 1 }\n}\n\n" + emit + "\n"
}

// cUseOwner is a package a importing b's table, with a lookup over it and the emit line cEmitC.
func cUseOwner() string {
	return "package a\n\nimport b { things }\n\n" + cCostFn + "\n\n" + cEmitC + "\n"
}

var (
	cOwnerBaked = cRefuseOwner("emit c { out: \"@features/b/c\" }")
	cOwnerTypes = cRefuseOwner("emit c { out: \"@features/b/c\", mode: types }")
)

// cRefKeyed is a package holding a table of columns and a list of things keyed by a ref to a column, decl and the emit line emit.
func cRefKeyed(decl, emit string) string {
	return "package a\n\n/// A column.\nrecord Col {\n  /// Its n.\n  n: Int\n}\n\n/// The columns.\nlet cols: table Col = {\n  a { n: 1 }\n}\n\n/// A thing.\nrecord Thing {\n  /// Its column.\n  k: ref cols\n}\n\n/// The things.\nlet things: [Thing] keyed by k = [{ k: a }]\n\n" + decl + "\n\n" + emit + "\n"
}

const (
	cDefineKeyText = "a lookup parameter that refs a load.defines table"
	cDefinesMethod = "/// A rule.\nrecord Rule {\n  /// Its kind.\n  kind: ref kinds\n\n  /// Its weight for a kind.\n  export fn weight(self, k: ref kinds) -> Int { return 1 }\n}"
	cDefinesFn     = "/// A weight for a kind.\nexport fn weight(k: ref kinds) -> Int { return 1 }"
)

// cDefinesPkg is a package loading a defines table, with decl and the emit line cEmitC.
func cDefinesPkg(decl string) string {
	return "package a\n\nlocal let kinds = load.defines(\"@features/a/kinds.h\")\n\n" + decl + "\n\n" + cEmitC + "\n"
}

const cRefKeyedFn = "/// The first thing.\nexport fn first() -> ref things { return things[a] }"

var cRefuseRows = []cRefuseRow{
	{name: "CRefNoId: a result keyed by a ref to a baked table has the inner id", a: cRefKeyed(cRefKeyedFn, cEmitC), text: cNoIDText},
	{name: "CRefNoId: a foreign result keyed by a ref to a baked owner's table has the inner id", a: "package a\n\nimport b { things }\n\n/// The first thing.\nexport fn first() -> ref things { return things[a] }\n\n" + cEmitC + "\n", b: cRefKeyed("", cEmitC)[:0] + strings.Replace(cRefKeyed("", cEmitC), "package a", "package b", 1), text: cNoIDText},
	{name: "DefineKey: a method's parameter into a defines table is DefineKey's alone", a: cDefinesPkg(cDefinesMethod), text: cNoIDText},
	{name: "DefineKey: a method's parameter into a defines table is DefineKey", a: cDefinesPkg(cDefinesMethod), text: cDefineKeyText, refused: true},
	{name: "DefineKey: a package fn's parameter into a defines table is DefineKey's alone", a: cDefinesPkg(cDefinesFn), text: cNoIDText},
	{name: "DefineKey: a package fn's parameter into a defines table is DefineKey", a: cDefinesPkg(cDefinesFn), text: cDefineKeyText, refused: true},
	{name: "CStructuredConstant: a list holding an optional Int is scalar", a: cRefuseConst("OPTS = [1, none]", cEmitC), text: cStructText},
	{name: "CStructuredConstant: a map holding an optional Int value is scalar", a: cRefuseConst("OPTS = { \"a\": none, \"b\": 2 }", cEmitC), text: cStructText},
	{name: "CStructuredConstant: a list of lists is refused", a: cRefuseConst("ROWS = [[1, 2], [3]]", cEmitC), text: cStructText, refused: true},
	{name: "CStructuredConstant: a map of lists is refused", a: cRefuseConst("ROWS = { \"x\": [1] }", cEmitC), text: cStructText, refused: true},
	{name: "CStructuredConstant: types mode refuses it too", a: cRefuseConst("ROWS = [[1]]", cEmitCTy), text: cStructText, refused: true},
	{name: "CStructuredConstant: a list of records is RecordConstant's alone", a: "package a\n\n/// A point.\nrecord P {\n  /// X.\n  x: Int\n}\n\n/// The points.\nconst PTS = [P { x: 1 }]\n\n" + cEmitC + "\n", text: cStructText},
	{name: "CStructuredConstant: a list of Ints is accepted", a: cRefuseConst("NUMS = [1, 2]", cEmitC), text: cStructText},
	{name: "CStructuredConstant: a list of Strings is accepted", a: cRefuseConst("NAMES = [\"x\"]", cEmitC), text: cStructText},
	{name: "CStructuredConstant: a map of Strings to Ints is accepted", a: cRefuseConst("COUNTS = { \"x\": 1 }", cEmitC), text: cStructText},
	{name: "CStructuredConstant: a list of enum members is accepted", a: "package a\n\n/// A kind.\nenum Kind {\n  /// A.\n  a\n  /// B.\n  b\n}\n\n/// The kinds.\nconst KINDS = [Kind.a, Kind.b]\n\n" + cEmitC + "\n", text: cStructText},
	{name: "CStructuredConstant: a cpp emit takes a list of lists", a: cRefuseConst("ROWS = [[1, 2], [3]]", cEmitCpp), text: cStructText},
	{name: "CRefNoId: an own types-mode lookup is the mode refusal's alone", a: cRefuseTable("", cCostFn, cEmitCTy), text: cNoIDText},
	{name: "CRefNoId: an own baked table's lookup parameter has its id", a: cRefuseTable("", cCostFn, cEmitC), text: cNoIDText},
	{name: "CRefNoId: a cpp emit takes the same lookup", a: cRefuseTable("", cCostFn, cEmitCpp), text: cNoIDText},
	{name: "CRefNoId: a types-mode owner's table is ForeignTableLookupParam's alone", a: cUseOwner(), b: cOwnerTypes, text: cNoIDText},
	{name: "CRefNoId: a types-mode owner's table is ForeignTableLookupParam's", a: cUseOwner(), b: cOwnerTypes, text: cForeignText, refused: true},
	{name: "CRefNoId: a baked owner's table has its id", a: cUseOwner(), b: cOwnerBaked, text: cForeignText},
	{name: "CRefNoId: a result keyed by an Int is refused", a: cRefuseKeyed("Int", "1", strings.Replace(cFirstFn, "%s", "1", 1), cEmitC), text: cNoIDText, refused: true},
	{name: "CRefNoId: a result keyed by a String is accepted", a: cRefuseKeyed("String", "\"x\"", strings.Replace(cFirstFn, "%s", "\"x\"", 1), cEmitC), text: cNoIDText},
	{name: "CRefNoId: a result keyed by an Int under cpp is accepted", a: cRefuseKeyed("Int", "1", strings.Replace(cFirstFn, "%s", "1", 1), cEmitCpp), text: cNoIDText},
	{name: "CRefNoId: a table result in types mode is a String key, accepted", a: cRefuseTable("", "/// The first thing.\nexport fn first() -> ref things { return a }", cEmitCTy), text: cNoIDText},
}

// DECISIONS 759 (3), CODEGEN.md §8a.4 CS-08, §8a.7 CS-24, CS-25, §8a.9: a c emit, in every mode, refuses a list or map constant of structured elements (CStructuredConstant) and a ref parameter or precomputed ref result with no C id type (CRefNoId); another target's emit refuses neither; a foreign types-mode table's lookup parameter stays ForeignTableLookupParam's.
func TestCRefuse(t *testing.T) {
	for _, row := range cRefuseRows {
		t.Run(row.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte(row.a))
			if row.b != "" {
				w.add(t, "b/b.canon", []byte(row.b))
			}
			w.build(t)
			got := w.findings(t)
			if strings.Contains(got, cCheckError) || strings.Contains(got, cTypeError) {
				t.Fatalf("the program does not check:\n%s", got)
			}
			if has := strings.Contains(got, row.text); has != row.refused {
				t.Errorf("refused %v, want %v", has, row.refused)
			}
		})
	}
}
