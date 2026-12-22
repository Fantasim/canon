package cruntime_test

import (
	"fmt"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
)

// The stamp names canon_c.h's guard; Identifiers hold its code names; the sets name what a generated parameter may not be called.
func Example() {
	ids := cruntime.Identifiers()
	fmt.Println(len(cruntime.Stamp), strings.Contains(cruntime.Header, "#define CANON_C_V1_"+cruntime.Stamp+"\n"),
		slices.Contains(ids, "canon_c_bits32"), slices.Contains(ids, "stdint"),
		slices.Contains(cruntime.C23Keywords(), "typeof"), slices.Contains(cruntime.Cpp20Keywords(), "co_await"),
		slices.Contains(cruntime.CLibrary(), "errno"))
	// Output: 12 true true false true true true
}

// BinStamp names the binary runtime's guard and every external name of canon_c_bin.c; BinIdentifiers are canon_c_bin.h's names.
func Example_binary() {
	name := "canon_bin_render_" + cruntime.BinStamp
	fmt.Println(len(cruntime.BinStamp), strings.Contains(cruntime.BinHeader, "#define CANON_C_BIN_V1_"+cruntime.BinStamp+"\n"),
		slices.Contains(cruntime.BinIdentifiers(), name), strings.Contains(cruntime.BinSource, "#include \"canon_c_bin.h\"\n"))
	// Output: 12 true true true
}
