// Package bincases runs the refusal cases a test of internal/gen/go computed: each case is a file
// the generated reader opens and the text binwire's verdict says it refuses with.
package bincases

import (
	"encoding/json"
	"os"
	"testing"
)

// Case is one refusal: the reader Value opens the file or directory at Path, and its error must read Want
// ("ok" for none).
type Case struct {
	Name, Path, Value, Want string
}

// Run reads the cases of the JSON file at path and checks each against its loader.
func Run(t *testing.T, path string, loaders map[string]func(path string) error) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []Case
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatalf("%s holds no case", path)
	}
	for _, c := range cases {
		load, ok := loaders[c.Value]
		if !ok {
			t.Errorf("%s: no loader for %s", c.Name, c.Value)
			continue
		}
		got := "ok"
		if err := load(c.Path); err != nil {
			got = err.Error()
		}
		if got != c.Want {
			t.Errorf("%s: got\n%s\nwant\n%s", c.Name, got, c.Want)
		}
	}
}
