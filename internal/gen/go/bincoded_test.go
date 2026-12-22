package gogen_test

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// The coded-table test (ADR-0028 §7 test 10): BINARY.md §11's coded source, binwire's, its emits replaced by a Go data emit of its two coded tables (Vector 10, a plain list, is E8015 in data mode; its fields have no doc comment, W1002) and of codedExtra's, and the edits of its cases.
const (
	codedSource      = vectorsProject + "/coded/coded.canon"
	codedVectorFmt   = vectorsProject + "/coded.%s.cbin"
	codedPkg         = "coded"
	codedFile        = "coded/coded.canon"
	codedPkgDir      = "go/coded"
	codedGenFile     = "go/coded/coded.gen.go"
	codedSmoke       = "testdata/smoke/bincoded_test.go"
	codedVectorEmits = "emit bin { out: \"bin/\" }\nemit json { out: \"json/\" }\n"
	codedDataEmits   = "emit bin { out: \"@out/bin/coded/\" }\nemit json { out: \"@out/json/coded/\" }\n" +
		"emit go { out: \"@out/go/coded\", package: \"coded\", mode: data, values: [badges, streams, medals, pins] }\n"
	codedOrderSearch  = "BinarySearchFunc(self.order" // a Find over the key order, which no coded container holds (D12)
	codedLastKey      = 3                             // the key column's last code, champion's 7
	codedNoMember     = 5                             // a UInt16 no badge holds
	codedPastType     = 1 << 16                       // past UInt16
	codedOtherCode    = 2                             // veteran's code, written in founder's row
	codedRemoved      = "legacy"
	codedFirstMissing = "fourth" // of medals without first and fourth: the first missing in code order, first being the first in entry order
)

// codedExtra are the coded tables the vectors lack: medals, whose codes are not in entry order, and pins, read through the snapshot (@reload).
const codedExtra = `
/// A coded table whose codes are not in entry order.
record Medal {
  /// Its code.
  code: Int16 @stable
}

/// The medals: in entry order first, second, third, fourth; in code order second, third, fourth, first.
let medals: stable table Medal = {
  first { code: 5 }
  second { code: -2 }
  retired third { code: 1 }
  fourth { code: 3 }
}

/// A coded table read through the snapshot.
record Pin {
  /// Its code.
  code: UInt8 @stable
}

/// The pins, loaded with the snapshot, not in code order.
@reload
let pins: stable table Pin = {
  b { code: 9 }
  a { code: 4 }
  c { code: 6 }
}
`

// codedValues are the values read, each built by the pipeline and equal to its BINARY.md §11 vector.
var codedValues = []string{"badges", "streams"}

