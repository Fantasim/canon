// Package smoke is copied beside a temporary copy of examples/features/binary's golden Go module
// (expected/binary/out/go) by `make goldens-vet` (DECISIONS 201, ADR-0028 §10.2, test 19): it never
// lives in expected/, which holds only compiler output. The .cbin goldens are copied into data/
// from the golden itself, so no hand copy of them exists; no file is typed or mutated here.
//
// It checks what a field-by-field dump cannot (BINARY.md §6.3, CODEGEN.md §5.9, ADR-0028 §7): that
// Find(k) returns the pointer At(i) returns, across calls and after other rows are read (finding
// 401); that Get(id) and FindBy<Code> reach every member of the coded table; and that Open keeps
// no byte of the buffer it was given. The hostile set's texts are §9's TestBinaryVerdicts'.
package smoke

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/features/binary/out/go/bindata"
	"example.com/features/binary/out/go/ids"
)

const (
	dataDir   = "data"
	overwrite = 0xFF
	maxDepth  = 64
	cbinExt   = ".cbin"
)

// opener is the generated reader of one value, over the bytes of its file.
type opener struct {
	name string
	open func(b []byte) (any, error)
	// seen is text the walk of the value must contain: proof that the getters reached its data.
	seen string
}

// openers is every value of the package that has a generated Go reader: the six public lets of
// features.binary (a keyed list, a table, a record).
var openers = []opener{
	{"big", func(b []byte) (any, error) { return bindata.OpenBig(b) }, "row 0000000000000000000000000000000000000783"},
	{"capped", func(b []byte) (any, error) { return bindata.OpenCapped(b) }, "three"},
	{"items", func(b []byte) (any, error) { return bindata.OpenItems(b) }, "Teaches the founders' rules"},
	{"levels", func(b []byte) (any, error) { return bindata.OpenLevels(b) }, "middle"},
	{"scalars", func(b []byte) (any, error) { return bindata.OpenScalars(b) }, "9007199254740993"},
	{"tree", func(b []byte) (any, error) { return bindata.OpenTree(b) }, "a2"},
}

// readData is the bytes of data/<name>.cbin.
func readData(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dataDir, name+cbinExt))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// walk writes into out every getter of v, recursively, in a fixed order: the exported methods of a
// generated type without parameters, a list's, keyed list's and map's elements, a scalar's value.
// A pointer already walked is written as a back reference, so a ref cycle ends.
func walk(out *strings.Builder, v reflect.Value, seen map[uintptr]bool, depth int) {
	if depth > maxDepth || !v.IsValid() {
		out.WriteString("<end>")
		return
	}
	if s, ok := v.Interface().(fmt.Stringer); ok && v.Kind() != reflect.Ptr {
		out.WriteString(s.String())
		return
	}
	switch v.Kind() {
	case reflect.Ptr:
		walkPointer(out, v, seen, depth)
	case reflect.Struct:
		walkStruct(out, v, seen, depth)
	default:
		fmt.Fprintf(out, "%v", v.Interface())
	}
}

// walkPointer walks a non-nil pointer once.
func walkPointer(out *strings.Builder, v reflect.Value, seen map[uintptr]bool, depth int) {
	if v.IsNil() {
		out.WriteString("nil")
		return
	}
	if v.Elem().Kind() != reflect.Struct {
		walk(out, v.Elem(), seen, depth+1)
		return
	}
	if seen[v.Pointer()] {
		out.WriteString("@back")
		return
	}
	seen[v.Pointer()] = true
	if isSequence(v) {
		walkSequence(out, v, seen, depth)
		return
	}
	walkGetters(out, v, seen, depth)
}

// walkStruct walks a struct value: a sequence, or its getters.
func walkStruct(out *strings.Builder, v reflect.Value, seen map[uintptr]bool, depth int) {
	if m := v.MethodByName("All"); m.IsValid() && v.MethodByName("Get").IsValid() && !v.MethodByName("At").IsValid() {
		walkMap(out, v, seen, depth)
		return
	}
	if isSequence(v) {
		walkSequence(out, v, seen, depth)
		return
	}
	walkGetters(out, v, seen, depth)
}

// isSequence is whether v has Len() and At(i): the generated list and table containers.
func isSequence(v reflect.Value) bool {
	return v.MethodByName("Len").IsValid() && v.MethodByName("At").IsValid()
}

// walkSequence walks every element of a list or table by position.
func walkSequence(out *strings.Builder, v reflect.Value, seen map[uintptr]bool, depth int) {
	n := int(v.MethodByName("Len").Call(nil)[0].Int())
	at := v.MethodByName("At")
	fmt.Fprintf(out, "[%d", n)
	for i := range n {
		out.WriteString(" ")
		walk(out, at.Call([]reflect.Value{reflect.ValueOf(i)})[0], seen, depth+1)
	}
	out.WriteString("]")
}

