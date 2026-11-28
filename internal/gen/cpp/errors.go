package cppgen

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	// ErrTarget is an emit whose target is not cpp.
	ErrTarget = errors.New("cppgen: not a cpp emit")
	// ErrMalformed is an IR that stage E should not have produced.
	ErrMalformed = errors.New("cppgen: malformed IR")
	// errName is a generated name C++ cannot declare: stage E reports it first, so reaching it is malformed IR.
	errName = fmt.Errorf("%w: not a C++ identifier", ErrMalformed)
	// errNameCollision is two generated names equal in one C++ scope: stage E reports it first (malformed IR).
	errNameCollision = fmt.Errorf("%w: generated name collision", ErrMalformed)
	// errNotFinite is a float written at a slot that holds no such value: a NaN, an infinity, or at a Float32 slot a number that is no binary32 value (malformed IR, DECISIONS 534, 535).
	errNotFinite = fmt.Errorf("%w: a float slot", ErrMalformed)
	// errWidth is a float at the other width than its position's outside a Convert (malformed IR, DECISIONS 534).
	errWidth = fmt.Errorf("%w: a float width", ErrMalformed)
	// errFloatNode is a float node the IR never builds: `%` at binary32 (E3007), a Convert or a `??` width change that is not float to float (DECISIONS 534).
	errFloatNode = fmt.Errorf("%w: a float node", ErrMalformed)
)

// notFiniteError is errNotFinite for one float: its value, the width of its slot and the item being written.
type notFiniteError struct {
	f    float64
	bits int
	at   string
}

// Error names the float, the width it is no finite value of, and the item.
func (e *notFiniteError) Error() string {
	return fmt.Sprintf(notFiniteFormat, errNotFinite, e.f, e.bits, e.at)
}

// Unwrap is errNotFinite, so errors.Is finds it and ErrMalformed.
func (e *notFiniteError) Unwrap() error { return errNotFinite }

// widthError is errWidth for one value: its width, the width its position expects, and the item being written.
type widthError struct {
	got, want int
	at        string
}

// Error names both widths and the item.
func (e *widthError) Error() string {
	return fmt.Sprintf(widthMismatchFormat, errWidth, e.got, e.want, e.at)
}

// Unwrap is errWidth, so errors.Is finds it and ErrMalformed.
func (e *widthError) Unwrap() error { return errWidth }

// The float slots this generator refuses (DECISIONS 534, 535).
const (
	notFiniteFormat     = "%v: %v is no finite value of binary%d, at %s"
	widthMismatchFormat = "%v: a binary%d float where a binary%d one is expected, at %s"
	floatNodeFormat     = "%w: expression %T in %s"
	floatOpFormat       = "%w: binary32 operator %d in %s"
)

// What this generator finds malformed (ErrMalformed): stage E refuses every construct it does not write first (DECISIONS 320).
const (
	nilItem            = "a nil item"
	noElem             = "a list, optional or table without its element type"
	noKey              = "a map or ref without its key type"
	noMapValue         = "a map without its value type"
	noDecl             = "a record, variant or enum kind without its declaration"
	kindNoVariant      = "a variant kind whose type is not a variant"
	kindNoCase         = "a variant kind of a case the variant does not hold"
	noKeyField         = "a keyed list without its key field"
	defineMissing      = "a ref into a load.defines table the package's IR does not hold"
	unionNonString     = "a literal union whose wire is not a string"
	unionDependent     = "a literal union over a dependent type"
	dataValueKind      = "a data value that is not a table, a keyed list or a record"
	recursiveTypes     = "a type that holds itself"
	dependentElsewhere = "a dependent type that is not a field's type or its list's elements"
	dependentNoBranch  = "a dependent type every arm of which is Never"
	dependentNoDisc    = "a dependent type without its Bool or enum discriminant"
	dependentBadArm    = "a dependent type whose members and branches disagree"
	dependentBadPath   = "a dependent field whose discriminant is not read from earlier required fields of its class (ir.DiscFields)"
	packageStoredFn    = "a package-level stored export fn in data or types mode"
	typesStoredFn      = "a stored export fn in types mode"
	typesComputed      = "a computed default in types mode"
	typesInputs        = "an input field in types mode, which writes no LoadInputs"
	dependentDefault   = "a default holding a dependent value"
	legacyStructs      = "a legacy struct (@cpp(struct:))"
	inputOutsideRecord = "an input field outside a record"
	inputHelperUnknown = "a runtime input helper this generator has no text for"
	patternOutside     = "an input pattern outside EVALUATION.md §11.3's subset"
	inlineFields       = "an optional or non-variant @json(inline) field"
	methodCalls        = "a call to another export method"
	lookupParams       = "a finite parameter that is not an enum, a Bool or a package-level fn's integer"
	keyReadValue       = "a key read of no table, keyed list or map, or outside a baked emit"
	unknownReads       = "a read of self that is not a path of fields"
	inlineFoldKeys     = "an inline variant key equal to another key of its parent but for letter case"
	bakedReload        = "a @reload value in baked mode"
	bakedEntryKey      = "a container entry whose key is not its id, or a ref to no entry"
	bakedNoInstance    = "a stored method without a result for a receiver"
	bakedNoField       = "a record value without one of its fields"
	bakedCells         = "a lookup whose cells do not fill its domains"
	namePlanProblem    = "a C++ name-plan problem stage E should have refused"
	snapshotOrigin     = "the snapshot"
	noneMarkerFormat   = "none marker %s"
	typeFormat         = "type %T"
	valueFormat        = "value %T"
	rankOutsideFormat  = "member %d outside enum %s"
	exprFormat         = "expression %T"
	kindNumberFormat   = "kind %d"
)

