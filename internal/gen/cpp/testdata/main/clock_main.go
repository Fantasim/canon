// Reads each argument, the path of a file holding a demo.clock ClockDoc, with the generated Go
// types-mode decoder of demo.clock (CODEGEN.md §5.13), and prints one line per argument: the
// first decoder error, or the milliseconds of each Duration field. The Go twin of
// clock_main.cpp (TestSourceDurationParity).
package main

import (
	"fmt"
	"os"
	"strconv"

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
		maybe := "none"
		if d, ok := v.Maybe(); ok {
			maybe = strconv.FormatInt(d.Milliseconds(), 10)
		}
		after := int64(-1)
		if w, ok := v.Event().AsWait(); ok {
			after = w.After().Milliseconds()
		}
		fmt.Printf("millis=%d secs=%d mins=%d hours=%d days=%d waits=%d maybe=%s legacy=%d after=%d\n", v.Millis().Milliseconds(), v.Secs().Milliseconds(),
			v.Mins().Milliseconds(), v.Hours().Milliseconds(), v.Days().Milliseconds(), v.Waits().At(0).Milliseconds(), maybe,
			v.LegacyDelay().Milliseconds(), after)
	}
}
