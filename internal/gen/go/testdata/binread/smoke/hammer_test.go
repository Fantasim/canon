package potions

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// hammerReaders is how many goroutines walk the snapshot at once.
const hammerReaders = 16

// dumpPotions writes every row of potions through its public getters.
func dumpPotions(p *Potions) string {
	var b strings.Builder
	for r := range p.All() {
		fmt.Fprintf(&b, "%s %s %d %v %d %v %d\n", r.ID(), r.Name(), r.Heal(), r.Cooldown(), r.Stack(), r.IsStrong(), r.HealFor(1000))
	}
	for i := range p.Len() {
		if f, ok := p.Find(p.At(i).ID()); !ok || f != p.At(i) {
			fmt.Fprintf(&b, "Find(%s) is not At(%d)\n", p.At(i).ID(), i)
		}
	}
	return b.String()
}

// DECISIONS 401, CODEGEN.md §5.9 (ADR-0028 §7 test 5): 16 goroutines read one snapshot with no synchronisation, and each dumps what one alone dumps.
func TestBinHammer(t *testing.T) {
	s, err := LoadPipelineSnapshot("data")
	if err != nil {
		t.Fatal(err)
	}
	want := dumpPotions(s.Potions())
	if strings.Count(want, "\n") != s.Potions().Len() || s.Potions().Len() == 0 {
		t.Fatalf("one goroutine dumps\n%s", want)
	}
	got := make([]string, hammerReaders)
	var wg sync.WaitGroup
	for g := range hammerReaders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[g] = dumpPotions(s.Potions())
		}()
	}
	wg.Wait()
	for g, d := range got {
		if d != want {
			t.Errorf("goroutine %d dumps\n%s\nwant\n%s", g, d, want)
		}
	}
}
