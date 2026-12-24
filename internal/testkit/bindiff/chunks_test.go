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

// lateSamples are the values whose rows take two chunks, a table, a keyed list and a coded table, with the check BINARY.md §6.2 step 4 makes of each row of the last two and the cases it refuses in the second chunk: the one made for it, and, of a keyed list, the one that changes its last key in the head.
var lateSamples = map[string]struct {
	check string
	names []string
}{
	"vec.cells":   {},
	"vec.squares": {"a key field other than its head's", []string{"keyField.keyFree", "keyField.lateOther"}},
	"vec.marks":   {"a code field other than its head's", []string{"codeField.lateOther"}},
}

// lateChecks are the checks of a chunk past the first, as BINARY.md §6.2 lists them, that chunkCheck tells apart, and the case of each of lateSamples made for it.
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

// The words of a file's head this test reads (BINARY.md §5.2): the chunk directory follows the schema identifier, padded to 8.
const (
	headSizeAt = 16
	rowCountAt = 20
	schemaLen  = 24
	schemaText = 26
	entrySize  = 8
	wordSize   = 4
)

// lateNames are the checks of a chunk each variant but rowEnd has one of.
var lateNames = map[string]string{
	"chunkChecksum": "checksum", "chunkLength": "longer than its rows", "padding": "padding", "rowLength": "a row longer than its value",
	"keyField": "a key field other than its head's", "codeField": "a code field other than its head's",
}

// chunkCheck is the check of lateChecks, or of a row's key or code field, that refuses c, "" for none: one of the second chunk, or, in the first, that of a row's end past it but inside the file.
func chunkCheck(t *testing.T, s sample, c bindiff.Case) string {
	t.Helper()
	_, err := binwire.Verdict(s.p, s.v, c.File, binwire.Reader{Label: s.v.Name + ".cbin", Mode: c.Mode, Held: c.Held})
	var r *binwire.RefusalError
	if !errors.As(err, &r) || r.Variant != "rowEnd" && lateNames[r.Variant] == "" {
		return ""
	}
	word := func(at int) int { return int(binary.LittleEndian.Uint32(c.File[at:])) }
	directory := (schemaText + int(binary.LittleEndian.Uint16(c.File[schemaLen:])) + entrySize - 1) / entrySize * entrySize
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

// BINARY.md §6.2 steps 1 to 4 (ADR-0031 §5.2): of a file of two chunks Hostile damages the second too, one file per check of a chunk, and of a row's key field or code field: each file is refused by the check it is made for, and no other of the set is (lateSamples), so a reader that makes that check of the first chunk alone, and accepts what it refuses of the second, differs from binwire on that file. No such reader is planted here: the files are read by each target's drivers, and binwire's TestPlantedCheck removes a check from every chunk at once.
func TestHostileLateChunks(t *testing.T) {
	all := hostileOf(t)
	for sample, row := range lateSamples {
		s, refused := sampleNamed(t, sample), map[string][]string{}
		for _, c := range all[sample] {
			if check := chunkCheck(t, s, c); check != "" {
				refused[check] = append(refused[check], c.Name)
			}
		}
		want := map[string][]string{row.check: row.names}
		for check, name := range lateChecks {
			want[check] = []string{name}
		}
		for check, names := range want {
			if !slices.Equal(refused[check], names) {
				t.Errorf("%s: the check %q refuses %q, want %q", sample, check, refused[check], names)
			}
		}
	}
}

// ADR-0031 §5.2: a file of one chunk has no later one to damage.
func TestHostileOneChunk(t *testing.T) {
	late := map[string]bool{"lateOther": true}
	for _, name := range lateChecks {
		late[name[strings.Index(name, ".")+1:]] = true
	}
	for name, cases := range hostileOf(t) {
		if _, two := lateSamples[name]; two {
			continue
		}
		for _, c := range cases {
			if op := c.Name[strings.Index(c.Name, ".")+1:]; late[op] {
				t.Errorf("%s has the case %s", name, c.Name)
			}
		}
	}
}