// modeNames and kindNames name a mode and a kind in messages.
var (
	modeNames = [...]string{ir.ModeNone: "none", ir.ModeBaked: "baked", ir.ModeEmbedded: "embedded", ir.ModeData: "data", ir.ModeTypes: "types", ir.ModeDefines: "defines"}
	kindNames = [...]string{
		types.Case: "case type", types.VariantKind: "variant kind", types.Optional: "optional",
		types.Map: "map", types.DepMap: "dependent map", types.Table: "table-typed field",
		types.Never: "Never", types.Range: "Range", types.Func: "function type", types.Pair: "pair",
		types.TypeApp: "dependent type", types.DepUnion: "dependent union", types.Define: "define",
	}
)

// The load errors generated code reports, and the conformance failure line (CODEGEN.md §7.6; CONFORMANCE.md §7.2).
const (
	failArrayFormat       = "dec.Fail(%s, \"expected an array\");"
	unknownCaseFormat     = "dec.Fail(%s, \"unknown case \" + tag);"
	failEntryFormat       = "if (e == nullptr) return dec.Fail(%s, \"no entry \" + %s), false;"
	resolveOptionalFormat = "if (%s && (%s = %s%s)) == nullptr) return dec.Fail(%s, \"no entry \" + %s), false;"
	resolveFormat         = "if ((%s = %s%s)) == nullptr) return dec.Fail(%s, \"no entry \" + %s), false;"
	failLoadText          = "error = dec.Error(), false"
	failSnapshotText      = "error = dec.Error(), nullptr"
	failMissingFormat     = "dec.Fail(%s, \"missing\");"
	noBranchLine          = "dec.Fail(key, \"no branch for this value\");"
	noBranchAtFormat      = "dec.Fail(%s, \"no branch for this value\");"
	nullElemFormat        = "if (%s.is_null()) return dec.Fail(%s, \"null\"), false;"
	failureTextFormat     = "%s: %s(%s) = %s [%%.*s], canon says %s [%%s]\n"
)

// E8302's signal, and the conditions under which LoadInputs refuses a variable (CODEGEN.md §5.12; EVALUATION.md §11.3).
const (
	inputGetterFormat     = "%s %s() const { if (!%s) canon::OnEvalError(%s, %s); %s }"
	notParsedFormat       = "!%s(%s, %s)"
	outsideFormat         = "%s < %s || %s > %s"
	float32OverflowFormat = "std::fabs(%s) >= 3.4028235677973366e+38"
	noMatchFormat         = "!" + ir.CppMatchPattern + "(%s, %s)"
	isMemberFormat        = "*%s == %s"
	orSep                 = " || "
	notValFormat          = "!%s"
)

