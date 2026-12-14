// Package smoke is copied beside a temporary copy of examples/pipeline/expected/go by `make
// goldens-vet` (DECISIONS 201): it never lives in expected/, which holds only compiler output
// (M2 acceptance 3, IMPLEMENTATION-PLAN.md §6 M2). data/potions.cbin is copied there too, from
// the golden itself (Makefile's goldens-vet), so this package keeps no hand copy of it. The stale
// file is made in-test from that copy: its schema bytes rewritten, its head checksum resealed
// (ADR-0028 test 18, BINARY.md §5.2, §6.1 step 6), so no binary fixture is typed by hand.
package smoke

import (
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/potions"
)

// The potions.cbin file name and the head's layout the in-test rewrite uses (BINARY.md §5.2): the
// head size at byte 16, the schema's length at byte 24 and its text at byte 26; the head checksum
// is the CRC-32C of the bytes before the head's last eight, stored there.
const (
	cbinName     = "potions.cbin"
	headSizeAt   = 16
	schemaLenAt  = 24
	schemaTextAt = 26
	headTailLen  = 8
	filePerm     = 0o600
)

// staleSchema is a fingerprint that never matches the real potions.cbin's (CPP-06's Go side).
const staleSchema = "pipeline.Potion@00000000"

// writeStale writes into a new directory a copy of data/potions.cbin whose schema identifier
// is staleSchema and whose head checksum is resealed, and returns the directory.
func writeStale(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("data", cbinName))
	if err != nil {
		t.Fatal(err)
	}
	l := int(binary.LittleEndian.Uint16(b[schemaLenAt:]))
	if l != len(staleSchema) {
		t.Fatalf("schema of %d bytes, want %d", l, len(staleSchema))
	}
	copy(b[schemaTextAt:], staleSchema)
	tail := int(binary.LittleEndian.Uint32(b[headSizeAt:])) - headTailLen
	binary.LittleEndian.PutUint32(b[tail:], crc32.Checksum(b[:tail], crc32.MakeTable(crc32.Castagnoli)))
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, cbinName), b, filePerm); err != nil {
		t.Fatal(err)
	}
	return dir
}

// callGetters calls every exported, no-argument method of v: the generated code's own
// convention for a getter (CODEGEN.md), so a decode gap or a nil slice panics here.
func callGetters(t *testing.T, v any) {
	t.Helper()
	if v == nil {
		return
	}
	rv := reflect.ValueOf(v)
	rt := rv.Type()
	for i := range rt.NumMethod() {
		m := rt.Method(i)
		if m.Type.NumIn() != 1 || m.Type.NumOut() == 0 {
			continue
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s.%s panicked: %v", rt, m.Name, r)
				}
			}()
			rv.Method(i).Call(nil)
		}()
	}
}

// TestSmoke loads potions.cbin through the generated data-mode loader (LoadPipelineSnapshot,
// then Store.Reload) and reads every value through its generated getters (M2 acceptance 3).
func TestSmoke(t *testing.T) {
	snap, err := potions.LoadPipelineSnapshot("data")
	if err != nil {
		t.Fatal(err)
	}
	callGetters(t, snap)
	rows := snap.Potions()
	if rows.Len() == 0 {
		t.Fatal("no potions loaded")
	}
	for row := range rows.All() {
		callGetters(t, row)
	}
	if err := potions.Store.Reload("data"); err != nil {
		t.Fatal(err)
	}
	callGetters(t, potions.Store.Current())
	if _, ok := rows.Find("II_POT_NONE"); ok {
		t.Error("Find(II_POT_NONE) found an absent key")
	}
}

// TestStale proves a schema mismatch is refused naming both fingerprints, the current snapshot
// stays after a failed Reload, and a missing file also fails without changing it (CPP-06's Go
// side, M2 acceptance 5).
func TestStale(t *testing.T) {
	if err := potions.Store.Reload("data"); err != nil {
		t.Fatal(err)
	}
	snap := potions.Store.Current()
	if snap == nil {
		t.Fatal("no snapshot after Reload(data)")
	}
	err := potions.Store.Reload(writeStale(t))
	if err == nil {
		t.Fatal("Reload(stale) succeeded, want a schema refusal")
	}
	if !strings.Contains(err.Error(), staleSchema) || !strings.Contains(err.Error(), potions.PotionsSchema) {
		t.Errorf("Reload(stale) error %q: want both fingerprints", err)
	}
	if potions.Store.Current() != snap {
		t.Error("the snapshot changed after a failed stale Reload")
	}
	if err := potions.Store.Reload("missing"); err == nil {
		t.Fatal("Reload(missing) succeeded, want an error")
	}
	if potions.Store.Current() != snap {
		t.Error("the snapshot changed after a failed Reload(missing)")
	}
}
