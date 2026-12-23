package cruntime

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/diag/catalog"
)

// How canon_c_bin.c holds its texts and canon_c_bin.h its codes, and how a text case is written to the driver.
const (
	textCase     = "text" + tab
	textsLabel   = "the/data.cbin"
	siteArg      = "site"
	noValueName  = "noValue"
	tsUnsafeName = "tsUnsafe" // a site-holding variant that only TypeScript mode gives (BINARY.md §6.3, §6.4)
	fileArg      = "file"
	offsetArg    = "offset"
	ownTemplate  = "-"
	codePrefix   = "CANON_BIN_"
	okCode       = "OK"
	unsignedMark = "u"
	signedMark   = "i"
	textMark     = "t"
	sampleOffset = 4242
	sampleBase   = 7
	wholeCap     = 4096
	negativeCode = -7
	lineFmt      = "%d %s"
	literalMost  = 4095
)

var (
	// reTextEntry is an entry of the runtime's templates: k<Variant> and the raw template.
	reTextEntry = regexp.MustCompile(`(?m)^ {4}CANON_BIN_TEXT\(k([A-Z][A-Za-z0-9]*), "((?:[^"\\]|\\.)*)"\)(?: \\)?$`)
	// reCodeBlock is canon_bin_code's enumerators; reCode is one, canon_c_bin.h's comments left out.
	reCodeBlock = regexp.MustCompile(`(?s)typedef enum canon_bin_code \{(.*?)\} canon_bin_code;`)
	reCode      = regexp.MustCompile(`\bCANON_BIN_([A-Z0-9_]+)\b`)
	// reCOnly is ERRORS.md §1.6's list of the variants only a C reader meets.
	reCOnly = regexp.MustCompile("one\\s+C-only\\s+variant\\s+\\(`([a-zA-Z]+)`\\)")
)

// typeName is a Type argument for diag's renderers.
type typeName string

func (n typeName) String() string { return string(n) }

// readerVariants are the E8154 variants a C reader meets, in the catalogue's order: every one but noValue and the ones only TypeScript mode gives, and the C-only one (ERRORS.md §1.6, CODEGEN.md §8a.12 CBR-09).
func readerVariants(t *testing.T) []diag.Variant {
	t.Helper()
	errorsMD, err := os.ReadFile(errorsSpec)
	if err != nil {
		t.Fatal(err)
	}
	planMD, err := os.ReadFile(planSpec)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Parse(errorsMD, planMD)
	cOnly := reCOnly.FindSubmatch(errorsMD)
	if err != nil || len(cat.BinTSOnly) == 0 || cOnly == nil {
		t.Fatalf("ERRORS.md §1.6 names no TypeScript-only and no C-only variant: %v", err)
	}
	var out []diag.Variant
	for _, v := range diag.E8154.Def().Variants {
		if v.Name != noValueName && v.Name != tsUnsafeName && !slices.Contains(cat.BinTSOnly, v.Name) {
			out = append(out, v)
		}
	}
	if !slices.ContainsFunc(out, func(v diag.Variant) bool { return v.Name == string(cOnly[1]) }) {
		t.Fatalf("the catalogue has no variant %s", cOnly[1])
	}
	return out
}

// holdsSite reports whether v's text names a site, so that a generated reader holds its template (ERRORS.md §1.6).
func holdsSite(v diag.Variant) bool {
	return slices.ContainsFunc(v.Args, func(a diag.Arg) bool { return a.Name == siteArg })
}