// Strict loaders: calls of canon_runtime_json.h's detail helpers (CODEGEN.md §7.5).
const (
	jsonDetail         = "canon::json::detail::"
	bracedFormat       = "{%s}"
	keysReturnFormat   = "if (!" + jsonDetail + "Keys(%s, dec, %s)) return false;"
	keysStmtFormat     = jsonDetail + "Keys(%s, dec, %s);"
	objectReturnFormat = "if (!" + jsonDetail + "Object(%s, dec)) return false;"
	stepOpenFormat     = "if (const nlohmann::json* %s = " + jsonDetail + "Step(%s, dec, %s)) {"
	cellOpenFormat     = "if (const nlohmann::json* %s = " + jsonDetail + "Cell(%s, dec, %s, %t)) {"
	intBoolFormat      = "if (dec.AsIntIn(%s, %s, 0, 1, n)) %s = n == 1;"
	bitsTempLine       = "uint64_t n = 0;"
	maskFormat         = "0x%x"
	emptyFlagLine      = "bool empty = false;"
	slotCheckFormat    = "if (!" + jsonDetail + "Slot(%s, dec, %s[s], %s[s], empty)) continue;"
	cellsArrayFormat   = "constexpr const char* cells[] = {%s};"
	cellsKey           = "cells[c]"
	definesOpenFormat  = "constexpr std::array<std::pair<std::string_view, int64_t>, %d> %s = {{" + newline
	defineEntryFormat  = "{%s, %s},"
	definesClose       = "}};"
	// branchesOpenFormat opens a build-time branch table, its entries written as a define table's (CODEGEN.md §5.6, DECISIONS 350).
	branchesOpenFormat = "constexpr std::array<std::pair<%s, %s>, %d> %s = {{" + newline
	// branchesOpenAddressFormat opens a branch table whose branches are opened enum members, held by address.
	branchesOpenAddressFormat = "constexpr std::array<std::pair<%s, const %s*>, %d> %s = {{" + newline
	// branchKeyFormat is the key a branch lookup hoists, once per lookup.
	branchKeyFormat = "key%d"
	// branchFoundFormat is the discriminant a branch table's search found.
	branchFoundFormat = "%s[lo%d].second"
	// lineFormat writes a line as it is.
	lineFormat       = "%s"
	defineCallFormat = jsonDetail + "Define(%s, %s, dec, %s, %s, %s);"
	emplaceCall      = ".emplace()"
	emplaceBackCall  = ".emplace_back()"
)

// Table fields (CODEGEN.md §4.2, §5.8; WIRE.md §5.7): a nested table is a canon::KeyedList of its rows by id, read from an object in file order.
const (
	tableEntriesFormat = "std::vector<" + jsonDetail + "TableEntry> tab%[1]d;"
	tableReadFormat    = "if (" + jsonDetail + "Table(%[1]s, dec, tab%[2]d)) {"
	tableRowsFormat    = "std::vector<%[1]s> tv%[2]d(tab%[2]d.size());"
	tableKeysLine      = "std::vector<std::string> tk%d;"
	tableLoopFormat    = "for (size_t ti%[1]d = 0; ti%[1]d < tab%[1]d.size(); ++ti%[1]d) {"
	tableRowPush       = "dec.Push(*tab%[1]d[ti%[1]d].key);"
	tableDecodeFormat  = "%[1]s(*tab%[2]d[ti%[2]d].row, dec, tv%[2]d[ti%[2]d]);"
	tableIDFormat      = "tv%[1]d[ti%[1]d]." + idMember + " = *tab%[1]d[ti%[1]d].key;"
	tableRetiredFormat = "tv%[1]d[ti%[1]d]." + retiredMember + " = tab%[1]d[ti%[1]d].retired;"
	tableKeyPushFormat = "tk%[1]d.push_back(*tab%[1]d[ti%[1]d].key);"
	tableFromFormat    = "%[1]s = canon::KeyedList<std::string, %[2]s>::FromRows(std::move(tv%[3]d), std::move(tk%[3]d));"
	tableIDExprFormat  = "%s.At(%s)." + idMember
	tableOrdersDecl    = "\n        canon::json::KeyOrders orders;"
	tableOrdersArg     = ", orders"
	tableFieldText     = "a table field of a record of another package, or of no record"
)