// walkMap walks every key and value of a map in its stored order.
func walkMap(out *strings.Builder, v reflect.Value, seen map[uintptr]bool, depth int) {
	seq := v.MethodByName("All").Call(nil)[0]
	yield := reflect.MakeFunc(seq.Type().In(0), func(args []reflect.Value) []reflect.Value {
		out.WriteString(" ")
		walk(out, args[0], seen, depth+1)
		out.WriteString(":")
		walk(out, args[1], seen, depth+1)
		return []reflect.Value{reflect.ValueOf(true)}
	})
	out.WriteString("{")
	seq.Call([]reflect.Value{yield})
	out.WriteString("}")
}

// walkGetters calls every exported method of v that takes nothing and returns something.
func walkGetters(out *strings.Builder, v reflect.Value, seen map[uintptr]bool, depth int) {
	t := v.Type()
	out.WriteString("{")
	for i := range t.NumMethod() {
		m := v.Method(i)
		if m.Type().NumIn() != 0 || m.Type().NumOut() == 0 || isIterator(m.Type()) {
			continue
		}
		fmt.Fprintf(out, " %s=", t.Method(i).Name)
		for _, r := range m.Call(nil) {
			walk(out, r, seen, depth+1)
			out.WriteString(",")
		}
	}
	out.WriteString("}")
}

// isIterator is whether a method returns an iter.Seq: a function value, which has no dump.
func isIterator(t reflect.Type) bool {
	return t.NumOut() == 1 && t.Out(0).Kind() == reflect.Func
}

// dump is the text of every getter of v, from a fresh walk.
func dump(v any) string {
	var b strings.Builder
	walk(&b, reflect.ValueOf(v), map[uintptr]bool{}, 0)
	return b.String()
}

// TestEveryValueOpens opens every golden and walks every getter of every row (BINARY.md §6.3): a
// getter that panics, or a nil where a row is, fails here.
func TestEveryValueOpens(t *testing.T) {
	for _, o := range openers {
		t.Run(o.name, func(t *testing.T) {
			v, err := o.open(readData(t, o.name))
			if err != nil {
				t.Fatal(err)
			}
			if d := dump(v); !strings.Contains(d, o.seen) {
				t.Errorf("the walk does not reach %q: %.200s", o.seen, d)
			}
		})
	}
}

// keyedRows is the part of a generated table or keyed list this test reads.
type keyedRows[K comparable, R any] interface {
	Len() int
	At(i int) *R
	Find(key K) (*R, bool)
}

// checkFindIsAt: Find(key of row i) returns the pointer At(i) returns, again on a second call and
// after every other row's getters were read (CODEGEN.md §5.9, finding 401).
func checkFindIsAt[K comparable, R any](t *testing.T, tb keyedRows[K, R], key func(*R) K) {
	t.Helper()
	if tb.Len() == 0 {
		t.Fatal("no rows")
	}
	first := make([]*R, tb.Len())
	for i := range first {
		row := tb.At(i)
		got, ok := tb.Find(key(row))
		if !ok || got != row {
			t.Fatalf("Find(key of row %d) = %p, %v; At(%d) = %p", i, got, ok, i, row)
		}
		first[i] = got
	}
	for i := range first {
		dump(tb.At((i + 1) % tb.Len()))
		if again, _ := tb.Find(key(first[i])); again != first[i] || tb.At(i) != first[i] {
			t.Fatalf("row %d moved after other rows were read", i)
		}
	}
}

// TestFindIsAt is checkFindIsAt over the four keyed collections: `big` (four chunks), `items`
// (String keys, a retired entry), `levels` (Int keys, a negative one) and `capped`.
func TestFindIsAt(t *testing.T) {
	big, err := bindata.OpenBig(readData(t, "big"))
	if err != nil {
		t.Fatal(err)
	}
	checkFindIsAt(t, big, (*bindata.Row).N)
	items, err := bindata.OpenItems(readData(t, "items"))
	if err != nil {
		t.Fatal(err)
	}
	checkFindIsAt(t, items, func(r *bindata.Item) string { return string(r.ID()) })
	levels, err := bindata.OpenLevels(readData(t, "levels"))
	if err != nil {
		t.Fatal(err)
	}
	checkFindIsAt(t, levels, (*bindata.Level).N)
	capped, err := bindata.OpenCapped(readData(t, "capped"))
	if err != nil {
		t.Fatal(err)
	}
	checkFindIsAt(t, capped, (*bindata.Cap).K)
	if _, ok := big.Find(int64(big.Len())); ok {
		t.Error("Find found a key no row holds")
	}
}

