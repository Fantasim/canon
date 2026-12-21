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