// Map fields (CODEGEN.md §5.9, WIRE.md §5.8; DECISIONS 312): a canon::FlatMap read from an object in file order.
const (
	mapMembersFormat = "std::vector<" + jsonDetail + "MapEntry> mm%d;"
	mapReadFormat    = "if (" + jsonDetail + "Members(%[1]s, dec, mm%[2]d)) {"
	mapEntriesFormat = "std::vector<canon::FlatMap<%[1]s, %[2]s>::Entry> me%[3]d;"
	mapLoopFormat    = "for (size_t mi%[1]d = 0; mi%[1]d < mm%[1]d.size(); ++mi%[1]d) {"
	mapKeyExpr       = "*mm%[1]d[mi%[1]d].key"
	mapValueExpr     = "(*mm%[1]d[mi%[1]d].value)"
	mapTextKeyFormat = "const nlohmann::json mj%[1]d(" + mapKeyExpr + ");"
	mapIntKeyFormat  = "nlohmann::json mj%[1]d;"
	mapIntCheckFmt   = "if (!" + jsonDetail + "IntKey(" + mapKeyExpr + ", dec, mj%[1]d)) continue;"
	mapJSONKeyFormat = "mj%d"
	mapElemFormat    = "const_cast<%s&>(%s.At(%s).second)"
	mapEntryFormat   = "%s.At(%s)"
	mapPathFormat    = jsonDetail + "KeyPath(%s, %s)"
	mapKeyCheckFmt   = "if (%s%s) == nullptr) return dec.Fail(%s, \"no entry \" + %s), false;"
	mapKeyLocal      = "mk%d"
	mapValueLocal    = "mv%d"
	mapEmplaceFormat = "me%[1]d.emplace_back(std::move(mk%[1]d), std::move(mv%[1]d));"
	mapFromFormat    = "%[1]s = canon::FlatMap<%[2]s, %[3]s>::FromEntries(std::move(me%[4]d));"
)