// BINARY.md §5.5, §6.1 step 12, §6.2 step 4, §8 rule 9, CODEGEN.md §5.3, §5.9, §5.11 (ADR-0028 §7 test 10; D12, A17): the coded vectors load through the generated data reader; Get of every member is its row, and Find and FindBy<code> are Get of the key's or code's id, in a file whose rows are in entry order and in one whose rows are in reverse entry order (rowOf, built at open from each row's id), through Open and through the snapshot; no coded container searches a key order; R short of the member count is `noRow` naming the first member in code order without a row; a key-column code no member holds is `keyCode`; one past its code type is `keyRange`, not `keyCode`; a row whose code field differs from its key-column code is `codeField`. Every verdict is binwire.Verdict's text.
func TestBinCodedTable(t *testing.T) {
	t.Parallel()
	src := string(readText(t, codedSource))
	if !strings.Contains(src, codedVectorEmits) {
		t.Fatalf("%s holds no emits %q", codedSource, codedVectorEmits)
	}
	d := buildDataSources(t, map[string]string{codedFile: strings.Replace(src, codedVectorEmits, codedDataEmits, 1) + codedExtra}, diag.W1002.Def().Code)
	if bytes.Contains(d.files[codedGenFile], []byte(codedOrderSearch)) {
		t.Errorf("%s: a coded container's Find searches the key order, not Get of the key's id (ADR-0028 D12)", codedGenFile)
	}
	data := map[string][]byte{}
	for _, name := range codedValues {
		bv := d.value(t, codedPkg, name)
		if want := readText(t, fmt.Sprintf(codedVectorFmt, name)); !bytes.Equal(bv.file, want) {
			t.Errorf("%s: the build's file is not BINARY.md §11's vector", name)
		}
		data[name+dataExt] = bv.file
	}
	badges, medals, pins := d.value(t, codedPkg, "badges"), d.value(t, codedPkg, "medals"), d.value(t, codedPkg, "pins")
	reversed := reversedEntries(t, badges)
	data["reversed"+dataExt], data["medals"+dataExt] = reversed, medals.file
	data["snap/pins"+dataExt], data["snaprev/pins"+dataExt] = pins.file, reversedEntries(t, pins)
	short := withoutKeys(t, badges, codedRemoved)
	unordered := withoutKeys(t, medals, "first", codedFirstMissing)
	for _, c := range []struct {
		bv     binValue
		file   []byte
		member string
	}{{badges, short, codedRemoved}, {medals, unordered, codedFirstMissing}} {
		if text, variant := dataVerdict(t, c.bv, c.bv.v.Name+dataExt, c.file, nil); variant != "noRow" || !strings.Contains(text, " "+c.member+";") {
			t.Errorf("%s short: binwire says %q (%s), want noRow naming %s", c.bv.v.Name, text, variant, c.member)
		}
	}
	keys := layoutOf(badges.file).dir + dirEntryWidth
	cases := []dataCase{
		{"badges as built", "badges", badges.file, ""},
		{"streams as built", "streams", data["streams"+dataExt], ""},
		{"medals as built", "medals", medals.file, ""},
		{"rows in reverse entry order", "badges", reversed, ""},
		{"R one short of the member count", "badges", short, "noRow"},
		{"R two short, the first missing in code order not in entry order", "medals", unordered, "noRow"},
		{"a key-column code no member holds", "badges", sealed(badges.file, setU64(keys+codedLastKey*byteAlign, codedNoMember)), "keyCode"},
		{"a key-column code past UInt16", "badges", sealed(badges.file, setU64(keys, codedPastType)), "keyRange"},
		{"a code field other than its key", "badges", resealed(badges.file, setByte(badges.itemAt(t, "badges[0].code"), codedOtherCode)), "codeField"},
	}
	d.runBuilt(t, codedPkgDir, codedSmoke, mergeData(data, d.badCases(t, codedPkg, nil, cases)))
}

// reversedEntries is bv's coded table encoded with its entries in reverse order: the key column and the order are the same codes, the rows in another order than the generated id's positions.
func reversedEntries(t *testing.T, bv binValue) []byte {
	t.Helper()
	tbl, ok := bv.v.V.(*value.Table)
	if !ok {
		t.Fatalf("%s holds no table", bv.v.Name)
	}
	rev := *tbl
	rev.Entries = slices.Clone(tbl.Entries)
	slices.Reverse(rev.Entries)
	return encodedAs(t, bv, &rev, bv.v.Type.Coded)
}

// withoutKeys is bv's coded table encoded without the entries keyed keys, under its own schema: the writer is given an id block without those members too, so the file is a coded table short of the reader's id block (BINARY.md §5.5).
func withoutKeys(t *testing.T, bv binValue, keys ...string) []byte {
	t.Helper()
	tbl, ok := bv.v.V.(*value.Table)
	if !ok || bv.v.Type.Coded == nil {
		t.Fatalf("%s is no coded table", bv.v.Name)
	}
	short, set := *tbl, *bv.v.Type.Coded
	short.Entries, set.Keys, set.Codes, set.Retired = nil, nil, nil, nil
	for i, e := range tbl.Entries {
		if slices.Contains(keys, bv.v.Type.Coded.Keys[i]) {
			continue
		}
		short.Entries = append(short.Entries, e)
		set.Keys, set.Codes = append(set.Keys, bv.v.Type.Coded.Keys[i]), append(set.Codes, bv.v.Type.Coded.Codes[i])
		set.Retired = append(set.Retired, bv.v.Type.Coded.Retired[i])
	}
	if len(short.Entries) != len(tbl.Entries)-len(keys) {
		t.Fatalf("%s holds not every key of %v", bv.v.Name, keys)
	}
	return encodedAs(t, bv, &short, &set)
}

// encodedAs is bv's value encoded with the table tbl and the id block set in place of its own.
func encodedAs(t *testing.T, bv binValue, tbl *value.Table, set *ir.IDSet) []byte {
	t.Helper()
	v := *bv.v
	v.V, v.Type.Coded = tbl, set
	methods, _ := ir.DataMethods(bv.p)
	file, err := binwire.Encode(&binwire.Input{Pkg: bv.p, Value: &v, Methods: methods})
	if err != nil {
		t.Fatal(err)
	}
	return file
}
