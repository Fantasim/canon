package bindiff

import (
	_ "embed"
	"slices"
)

var (
	//go:embed text/never_nv.txt
	neverSource string
	//go:embed text/never_lib.txt
	neverLibSource string
)

// BinwireAlone are the vectors' values no generated reader reads, each with its reason: flow.statuses holds package functions (E8013) and coded.rewards is a plain list (E8015). A tie file from one would be read by binwire alone. Each call returns a map of its own.
func BinwireAlone() map[string]string {
	return map[string]string{"flow.statuses": NoDataEmit, "coded.rewards": notSelected}
}

// NeverSource is the data package nv of records with an optional Never field, which no byte of a file holds, whose presence bit is in the bit area all the same (BINARY.md §4.5): without its emit lines, which each generator's test adds.
func NeverSource() string { return neverSource }

// NeverLibSource is the package nvlib of the record nv's reader reads as another package's, without its emit lines.
func NeverLibSource() string { return neverLibSource }

// NeverFault is one file of NeverFaults: its name, m's bit area set to Area and, when Cut, x's varint left without its last byte; binwire refuses it with Want.
type NeverFault struct {
	Name string
	Area byte
	Cut  bool
	Want string
}

// NeverFile is a NeverFault applied to m's good file, resealed.
type NeverFile struct {
	Fault NeverFault
	File  []byte
}

// NeverFiles are m's files of two faults each (DECISIONS 690), made from its good file: m's row starts after its head and its row end (BINARY.md §5.2), its bit area (a 0, n 1, o 2 and 3, x 4, n2 5; 0x15 as built) first.
func NeverFiles(good []byte) []NeverFile {
	area := u32(good, headSizeAt) + u32Bytes
	out := make([]NeverFile, 0, len(NeverFaults))
	for _, o := range NeverFaults {
		f := slices.Clone(good)
		f[area] = o.Area
		if o.Cut {
			f[area+1] = NeverVarintMore
		}
		out = append(out, NeverFile{o, Reseal(f)})
	}
	return out
}