// A baked emit's id enums, data, accessors, constexpr lookups, integer lookups' entry checks and key reads' helpers (CODEGEN.md §5.3, §5.9, §5.10, §7.3; DECISIONS 293, 530 (D-INTLOOKUP), 531 (D-KEYREAD)).
const (
	faultFormat           = "if (%s) { %s(); %s = %s; }"
	keyEntryFormat        = "const %s* %s = %s;"
	keyMissingFormat      = "if (%s == nullptr) { canon::KeyNotFound(); return %s; }"
	keyAbortFormat        = "if (%s == nullptr) { canon::KeyNotFound(); std::abort(); }"
	dataPrefix            = "d."
	dataGetFormat         = "detail::%s::Get().%s"
	rowRefFormat          = "auto& %s = %s.rows_[%d];"
	rowVarFormat          = "r%d"
	rowAliasFormat        = "auto& %s = %s;"
	emplaceStmtFormat     = "%s.emplace();"
	makeUniqueFormat      = "%s = std::make_unique<%s>();"
	entryAddrFormat       = "&%s.rows_[%d]"
	emplaceCaseFormat     = "%s." + ir.CppVariantMember + ".emplace<%d>();"
	caseRefFormat         = "auto& %s = %s." + ir.CppVariantMember + ".emplace<%d>();"
	emplaceBranchFormat   = "%s." + ir.CppVariantMember + ".emplace<%d>(%s);"
	resizeFormat          = "%s.resize(%d);"
	entriesFormat         = "std::vector<%s::Entry> %s(%d);"
	entryFirst            = ".first"
	entrySecond           = ".second"
	fromEntriesMoveFormat = "%s::FromEntries(std::move(%s))"
	keyedRowsFormat       = "%s = canon::KeyedList<%s, %s>::FromRows(std::vector<%s>(%d), {%s});"
	// bulkMinElems is the fewest elements read from an array, not written inline (DECISIONS 392).
	bulkMinElems = ir.CppBulkMinElems
	rowsField    = "rows_"
	// buildWholeLines is the lines of Build outside its statements: `Data d;` and `return d;` (text/baked_access.txt; CODEGEN.md §2.11).
	buildWholeLines = 2
	partDeclFormat  = "static void %s(Data& d);"
	partCallFormat  = "%s(d);"
	// decodeParams are the parameters of a decoder and of each of its parts (CODEGEN.md §2.11, §7.6).
	decodeParams          = "(const nlohmann::json& v, canon::json::Decoder& dec, %s& out)"
	decodePartDeclFormat  = "static bool %s" + decodeParams + ";"
	decodePartOpenFormat  = "bool %s::%s" + decodeParams + " {\n"
	decodePartCallFormat  = "if (!%s::%s(v, dec, out)) return false;"
	decodeTailLines       = 1 // a decoder's `return dec.Ok();`, outside its units
	decodePartTailLines   = 1 // a part's `return true;`
	entryAtFormat         = "&%s.rows_[%s]"
	sliceFormat           = "%s(%s + %s[i], %s + %s[i + 1])"
	notFromWireFormat     = "!%s(%s)"
	inlineArrayOpenFormat = "inline constexpr %s %s[] = {\n"
	viewFormat            = "std::string_view(%s, %d)"
	sizedStringFormat     = "std::string(%s, %d)"
	nulText               = "\x00"
	// sizedTableMin is the fewest entries of an enum table written as sized views (DECISIONS 392).
	sizedTableMin     = 1024
	nestedIndexFormat = "n%d"
	nestedOuter       = "[]"
	nestedInner       = "[&]"
	sliceRangeFormat  = "%s(%s + %s, %s + %s)"
	nextBoundFormat   = "%s[%s + 1]"
	nestedLeafFormat  = "%s(%s[%s])"
	nestedListFormat  = "%[1]s { %[2]s v; v.reserve(%[4]s - %[3]s); for (size_t %[5]s = %[3]s; %[5]s < %[4]s; ++%[5]s) v.push_back(%[6]s); return v; }()"
	nestedMapFormat   = "%[1]s { std::vector<%[2]s::Entry> e; e.reserve(%[4]s - %[3]s); for (size_t %[5]s = %[3]s; %[5]s < %[4]s; ++%[5]s) e.emplace_back(%[6]s, %[7]s); return %[2]s::FromEntries(std::move(e)); }()"
	partDefFormat     = "void %s::%s(Data& d) {\n%s}\n\n"
	rangeFormat       = "%s(std::begin(%s), std::end(%s))"
	pairFormat        = "std::pair<%s, %s>"
	fromArrayFormat   = "%s::FromEntries(%s)"
	entryVectorFormat = "std::vector<%s::Entry>"
	entriesLoopFormat = "[&d] { %s v; v.reserve(%d); for (const size_t i : %s) v.push_back(&%s.rows_[i]); return v; }()"
	keyedFromFormat   = "%s = canon::KeyedList<%s, %s>::FromRows(std::vector<%s>(%d), %s);"
	cellsCopyFormat   = "std::copy(std::begin(%s), std::end(%s), %s.begin());"
	declFormat        = "%s;\n"
	funcLineFormat    = "%s { %s }\n"
	funcOpenFormat    = "%s {\n"
	cellsFormat       = "inline constexpr std::array<%s, %d> %s = %s;\n"
	constexprPrefix   = "inline constexpr "
	maybeUnused       = "[[maybe_unused]] "
	idEnumDocFormat   = "The key of an entry of %s. Store or send ToWire(id): the underlying value is\na position, not an id, and changes when entry files move."
	idJSONDocFormat   = "nlohmann/json would write the position: write ToWire(id), read %s(s)."
	enumJSONDocFormat = "nlohmann/json would write the position: write ToWire(v), read %s(s)."
	branchJSONDoc     = "nlohmann/json would write the position: store the discriminant."
	idToJSONDeleted   = "template <typename J> void to_json(J&, %s) = delete;"
	idFromJSONDeleted = "template <typename J> void from_json(const J&, %s&) = delete;"
	getFormat         = "const %s& Get(%s id) const { const size_t i = static_cast<size_t>(id); if (i >= rows_.size()) std::abort(); return rows_[i]; }"
	// maxInline is the widest initializer written on one line; a longer one puts one item per line.
	maxInline = 80
)

