// Reads each argument, the path of a file holding a demo.clock ClockDoc, with the generated Go
// types-mode decoder of demo.clock (CODEGEN.md §5.13), and prints one line per argument: the
// first decoder error, or the milliseconds of each Duration field. The Go twin of
// clock_main.cpp (TestSourceDurationParity).
package main

import (
	"fmt"
	"os"

	clock "example.com/parity/clock"
)

func main() {
	for _, path := range os.Args[1:] {
		raw, err := os.ReadFile(path)
		if err != nil {
			os.Exit(100)
		}
		doc, err := clock.DecodeClockDoc(raw)
		if err != nil {
			fmt.Println(err)
			continue
		}
		v := doc.Value()
		fmt.Printf("millis=%d secs=%d mins=%d hours=%d days=%d\n", v.Millis().Milliseconds(), v.Secs().Milliseconds(),
			v.Mins().Milliseconds(), v.Hours().Milliseconds(), v.Days().Milliseconds())
	}
}
