package ir_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"golang.org/x/tools/txtar"
)

const (
	codedValuesFixture = "testdata/schemas/coded_values.txtar"
	eventTypesFile     = "resource.vocab.eventTypes.json"
	eventTypesLet      = "eventTypes"
	codeFieldName      = "code"
)

// codedEntry is a coded table's entry as its id block holds it: its key, its code and whether it is retired.
type codedEntry struct {
	key     string
	code    int64
	retired bool
}

// DECISIONS 619, 621 (owed 64 b): coded_values.txtar's eventTypes, the value FINGERPRINT vectors 4 and 10 reach through the world, holds the entries of examples/resource/vocab's eventTypes: the same keys in entry order, codes and retired marks. It fails when either gains, loses, reorders, recodes or retires an entry without the other.
func TestCodedFixtureMatchesVocab(t *testing.T) {
	want := vocabEntries(t)
	if len(want) == 0 {
		t.Fatalf("no entry of %s in the example", eventTypesLet)
	}
	if got := fixtureEntries(t); !slices.Equal(got, want) {
		t.Errorf("%s of %s:\n%v\nwant, as the example writes them:\n%v", eventTypesFile, codedValuesFixture, got, want)
	}
}

// vocabEntries are the entries of the example's eventTypes let, read from its source.
func vocabEntries(t *testing.T) []codedEntry {
	t.Helper()
	name := filepath.Join(examplesDir, "resource", "vocab", "vocab.canon")
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	fs := &source.FileSet{}
	src, err := fs.Add(name, "/"+name, data)
	if err != nil {
		t.Fatal(err)
	}
	var out []codedEntry
	for _, d := range syntax.Parse(src, syntax.FileSource, diag.NewBag(fs, "")).Decls {
		if l, ok := d.(*syntax.LetDecl); ok && l.Name != nil && l.Name.Name == eventTypesLet {
			out = append(out, literalEntries(t, l.Value.(*syntax.BraceLit))...)
		}
	}
	return out
}

// literalEntries are the entries of a table literal, each code its `code` field's integer.
func literalEntries(t *testing.T, lit *syntax.BraceLit) []codedEntry {
	t.Helper()
	var out []codedEntry
	for _, it := range lit.Items {
		e := it.(*syntax.EntryItem)
		c := codedEntry{key: e.Key.Name, retired: e.Mods != nil && e.Mods.Retired.Valid()}
		for _, f := range e.Value.Items {
			if fi, ok := f.(*syntax.FieldItem); ok && fi.Name.Name == codeFieldName {
				c.code = fi.Value.(*syntax.IntLit).Value.Int64()
			}
		}
		out = append(out, c)
	}
	return out
}

// fixtureEntries are the entries of the fixture's eventTypes JSON object, in its key order.
func fixtureEntries(t *testing.T) []codedEntry {
	t.Helper()
	cases, err := golden.Load(codedValuesFixture)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(cases[0].Archive.Files, func(f txtar.File) bool { return f.Name == eventTypesFile })
	if i < 0 {
		t.Fatalf("no %s in %s", eventTypesFile, codedValuesFixture)
	}
	dec := json.NewDecoder(strings.NewReader(string(cases[0].Archive.Files[i].Data)))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	var out []codedEntry
	for dec.More() {
		key, err := dec.Token()
		var entry struct {
			Code    int64 `json:"code"`
			Retired bool  `json:"$retired"`
		}
		if err == nil {
			err = dec.Decode(&entry)
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, codedEntry{key: key.(string), code: entry.Code, retired: entry.Retired})
	}
	return out
}

// codedUnionSrc is a value whose field is a literal union over a ref into a public coded table.
const codedUnionSrc = `package a

/// A tier.
record Tier {
  /// Its code.
  code: UInt8 @stable
}

/// The tiers.
let tiers: stable table Tier = {
  gold { code: 9 }
  silver { code: 3 }
}

/// A pick.
record Pick {
  /// Its tier, or none.
  tier: ref tiers | "none"
}

/// The pick.
let pick: Pick = { tier: "none" }

emit json { out: "out/" }
`

// FINGERPRINT.md §4.3, §4.4 (DECISIONS 619, 621; owed 64 c), through stage E: a literal union over a ref into a public coded table prints its base as ref(@N), walked before its literals, and the table's id block follows with its codes ascending.
func TestFingerprintCodedLiteralUnion(t *testing.T) {
	w := newWorld(t)
	for name, data := range map[string]string{"a/a.canon": codedUnionSrc, "a.tiers.json": `{"gold": {"code": 9}, "silver": {"code": 3}}`, "a.pick.json": `{"tier": "none"}`} { //canon:unordered each file added alone
		w.add(t, name, []byte(data))
	}
	pkgs := w.build(t)
	if got := w.findings(t); !strings.HasPrefix(got, noFindings) {
		t.Fatalf("findings:\n%s", got)
	}
	v := valueOf(pkgs, "a", "pick")
	if v == nil {
		t.Fatal("no value a.pick")
	}
	want := fpLines("canon-fp v2", "root @0", "type @0 record params=0",
		`  field ["tier"] union(ref(@1),"none") opt=0 none=- unit=- enc=-`,
		"type @1 id codes=UInt8", `  member "silver" code=3`, `  member "gold" code=9`)
	if got, err := ir.Fingerprint(&v.Type, nil); err != nil || string(got) != want {
		t.Errorf("%v\n%s\nwant:\n%s", err, got, want)
	}
}
