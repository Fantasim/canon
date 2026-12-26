package libfuzz_test

import (
	"fmt"
	"strings"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/libfuzz"
)

func Example() {
	r := libfuzz.Run{Bin: "reader_fuzz", Work: "w", MaxLen: 4096, Jobs: libfuzz.Jobs, Total: 10 * time.Minute}
	fmt.Println(strings.Join(r.Args(), " "))
	// Output: -max_len=4096 -timeout=10 -rss_limit_mb=2048 -jobs=2 -workers=2 -max_total_time=600 -print_final_stats=1 -artifact_prefix=w/ w/corpus w/seeds
}
