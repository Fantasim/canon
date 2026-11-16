package main

import (
	"fmt"
	"strings"
)

// A probe of two captured calls over one receiver: the record, its method and the test block.
func Example() {
	src := string(canonSource(newProbe(defaultSeed, 2, 1)))
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(line, "record") || strings.HasPrefix(line, "test") {
			fmt.Println(strings.TrimSpace(strings.SplitN(line, "{", 2)[0]))
		}
	}
	// Output:
	// record Item
	// test "receiver 0"
}