// A baked container's rows and lookups: Find and FindBy<F> are declared in the header and defined in the .gen.cpp over sorted constant tables (CODEGEN.md §5.9, §7.3; DECISIONS 432).
const (
	bakedLenFormat    = "size_t Len() const { return rows_.size(); }"
	bakedAtFormat     = "const %s& At(size_t i) const { return rows_[i]; }"
	bakedAllFormat    = "const std::vector<%s>& All() const { return rows_; }"
	bakedFindFormat   = "const %s* Find(%s %s) const;"
	bakedFindByFormat = "const %s* %s(%s %s) const;"
	bakedRowsFormat   = "std::vector<%s> rows_;"
	findDefFormat     = "const %s* %s::%s(%s " + keyParam + ") const"
	findName          = "Find"
	rowHitFormat      = "&rows_[" + indexFormat + "]" // the row at the position beside the key found: a table's rows (CODEGEN.md §5.9)
	cppNullptr        = "nullptr"
	foreignWireLine   = indentUnit + "const std::string_view " + wireParam + " = " + ir.CppToWire + "(" + keyParam + ");\n"
)

// Make hooks, rows and readers of other packages' classes (CODEGEN.md §2.8, §5.9, §5.14; DECISIONS 323).
const (
	staticPrefix      = "static "
	pushValueFormat   = "%s.push_back(%s);"
	bakedLocalFormat  = "b%d_" // a baked literal's locals of another package's class, one prefix per block depth
	inlinePrefix      = "inline "
	declFormatLine    = "%s;"
	funcOpenLine      = "%s {"
	makeCallFormat    = "%s::%s(%s)"
	emplaceHookFormat = "out." + ir.CppVariantMember + ".emplace<%d>(%s(%s));"
	hookGetFormat     = "&%s().Get(%s)"
	hookFindFormat    = "%s().Find(%s)"
	hookEachFormat    = "for (const auto& k : %s) %s.push_back(%s);"
	hookIfFormat      = "if (%s) %s = %s;"
	hookKeyVar        = "k"
	rowOpenFormat     = "class %s : public %s {\n" + publicLabel + "\n"
	baseOfFormat      = "static_cast<%s&>(%s)"
	rowRecordParam    = "record"
	rowRetiredParam   = "retired"

	tableRowFormat         = "tv%[1]d[ti%[1]d]"
	tableKeyFormat         = "*tab%[1]d[ti%[1]d].key"
	tableRetiredExprFormat = "tab%[1]d[ti%[1]d].retired"
	foreignLoadDeclFormat  = "std::shared_ptr<const %s> %s(const std::string& path, std::string& error);"
	readerDeclFormat       = "bool %s(const nlohmann::json& v, canon::json::Decoder& dec, %s& out);\n"
	readerOpenFormat       = "bool %s(const nlohmann::json& v, canon::json::Decoder& dec, %s& out) {\n"
	notOkReturnLine        = "if (!dec.Ok()) return false;"
	findCallPrefix         = "().Find("
	unwrittenHook          = "another package's class whose owner writes no make hook (its loader resolves a ref)"
	entryKeyVarFormat      = "k%d"
	entryIDOpenFormat      = "if (std::string %[1]s; dec.AsString(%[2]s, %[3]s, %[1]s)) {"
	entryIDParseFormat     = "if (const auto entry = %[1]s(%[2]s)) %[3]s = *entry; else dec.Fail(%[4]s, \"no entry \" + %[2]s);"
	ownIDParseFormat       = "if (const auto entry = %[1]s(%[2]s)) %[3]s = *entry; else dec.Fail(%[4]s, \"unknown value \" + %[2]s);"

	// Opened enums (CODEGEN.md §5.2, DECISIONS 362) and the text decoders (§5.13, DECISIONS 363).
	openClassOpenFormat = "class %[1]s {\n" + publicLabel + "\n    %[1]s() = default;\n    explicit %[1]s(std::string wire) : %[2]s(std::move(wire)) {}\n\n"
	openMemberFormat    = "static const %s %s;"
	openClassTailFormat = "    friend bool operator==(const %[1]s& a, const %[1]s& b) noexcept { return a.%[2]s == b.%[2]s; }\n" +
		"    friend bool operator!=(const %[1]s& a, const %[1]s& b) noexcept { return a.%[2]s != b.%[2]s; }\n" +
		"    friend bool operator<(const %[1]s& a, const %[1]s& b) noexcept { return a.%[2]s < b.%[2]s; }\n" +
		"    friend std::string_view %[3]s(const %[1]s& v) noexcept;\n\n" + privateLabel + "\n    std::string %[2]s;\n};\n\n"
	openDefineFormat     = "inline const %[1]s %[1]s::%[2]s{%[3]s};"
	openToWireFormat     = "inline std::string_view " + ir.CppToWire + "(const %[1]s& v) noexcept { return v.%[2]s; }\n\n"
	openHashFormat       = "\ntemplate <>\nstruct std::hash<%[1]s> {\n    size_t operator()(const %[1]s& v) const noexcept { return std::hash<std::string_view>{}(%[2]s" + ir.CppToWire + "(v)); }\n};\n"
	openBitMemberFormat  = "static_cast<uint64_t>(*" + ir.CppToCode + "(m))"
	openBitsTestFormat   = "if ((n & " + openBitMemberFormat + ") != 0) %s.push_back(m);"
	openBitsArrayFormat  = "const %s bits[] = {%s};"
	openBitsLoopFormat   = "for (const %s& m : bits) {"
	shortOpenEnum        = "OpenEnum"
	asOpenEnum           = "AsOpenEnum"
	openCodeKeyFormat    = "[](const %s& e) { return canon::json::detail::KeyToken(static_cast<%s>(*" + ir.CppToCode + "(e))); }"
	textDocFormat        = "/// Reads the text of %s's file, in file order; no value (and the error set) unless all of it decodes."
	textDeclFormat       = "std::optional<%s> %s(std::string_view text, std::string& error);"
	dependentEqualFormat = "%s == %s"
	dependentOrSep       = " || "
)

