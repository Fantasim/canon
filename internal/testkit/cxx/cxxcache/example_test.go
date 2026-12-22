package cxxcache_test

import (
	"fmt"
	"os/exec"

	"github.com/fantasim/canonlang/internal/testkit/cxx/cxxcache"
)

// Example shows a command the package cannot key: it runs, and nothing is kept.
func Example() {
	out, err := cxxcache.Run("/nonexistent", exec.Command("not-a-compiler"), func(*exec.Cmd) ([]byte, error) {
		return []byte("ran"), nil
	})
	fmt.Println(string(out), err)
	// Output: ran <nil>
}
