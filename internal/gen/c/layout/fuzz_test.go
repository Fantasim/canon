package clayout_test

import (
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// CODEGEN.md §8a.11 FuzzCLayout (CL-05-CL-10, CL-16): random columns, chosen or forced, read back equal.
func FuzzCLayout(f *testing.F) {
	f.Add([]byte{0})
	f.Add([]byte{200, 1, 2, 3, 4, 0, 1, 2, 3, 4, 0, 1, 2, 3, 4, 0, 1, 2, 3, 4, 9, 9, 9, 9})
	f.Add([]byte{77, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 255, 254, 253})
	forced := forcings()
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		p := synthPackage(data[1:])
		lay, err := clayout.Layout(p)
		if pick := int(data[0]); pick < len(forced) {
			lay, err = clayout.LayoutForced(p, forced[pick].Form, forced[pick].Coding)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range lay.Values {
			if err := sameValue(p, lay, v); err != nil {
				t.Fatalf("%s: %v", v.Name, err)
			}
		}
	})
}
