package bingen_test

import (
	"fmt"

	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	"github.com/fantasim/canonlang/internal/ir"
)

// Directory mode: one `<value>.cbin` per public value.
func ExampleGenerate() {
	p := &ir.Package{Name: pkgName, Values: []*ir.Value{intValue("limit", 9)}}
	var gen ir.Generator = bingen.Generate
	files, err := gen(p, binEmit())
	fmt.Println(files[0].Path, len(files[0].Content), err)
	// Output: limit.cbin 72 <nil>
}