// The formats of the enum helpers the .gen.cpp defines as tables, and of a @codes enum's ordinal (CODEGEN.md §5.2, §5.3; DECISIONS 383).
const (
	nameSigFormat        = "std::string_view %s(%s v)"
	fromWireSigFormat    = "std::optional<%s> %s(std::string_view wire)"
	fromCodeSigFormat    = "std::optional<%s> %s(%s code)"
	ordinalSigFormat     = "inline constexpr size_t %s(%s v)"
	openNameSigFormat    = "std::string_view " + ir.CppToName + "(const %s& v)"
	openKnownSigFormat   = "bool " + ir.CppIsKnown + "(const %s& v)"
	retiredSigFormat     = "bool " + ir.CppIsRetired + "(%s v)"
	openRetiredSigFormat = "bool " + ir.CppIsRetired + "(const %s& v)"
	openToCodeSigFormat  = "std::optional<%s> " + ir.CppToCode + "(const %s& v)"
	idFromWireSigFormat  = "std::optional<%s> %s(std::string_view key)"
	wireKeyLineFormat    = indentUnit + "const std::string_view key = %s(v);\n"
	codeLineFormat       = indentUnit + "const %[1]s code = static_cast<%[1]s>(v);\n"
	sizeCallFormat       = "%s.size()"
	localTableFormat     = "constexpr std::array<%s, %d> %s = %s;\n"
)

// The tables an enum's helpers read, written once, and the searches over them (CODEGEN.md §5.2, §5.3; DECISIONS 430).
const (
	midVar              = "mid"
	indexHole           = "%s"
	byWireAtFormat      = "%s[%s[%%s]]" // a wire through the positions sorted by wire
	openPlainNameFormat = "%s {\n" + indentUnit + "return %s(" + enumArg + ");\n}\n\n"
)

// Optional list elements and map values (CODEGEN.md §4.2, WIRE.md §5.4; DECISIONS 385).
const (
	notNullOpenFormat = "if (!%s.is_null()) {"
)

// The public Decode of an nlohmann::ordered_json, beside the one of an nlohmann::json (CODEGEN.md §5.13; DECISIONS 437).
const (
	publicOrderedDeclFormat = "static std::optional<%s> " + ir.CppDecode + "(const nlohmann::ordered_json& v, std::string& error);"
)

// Built defaults of types-mode decoders (CODEGEN.md §5.13; DECISIONS 386).
const (
	defaultStaticFormat  = "static const %s %s = [] {"
	defaultLocalFormat   = "%s %s;"
	defaultCloseLine     = "}();"
	defaultBuilt         = "db"
	defaultKeptFormat    = "dk_%s"
	makeUniqueCopyFormat = "std::make_unique<%s>(%s)"
)