// wantRows is `big`'s row count: 3 × binwire.ChunkRows + 17.
const wantRows = 3*chunkRows + 17

// TestBigRows pins `big`: 3 × binwire.ChunkRows + 17 rows in four chunks (ADR-0028 §10.2).
func TestBigRows(t *testing.T) {
	big, err := bindata.OpenBig(readData(t, "big"))
	if err != nil {
		t.Fatal(err)
	}
	if big.Len() != wantRows {
		t.Fatalf("big has %d rows, want %d", big.Len(), wantRows)
	}
	last := big.At(wantRows - 1)
	if last.N() != wantRows-1 {
		t.Errorf("last row key %d, want %d", last.N(), wantRows-1)
	}
}

// TestGetAndFindBy: Get(id) for every member of the coded table returns its row, FindByCode(code)
// the same pointer, and a code no member holds finds none (CODEGEN.md §5.6, BINARY.md §5.5).
func TestGetAndFindBy(t *testing.T) {
	badges := ids.GetBadges()
	count := 0
	for id := range ids.BadgeIDMembers() {
		count++
		row := badges.Get(id)
		if row.ID() != id || row.Code() != id.Code() {
			t.Errorf("Get(%v) = %v with code %d", id, row.ID(), row.Code())
		}
		byCode, ok := badges.FindByCode(id.Code())
		if !ok || byCode != row {
			t.Errorf("FindByCode(%d) = %p, %v; Get(%v) = %p", id.Code(), byCode, ok, id, row)
		}
		back, ok := ids.BadgeIDFromCode(id.Code())
		if !ok || back != id {
			t.Errorf("BadgeIDFromCode(%d) = %v, %v", id.Code(), back, ok)
		}
	}
	if count != ids.BadgeIDCount || badges.Len() != count {
		t.Errorf("%d members, BadgeIDCount %d, %d rows", count, ids.BadgeIDCount, badges.Len())
	}
	for _, code := range []uint16{0, 4, 6, 8, 65534} {
		if row, ok := badges.FindByCode(code); ok {
			t.Errorf("FindByCode(%d) found %v, no member holds it", code, row.ID())
		}
	}
	retired, ok := ids.ParseBadgeID("legacy")
	if !ok || !retired.Retired() || retired.Code() != 3 {
		t.Errorf("legacy: %v, %v, code %d", retired, ok, retired.Code())
	}
}

// TestItemBadgeIsCoded: the data file's coded ref reaches the same row Get(id) does (BINARY.md §4.9).
func TestItemBadgeIsCoded(t *testing.T) {
	items, err := bindata.OpenItems(readData(t, "items"))
	if err != nil {
		t.Fatal(err)
	}
	sword, ok := items.Find("sword")
	if !ok {
		t.Fatal("no sword")
	}
	if got := sword.BadgeID().Code(); got != 7 {
		t.Errorf("sword's badge has code %d, want 7 (champion)", got)
	}
	if lost, ok := items.Find("lost"); !ok || !lost.Retired() {
		t.Errorf("lost: %v, %v, want a retired entry", lost, ok)
	}
}

// TestOpenKeepsNoByte: after Open the buffer is overwritten with 0xFF and a full walk gives what it
// gave before (CODEGEN.md §5.9, ADR-0028 test 19): no string, list or key aliases the bytes.
func TestOpenKeepsNoByte(t *testing.T) {
	for _, o := range openers {
		t.Run(o.name, func(t *testing.T) {
			b := readData(t, o.name)
			v, err := o.open(b)
			if err != nil {
				t.Fatal(err)
			}
			want := dump(v)
			for i := range b {
				b[i] = overwrite
			}
			if got := dump(v); got != want {
				t.Errorf("the walk changed after the buffer was overwritten:\nbefore %.200s\nafter  %.200s", want, got)
			}
		})
	}
}

// TestLoadIsOpen: Load reads the same file Open does and gives the same walk.
func TestLoadIsOpen(t *testing.T) {
	items, err := bindata.LoadItems(filepath.Join(dataDir, "items"+cbinExt))
	if err != nil {
		t.Fatal(err)
	}
	opened, err := bindata.OpenItems(readData(t, "items"))
	if err != nil {
		t.Fatal(err)
	}
	if dump(items) != dump(opened) {
		t.Error("LoadItems and OpenItems differ")
	}
}

// files is every regular file under dir, in lexical order: the seeds of FuzzOpenBinary.
func files(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}
