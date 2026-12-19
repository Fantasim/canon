package shgen_test

import (
	"fmt"
	"strings"

	shgen "github.com/fantasim/canonlang/internal/gen/sh"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// A bash file: a number bare, a string single-quoted, its quote closed, escaped and reopened (SH-19).
func Example() {
	e := &ir.Emit{Target: ir.TargetBash, Out: "app.sh", Dir: "app", FileName: "app.sh"}
	p := &ir.Package{Name: "app", Dir: "app", Emits: []*ir.Emit{e}, Values: []*ir.Value{
		{Name: "port", Type: ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}, V: &value.Int{V: 8080, T: types.IntType}},
		{Name: "motd", Type: ir.TypeRef{Kind: types.String}, V: &value.Str{V: "it's up", T: types.StringType}},
	}}
	var gen ir.Generator = shgen.Generate
	files, err := gen(p, e)
	fmt.Println(files[0].Path, err, strings.Split(string(files[0].Content), "\n")[1:4])
	// Output: app.sh <nil> [# shellcheck shell=bash disable=all PORT=8080 MOTD='it'\''s up']
}
