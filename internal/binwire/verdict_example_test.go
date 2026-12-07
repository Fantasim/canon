package binwire_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// An Int past 2^53 is read by a strict reader, whose verdict is its dump, and refused by a TypeScript reader, which holds it as a number (BINARY.md §6.3).
func ExampleVerdict() {
	p := &ir.Package{Name: "demo"}
	v := &ir.Value{Name: "seed", Schema: "demo.Seed@00000000", Type: ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true},
		V: &value.Int{V: 1 << 60, T: types.IntType}}
	file, err := binwire.Encode(&binwire.Input{Pkg: p, Value: v})
	if err != nil {
		fmt.Println(err)
		return
	}
	dump, err := binwire.Verdict(p, v, file, binwire.Reader{Label: "seed.cbin"})
	fmt.Printf("%q %v\n", dump, err)
	_, err = binwire.Verdict(p, v, file, binwire.Reader{Label: "seed.cbin", Mode: binwire.TypeScript})
	fmt.Println(err)
	// Output:
	// "1152921504606846976\n" <nil>
	// seed.cbin: byte 68: seed: integer outside the TypeScript safe range; narrow its range to ±(2^53 - 1) or mark it @ts(bigint), then rebuild the data and the reader
}
