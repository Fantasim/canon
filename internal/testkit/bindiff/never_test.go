package bindiff_test

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// DECISIONS 690: NeverFiles sets m's bit area and, for a cut, x's varint, to each fault's bytes after its head and row end, resealed; a source it hands out has no emit line, which each generator's test adds.
func TestNeverFiles(t *testing.T) {
	good := sampleNamed(t, "vec.misc").file
	area := int(binary.LittleEndian.Uint32(good[16:])) + 4
	files := bindiff.NeverFiles(good)
	if len(files) != len(bindiff.NeverFaults) {
		t.Fatalf("%d files, want %d", len(files), len(bindiff.NeverFaults))
	}
	for _, f := range files {
		if f.File[area] != f.Fault.Area || (f.Fault.Cut && f.File[area+1] != bindiff.NeverVarintMore) {
			t.Errorf("%s: area byte %#x, next %#x", f.Fault.Name, f.File[area], f.File[area+1])
		}
		if ok, framed := crcsHold(f.File); !ok || !framed {
			t.Errorf("%s: checksums not resealed", f.Fault.Name)
		}
	}
	for _, src := range []string{bindiff.NeverSource(), bindiff.NeverLibSource()} {
		if src == "" || strings.Contains(src, "emit ") {
			t.Errorf("a never source is empty or holds an emit line: %.40q", src)
		}
	}
}
