package all

import (
	"os"
	"sync"
	"testing"

	"example.com/data/go/lib"
)

// BINARY.md §5.5, CODEGEN.md §5.9: Find of a @codes key searches by the member's ordinal, finds every row by any number of goroutines at once, and finds none for a value no member holds.
func TestFindByCodedKey(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("../../bin/all/" + name + ".cbin")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	elems, err := OpenElems(read("elems"))
	if err != nil {
		t.Fatal(err)
	}
	grades, err := OpenGrades(read("grades"))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for e := range elems.All() {
				if got, ok := elems.Find(e.E()); !ok || got != e {
					t.Errorf("Find(%s) is not its row", e.E())
				}
			}
			for g := range grades.All() {
				if got, ok := grades.Find(g.G()); !ok || got != g {
					t.Errorf("Find(%s) is not its row", g.G())
				}
			}
		}()
	}
	wg.Wait()
	if _, ok := elems.Find(Element(999)); ok {
		t.Error("Find of no Element found a row")
	}
	if _, ok := elems.Find(ElementWind); ok {
		t.Error("Find of a member with no row found one")
	}
	if _, ok := grades.Find(lib.Grade(200)); ok {
		t.Error("Find of no Grade found a row")
	}
}
