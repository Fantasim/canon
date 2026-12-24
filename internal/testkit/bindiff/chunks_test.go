package bindiff_test

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// lateChecks are the checks of a chunk past the first, as BINARY.md §6.2 lists them, that chunkCheck tells apart, and the case of vec.cells, whose rows take two chunks, made for each.
var lateChecks = map[string]string{
	"checksum":                    "chunkChecksum.lateStale",
	"too short for its row ends":  "rowEnd.lateShort",
	"a row end decreases":         "rowEnd.lateEndBack",
	"a row end past the file":     "rowEnd.lateEndPast",
	"a row end in the next chunk": "rowEnd.endInNext",
	"longer than its rows":        "chunkLength.lateGrow",
	"padding":                     "padding.latePad",
	"a row longer than its value": "rowLength.lateRowGrow",
}

// The words of a file's head this test reads (BINARY.md §5.2), and the chunk directory of vec.cells, whose schema identifier ends at it.
const (
	headSizeAt = 16
	rowCountAt = 20
	directory  = 48
	entrySize  = 8
	wordSize   = 4
)

// lateNames are the checks of a chunk each variant but rowEnd has one of.
var lateNames = map[string]string{
	"chunkChecksum": "checksum", "chunkLength": "longer than its rows", "padding": "padding", "rowLength": "a row longer than its value",
}

// chunkCheck is the check of lateChecks that refuses c, "" for none: one of the second chunk, or, in the first, that of a row's end past it but inside the file.
func chunkCheck(t *testing.T, s sample, c bindiff.Case) string {
	t.Helper()
	_, err := binwire.Verdict(s.p, s.v, c.File, binwire.Reader{Label: s.v.Name + ".cbin", Mode: c.Mode, Held: c.Held})
	var r *binwire.RefusalError
	if !errors.As(err, &r) || r.Variant != "rowEnd" && lateNames[r.Variant] == "" {
		return ""
	}
	word := func(at int) int { return int(binary.LittleEndian.Uint32(c.File[at:])) }
	at, start, end, rows := int(r.Offset), word(headSizeAt), word(directory), binwire.ChunkRows
	late := at >= end
	if late {
		start, end, rows = end, word(directory+entrySize), word(rowCountAt)-binwire.ChunkRows
	}
	if r.Variant != "rowEnd" {
		return map[bool]string{true: lateNames[r.Variant]}[late]
	}
	switch over := start + wordSize*rows + word(at) - end; {
	case !late && over > 0 && end+over <= len(c.File):
		return "a row end in the next chunk"
	case !late:
		return ""
	case end-start < wordSize*rows:
		return "too short for its row ends"
	case over > 0:
		return "a row end past the file"
	}
	return "a row end decreases"
}

// BINARY.md §6.2 steps 1 to 4 (ADR-0031 §5.2): of a file of two chunks Hostile damages the second too, one file per check of a chunk: a reader that makes one of them of the first chunk alone, and reads all else as binwire does, is caught by the file made for it, and by none when those files are left out.
func TestHostileLateChunks(t *testing.T) {
	s := sampleNamed(t, "vec.cells")
	caught := map[string][]string{} // the cases that catch the reader without a check: it accepts what that check refuses
	for _, c := range hostileOf(t)[s.name] {
		if check := chunkCheck(t, s, c); check != "" && !bindiff.Agree(bindiff.Result{OK: true}, referenceOf(s)(c)) {
			caught[check] = append(caught[check], c.Name)
		}
	}
	for check, name := range lateChecks {
		if !slices.Equal(caught[check], []string{name}) {
			t.Errorf("a reader without the check %q is caught by %q, want %s alone", check, caught[check], name)
		}
	}
}

// ADR-0031 §5.2: a file of one chunk has no later one to damage.
func TestHostileOneChunk(t *testing.T) {
	late := map[string]bool{}
	for _, name := range lateChecks {
		late[name[strings.Index(name, ".")+1:]] = true
	}
	for name, cases := range hostileOf(t) {
		for _, c := range cases {
			if op := c.Name[strings.Index(c.Name, ".")+1:]; name != "vec.cells" && late[op] {
				t.Errorf("%s has the case %s", name, c.Name)
			}
		}
	}
}
