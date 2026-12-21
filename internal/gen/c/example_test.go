package cgen_test

import (
	"fmt"
	"strings"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// A types-mode emit c of a package holding one constant: the runtime copy, the header with the constant's macro, and the data file.
func Example() {
	stack := &ir.Const{Name: "MAX_STACK", Type: ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}, V: &value.Int{V: 99, T: types.IntType}}
	p := &ir.Package{Name: "shop", Dir: "shop", Consts: []*ir.Const{stack}}
	files, err := cgen.Generate(p, &ir.Emit{Target: ir.TargetC, Mode: ir.ModeTypes, CPrefix: "shop", Dir: "out"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(files), "files")
	for _, line := range strings.Split(string(files[1].Content), "\n") {
		if strings.HasPrefix(line, "#define shop_") {
			fmt.Println(line)
		}
	}
	// Output:
	// 3 files
	// #define shop_MAX_STACK INT64_C(99)
}
