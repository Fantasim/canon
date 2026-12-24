package main

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/rng"
)

// The record of the bench table has the 90 fields of Resource's largest.
func Example() {
	fields := fieldsOf(rng.New(seed), rows1x)
	optional := 0
	for _, f := range fields {
		if f.optional {
			optional++
		}
	}
	fmt.Println(len(fields), optional)
	// Output: 90 81
}