func upperFirst(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// codeOf is a variant's enumerator without its prefix: upper snake case (CBR-09).
func codeOf(variant string) string {
	var b strings.Builder
	for _, r := range variant {
		if unicode.IsUpper(r) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

// codes are canon_bin_code's enumerators in order, without their prefix: a code's number is its index.
func codes(t *testing.T) []string {
	t.Helper()
	block := reCodeBlock.FindStringSubmatch(BinHeader)
	if block == nil {
		t.Fatal("canon_c_bin.h has no enum canon_bin_code")
	}
	var out []string
	for _, m := range reCode.FindAllStringSubmatch(block[1], -1) {
		out = append(out, m[1])
	}
	if out[0] != okCode {
		t.Fatalf("canon_bin_code begins with %s", out[0])
	}
	return out
}

// CODEGEN.md §8a.12 CBR-09, CBR-13, ERRORS.md §1.6 (D-BINTEXTS, DECISIONS 773): canon_bin_code has one enumerator per variant a C reader meets; canon_c_bin.c's CANON_BIN_TEXT list is exactly those that hold no site, scratch included, each entry the raw template, in the enumerators' order; no literal passes C99's 4,095 bytes.
func TestCBinTexts(t *testing.T) {
	t.Parallel()
	variants, names := readerVariants(t), codes(t)
	entries := reTextEntry.FindAllStringSubmatch(BinSource, -1)
	held := 0
	for _, v := range variants {
		code := slices.Index(names, codeOf(v.Name))
		if code < 0 {
			t.Errorf("canon_bin_code has no %s%s", codePrefix, codeOf(v.Name))
			continue
		}
		at := slices.IndexFunc(entries, func(m []string) bool { return m[1] == upperFirst(v.Name) })
		switch {
		case holdsSite(v) && at >= 0:
			t.Errorf("k%s: the runtime holds a template with a site", upperFirst(v.Name))
		case !holdsSite(v) && (at != code-1 || entries[max(at, 0)][2] != v.Template):
			t.Errorf("k%s: entry %d for code %d, or not ERRORS.md's %q", upperFirst(v.Name), at, code, v.Template)
		case !holdsSite(v):
			held++
		}
	}
	if len(names) != len(variants)+1 || len(entries) != held {
		t.Errorf("%d codes and %d texts for %d variants, %d without a site", len(names), len(entries), len(variants), held)
	}
	for _, line := range strings.Split(strings.ReplaceAll(BinSource, "\\\n", ""), newline) {
		if len(line) > literalMost {
			t.Errorf("a logical line of %d characters, past C99's %d: %.60q", len(line), literalMost, line)
		}
	}
}

// CODEGEN.md §8a.12 CBR-09, CBR-13, ERRORS.md §1.2, §1.6: canon_bin_fail and canon_bin_render give diag's E8154 text of every variant a C reader meets, from the runtime's template or a generated reader's, the first failure kept; a negative code, INT64_MIN and UINT64_MAX in full; the escapes; and into a buffer of any size, 0 included, as much as fits with its NUL, returning the whole length.
func TestCBinRender(t *testing.T) {
	t.Parallel()
	names := codes(t)
	var cases []binCase
	for _, v := range readerVariants(t) {
		checkArgOrder(t, v)
		code := slices.Index(names, codeOf(v.Name))
		if !holdsSite(v) {
			cases = append(cases, sampleCase(t, code, ownTemplate, v))
		}
		cases = append(cases, sampleCase(t, code, v.Template, v))
	}
	keyCode := slices.Index(names, codeOf("keyCode"))
	negative := diag.E8154.TextKeyCode(textsLabel, sampleOffset, 0, strconv.Itoa(negativeCode))
	args := []string{unsignedMark + "0", signedMark + strconv.Itoa(negativeCode)}
	for capacity := range len(negative) + 3 {
		cases = append(cases, binCase{textLine(keyCode, ownTemplate, capacity, args),
			fmt.Sprintf(lineFmt, len(negative), negative[:min(len(negative), max(capacity-1, 0))])})
	}
	for _, n := range []struct{ arg, text string }{
		{signedMark + strconv.FormatInt(math.MinInt64, 10), strconv.FormatInt(math.MinInt64, 10)},
		{signedMark + strconv.FormatInt(math.MaxInt64, 10), strconv.FormatInt(math.MaxInt64, 10)},
		{unsignedMark + strconv.FormatUint(math.MaxUint64, 10), strconv.FormatUint(math.MaxUint64, 10)},
		{unsignedMark + "10000000000000000000", "10000000000000000000"}, {unsignedMark + "4294967296", "4294967296"},
		{unsignedMark + "0", "0"}, {signedMark + "-1", "-1"}, {textMark, ""}, {textMark + "{offset}", "{offset}"},
	} {
		cases = append(cases, rawCase(keyCode, "{a}", []string{n.arg}, n.text),
			rawCase(keyCode, "{{{a}}} {b}\\\\{a}{offset}", []string{n.arg, textMark + "z"}, "{"+n.text+"} z\\"+n.text+strconv.Itoa(sampleOffset)))
	}
	cases = append(cases, rawCase(keyCode, "{ab} {a} {ab} {files}", []string{unsignedMark + "1", unsignedMark + "2", unsignedMark + "3"}, "1 2 1 3"),
		rawCase(keyCode, "{a}[{b}]{a}", []string{unsignedMark + "1"}, "1[]1"))
	runBinCases(t, cases)
}

// textLine is the driver's line of canon_bin_fail with code, tmpl and args, rendered into capacity bytes.
func textLine(code int, tmpl string, capacity int, args []string) string {
	return textCase + strings.Join(append([]string{strconv.Itoa(code), tmpl, strconv.Itoa(capacity), strconv.Itoa(sampleOffset)}, args...), tab)
}

// rawCase is a template of a generated reader's and the text it gives.
func rawCase(code int, tmpl string, args []string, want string) binCase {
	return binCase{textLine(code, tmpl, wholeCap, args), fmt.Sprintf(lineFmt, len(want), want)}
}

// sampleCase is variant v refused as code from tmpl with sample arguments, and diag's text of the same.
func sampleCase(t *testing.T, code int, tmpl string, v diag.Variant) binCase {
	t.Helper()
	var args []string
	var in []reflect.Value
	for i, a := range v.Args {
		value, text := sampleArg(a, i)
		in = append(in, reflect.ValueOf(value))
		if a.Name != fileArg && a.Name != offsetArg {
			args = append(args, text)
		}
	}
	method := reflect.ValueOf(diag.E8154).MethodByName("Text" + upperFirst(v.Name))
	if !method.IsValid() {
		t.Fatalf("diag has no text of %s", v.Name)
	}
	return rawCase(code, tmpl, args, method.Call(in)[0].String())
}

// sampleArg is argument a (the i-th) as diag's renderer takes it and as the driver reads it.
func sampleArg(a diag.Arg, i int) (any, string) {
	n := sampleBase + i
	switch {
	case a.Name == fileArg:
		return textsLabel, ""
	case a.Name == offsetArg:
		return int64(sampleOffset), ""
	case a.Type == diag.ArgTypeInt:
		return int64(n), unsignedMark + strconv.Itoa(n)
	case a.Type == diag.ArgTypeUInt:
		return uint64(n), unsignedMark + strconv.Itoa(n)
	case a.Type == diag.ArgTypeType:
		return typeName("UInt16"), textMark + "UInt16"
	case a.Type == diag.ArgTypeKind:
		return diag.KindBinRetired, textMark + diag.KindBinRetired.Word()
	}
	s := a.Name + strconv.Itoa(i)
	return s, textMark + s
}

// checkArgOrder holds what canon_bin_fail's callers rely on: a template's placeholders, {file} and {offset} aside, first appear in the order of the variant's arguments, three at most (CBR-09).
func checkArgOrder(t *testing.T, v diag.Variant) {
	t.Helper()
	var seen, args []string
	for _, m := range rePlaceholder.FindAllStringSubmatch(v.Template, -1) {
		if m[1] != fileArg && m[1] != offsetArg && !slices.Contains(seen, m[1]) {
			seen = append(seen, m[1])
		}
	}
	for _, a := range v.Args {
		if a.Name != fileArg && a.Name != offsetArg {
			args = append(args, a.Name)
		}
	}
	if !slices.Equal(seen, args) || len(args) > maxErrorArgs {
		t.Errorf("%s: placeholders %v, arguments %v", v.Name, seen, args)
	}
}

// maxErrorArgs is canon_bin_error's room for arguments.
const maxErrorArgs = 3

// rePlaceholder is a template's {name}.
var rePlaceholder = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9]*)\}`)

// templatesIn is how many of canon_c_bin.c's templates b's executable holds.
func templatesIn(t *testing.T, b binBuild) int {
	t.Helper()
	exe, err := b.exe()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	held := 0
	for _, m := range reTextEntry.FindAllStringSubmatch(BinSource, -1) {
		if strings.Contains(string(data), m[2]) {
			held++
		}
	}
	return held
}

// CODEGEN.md §8a.12 CBR-09 (DECISIONS 773): under CANON_BIN_NO_TEXT the object holds no template, all of them without it; a refusal has no template, an argument of a section's name or a type is NULL and empty, and its code, offset, count and other arguments stay, schema's two identifiers included.
func TestCBinNoText(t *testing.T) {
	t.Parallel()
	all := len(reTextEntry.FindAllString(BinSource, -1))
	if with, without := templatesIn(t, binBuilds[0]), templatesIn(t, noTextBuild); with != all || without != 0 {
		t.Errorf("of %d templates, %s holds %d and %s %d", all, binBuilds[0].name, with, noTextBuild.name, without)
	}
	names := codes(t)
	code := func(variant string) int { return slices.Index(names, codeOf(variant)) }
	noTextBuild.check(t, []binCase{
		{itemLine("byte01", "", "", []byte{2}), fmt.Sprintf("%d 0 1 - 2", code("boolByte"))},
		{itemLine("uint", "5", "", []byte{6}), fmt.Sprintf("%d 0 1 - null:", code("intRange"))},
		{itemLine("str", "", "", []byte{1, 0xff}), fmt.Sprintf("%d 0 0 -", code("utf8"))},
		{editedStatuses(t, func(b []byte) { b[schemaTextAt]++ }), fmt.Sprintf("%d %d 2 - text:wec.Status@165009f3 text:vec.Status@165009f3", code("schema"), schemaTextAt)},
		{editedStatuses(t, func(b []byte) { b[rowCountAt+1] = 0xff }), fmt.Sprintf("%d %d 1 - null:", code("section"), statusesDirAt)},
	})
}
