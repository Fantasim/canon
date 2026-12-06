package cppruntime_test

import (
	"fmt"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
)

// canon_runtime_bin.h opens with its marker and names its inline namespace by the stamp.
func ExampleBin() {
	first, _, _ := strings.Cut(cppruntime.Bin, "\n")
	named := strings.Contains(cppruntime.Bin, "inline namespace rt_v1_"+cppruntime.Stamp+" {")
	fmt.Println(strings.HasSuffix(first, "(binary). DO NOT EDIT."), named)
	// Output: true true
}
