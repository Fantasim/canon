package main

import (
	"fmt"
	"os"
	"strings"
)

// run prints each name and value NUL-delimited; the example shows the NULs as |.
func Example() {
	var out strings.Builder
	code := run([]string{"testdata/sample.env"}, &out, os.Stderr)
	fmt.Println(code, strings.ReplaceAll(out.String(), "\x00", "|"))
	// Output: 0 HOST|db.example|URL|postgres://u:p@db.example/x?a=b|EMPTY||
}
