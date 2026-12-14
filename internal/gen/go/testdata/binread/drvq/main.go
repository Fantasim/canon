// Command drvq opens the file named on its command line through package q's generated reader, for
// the reader tests of internal/gen/go whose projects the tests write (ADR-0028 §7 tests 7, 15, 16,
// 22), and prints "ok" or the refusal; with -alloc it prints the bytes Open allocated, the
// least of three opens since the collector's own work counts too, after opening a valid file of the
// same value once (adjudication R7).
package main

import (
	"fmt"
	"math"
	"os"
	"runtime"

	"example.com/binq/go/q"
)

func main() {
	if len(os.Args) == 4 && os.Args[1] == "-alloc" {
		warm, _ := os.ReadFile(os.Args[2])
		_, _ = q.OpenFew(warm)
		b, _ := os.ReadFile(os.Args[3])
		least, ok := uint64(math.MaxUint64), false
		for range 3 {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			_, err := q.OpenFew(b)
			runtime.ReadMemStats(&after)
			least, ok = min(least, after.TotalAlloc-before.TotalAlloc), err == nil
		}
		fmt.Println(least, ok)
		return
	}
	b, err := os.ReadFile(os.Args[1])
	if err == nil {
		_, err = q.OpenFew(b)
	}
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("ok")
}