// Literal unions over a ref (CODEGEN.md §4.1, §5.8; DECISIONS 387).
const (
	unionEntryFormat    = "if (%s!%s(%s)) dec.Fail(%s, \"no entry \" + %s);"
	unionOwnEntryFormat = "if (%s!%s(%s)) dec.Fail(%s, \"unknown value \" + %s);"
	// checkReturnFormat and checkFailFormat refuse a key naming no entry, in a Resolve and in a reader: an if-init, then the condition.
	checkReturnFormat    = "if (%s%s) return dec.Fail(%s, \"no entry \" + %s), false;"
	checkFailFormat      = "if (%s%s) dec.Fail(%s, \"no entry \" + %s);"
	nullCompare          = ") == nullptr"
	enumKeyInitFormat    = "const auto ke = %s(%s); "
	enumKeyMissingFormat = "(!ke || %s*ke) == nullptr)"
)

// The forms of strForm: for a std::string, a std::string_view, an element of a constexpr array,
// a conformance vector's pointer and length.
const (
	stringForm strForm = iota
	viewForm
	arrayForm
	pairForm
)

// A conformance vector's members are free constants, a String's or an optional's an unnamed struct; the call builds its views and optionals (DECISIONS 543).
const (
	textStruct           = "struct { const char* p; std::size_t n; }"
	optionalTextStruct   = "struct { bool ok; const char* p; std::size_t n; }"
	optionalStructFormat = "struct { bool ok; %s v; }"
	textCellFormat       = "%s, %d"
	viewPairFormat       = "std::string_view(%[1]s.p, %[1]s.n)"
	optionalValueFormat  = "%s.v"
	optionalArgFormat    = "%[1]s.ok ? std::optional<%[2]s>(%[3]s) : std::nullopt"
	sizedArgsFormat      = "static_cast<int>(%[1]s.n), %[1]s.p"
	showTextCallFormat   = "Show(%[1]s.ok, %[1]s.p, %[1]s.n).c_str()"
	showValueCallFormat  = "Show(%[1]s.ok, %[1]s.v).c_str()"
	showTextLine         = "std::string Show(bool ok, const char* p, std::size_t n) { return ok ? std::string(p, n) : \"none\"; }\n"
)

// What a translated function's control flow is malformed by (CONFORMANCE.md §2.5).
const (
	noScrutineeText = "a match on something else than an enum or a variant's kind"
	stmtNilText     = "a statement without its parts"
	outsideLoopText = "break or continue outside a loop"
	unlabelledText  = "a break across a switch in a loop without its label"
)

// Control flow of a translated function (CONFORMANCE.md §2.5; CODEGEN.md §5.10).
const (
	varLocalFormat      = "%s %s = %s;"
	stringVarFormat     = "std::string %s(%s);"
	defaultOpen         = "default: {"
	breakStmt           = "break;"
	continueStmt        = "continue;"
	returnZeroStmt      = "return {};"
	gotoFormat          = "goto %s;"
	labelLineFormat     = "%s:;"
	evalErrorFormat     = "canon::OnEvalError(%s, %s);"
	qualifiedFormat     = "%s.%s"
	forOpenFormat       = "for (int64_t %s = %s; %s < %s; ++%s) {"
	matchLambdaFormat   = "[&]() -> %s { %s }()"
	lambdaDefaultFormat = "default: { %s return {}; }"
	signalsFormat       = "const std::uint64_t %s = canon::EvalSignals();"
	guardOpenFormat     = "if (canon::EvalSignals() == %s) {"
)

// The first pass over a translated body (translateBody): its temporaries, which are no identifiers, and the marks of a label, whose name no local can hide (CODEGEN.md §3.4, §5.10).
const (
	probeTempFormat = "#%d"
	gotoWord        = "goto"
	labelMark       = ":"
)

// The identifiers generated code writes unqualified in a translated body, beside the plan's names (CODEGEN.md §3.4).
var fixedIdents = []string{
	"int8_t", "int16_t", "int32_t", "int64_t", "uint8_t", "uint16_t", "uint32_t", "uint64_t", "size_t", "double", "float", "bool",
	ir.CppToName, ir.CppToWire, ir.CppIsRetired, ir.CppIsKnown, ir.CppToCode,
}
