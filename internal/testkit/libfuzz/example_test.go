package libfuzz_test

import (
	"fmt"
	"path/filepath"

	"github.com/fantasim/canonlang/internal/testkit/libfuzz"
)

func Example() {
	r := libfuzz.Run{Work: "work"}
	fmt.Println(filepath.ToSlash(r.Seeds()), filepath.ToSlash(r.Corpus()), libfuzz.Jobs)
	// Output: work/seeds work/corpus 2
}
