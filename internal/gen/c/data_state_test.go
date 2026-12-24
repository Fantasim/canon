package cgen_test

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// The packages whose recursive types have more classes, or more places to go on from below one, than 12 bits number: rings of records, each holding the next, and links, a record of linkCount fields of its own type, held by a ring of linkRing more. stateLines cuts links into so many functions that a level's state passes 32 bits.
const (
	ringName, linksName   = "ring", "links"
	linkCount, linkRing   = 4100, 70
	linkNumbers           = 4
	stateLines, ringBelow = 1, 300
	place12, stateWord    = 12, 32
)

var ringSizes = []int{4095, 4096, 4200}

// ringPackage is a ring of n records, each with a number after the next one, and a row starting ringBelow before the last by name, so that its levels go through the first again.
func ringPackage(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "record C%04d {\n  next: C%04d?\n  n: Int(0..=9)\n}\n\n", i, (i+1)%n)
	}
	value := "{ n: 1 }"
	for range ringBelow + 2 {
		value = "{ next: " + value + ", n: 2 }"
	}
	return b.String() + fmt.Sprintf("let row: C%04d = %s\n", n-ringBelow, value)
}

// linksPackage is a record of linkCount fields of its own type and a number after them, in a cycle of linkRing records more; its row holds one in the first and the last.
func linksPackage() string {
	var b strings.Builder
	for i := range linkRing {
		fmt.Fprintf(&b, "record C%04d {\n  next: C%04d?\n}\n\n", i, i+1)
	}
	fmt.Fprintf(&b, "record C%04d {\n", linkRing)
	for i := range linkCount {
		fmt.Fprintf(&b, "  f%04d: C%04d?\n", i, linkRing)
	}
	fmt.Fprintf(&b, "  ring: C0000?\n  n: Int(0..=9)\n}\n\n")
	return b.String() + fmt.Sprintf("let row: C%04d = { f0000: { n: 1 }, f%04d: { f%04d: { n: 2 }, n: 3 }, n: 4 }\n", linkRing, linkCount-1, linkCount-1)
}

var statesBuilt memo.Memo[*dataBuild]

// statesProject is their build, made once per run; a ring has no emit c, which the test gives it: canon build looks for unwritable cycles in a time that grows with the square of the classes.
func statesProject(t *testing.T) *dataBuild {
	t.Helper()
	return statesBuilt.Get(t, "the build of the types of many levels' states", func() *dataBuild {
		dir := t.TempDir()
		files := map[string][]byte{"project.canon": []byte(fmt.Sprintf(oneProject, "states")), "links/links.canon": []byte(emitting(linksName, linksPackage()))}
		for _, n := range ringSizes {
			name := ringName + strconv.Itoa(n)
			_, emits, _ := strings.Cut(emitting(name, ""), "emit c ")
			_, bin, _ := strings.Cut(emits, "\n")
			files[name+"/"+name+".canon"] = []byte(strings.Replace(emitting(name, ringPackage(n)), "emit c "+emits, bin, 1))
		}
		writeInto(t, dir, files)
		return built(t, dir)
	})
}

// The parts of a source its states are in: the shift of a cycle's loop and its arms, the states written and given, and the places a function goes on from.
var (
	statesLoop  = regexp.MustCompile(`(?s)switch \(w\[0\] >> (\d+)\) \{\n(.*?)        default: return false;`)
	statesArm   = regexp.MustCompile(`case (0x[0-9a-f]+)u:`)
	statesNamed = regexp.MustCompile(`(?:w\[0\] = |return )(0x[0-9a-f]+)u;`)
	statesPlace = regexp.MustCompile(`w\[0\] & (0x[0-9a-f]+)u\)`)
)

// number is the number a C constant writes, of at most 32 bits.
func number(t *testing.T, text string) uint64 {
	t.Helper()
	n, err := strconv.ParseUint(text, 0, stateWord)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// CODEGEN.md §8a.12 CBR-07, DECISIONS 784 (3): a level's state holds its class, its function and the place it goes on from in as many bits as its cycle needs, of 12 bits a place at least: at 4,095, 4,096 and 4,200 classes and at 4,100 places every state of the source fits 32 bits and names one function of its loop, no two the same.
func TestCBinStatesFit(t *testing.T) {
	t.Parallel()
	b := statesProject(t)
	emit := cEmit(b.pkg(t, linksName))
	names := []string{linksName}
	for _, n := range ringSizes {
		names = append(names, ringName+strconv.Itoa(n))
	}
	each.Row(t, names, func(name string) string { return name }, func(t *testing.T, _ int, name string) {
		files, err := cgen.Generate(b.pkg(t, name), emit)
		if err != nil {
			t.Fatal(err)
		}
		src := string(files[len(files)-1].Content)
		arms, shift := map[uint64]bool{}, uint64(0)
		for _, loop := range statesLoop.FindAllStringSubmatch(src, -1) {
			shift = number(t, loop[1])
			met := map[uint64]bool{}
			for _, arm := range statesArm.FindAllStringSubmatch(loop[2], -1) {
				a := number(t, arm[1])
				if met[a] {
					t.Errorf("%s: a loop has two functions of state %#x", name, a)
				}
				met[a], arms[a] = true, true
			}
		}
		for _, m := range statesPlace.FindAllStringSubmatch(src, -1) {
			if got := number(t, m[1]); got != 1<<shift-1 {
				t.Fatalf("%s: a place is told by %#x, its state's class by >> %d", name, got, shift)
			}
		}
		states := statesNamed.FindAllStringSubmatch(src, -1)
		for _, m := range states {
			if s := number(t, m[1]); !arms[s>>shift] {
				t.Fatalf("%s: state %#x names no function", name, s)
			}
		}
		t.Logf("%s: %d functions, %d states, a place in %d bits", name, len(arms), len(states), shift)
		if want := uint64(place12); name != linksName && shift != want || name == linksName && shift != want+1 {
			t.Errorf("%s: a place takes %d bits", name, shift)
		}
	})
}

// DECISIONS 784 (3): the bits of each part of a state at the edges of what 32 hold, and past them an error that names the type and what takes the bits.
func TestCBinStateBits(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ classes, parts, places, place, class int }{
		{1, 1, 0, 12, 20}, {4095, 256, 4095, 12, 20}, {4096, 1, 1, 12, 12}, {4096, 256, 1, 0, 0}, {4096, 128, 1, 12, 19},
		{4200, 2, 1, 12, 13}, {1, 1, 4096, 13, 21}, {1, 257, 1, 12, 21}, {1<<20 - 1, 1, 4095, 12, 12}, {1 << 20, 1, 1, 0, 0},
		{2047, 256, 4096, 13, 21}, {2048, 256, 4096, 0, 0}, {2048, 1, 4096, 13, 13},
	} {
		place, class, err := cgen.StateBits(c.classes, c.parts, c.places)
		switch {
		case c.place == 0:
			if !errors.Is(err, cgen.ErrDataLevelState) || !strings.Contains(err.Error(), cgen.StateType) {
				t.Errorf("%+v: error %v, want one of %q", c, err, cgen.StateType)
			}
		case err != nil || place != c.place || class != c.class:
			t.Errorf("%+v: a place in %d bits, a class above %d: %v", c, place, class, err)
		}
	}
}

// DECISIONS 784 (3): a type whose states pass 32 bits stops the generation with an error naming it: links, of 71 classes and 4,101 places, one function a field.
func TestCBinStatePast(t *testing.T) {
	t.Parallel()
	p := statesProject(t).pkg(t, linksName)
	_, err := cgen.GenerateCut(p, cEmit(p), stateLines)
	if !errors.Is(err, cgen.ErrDataLevelState) || !strings.Contains(err.Error(), "links.C") {
		t.Errorf("error %v, want %v of a class of links", err, cgen.ErrDataLevelState)
	}
	t.Log(err)
}

// DECISIONS 784 (3), CODEGEN.md §8a.12 CBR-07: the row of the record of 4,100 places is read as binwire reads it, through the last place, and refused as it refuses it at every number.
func TestCBinStatesRead(t *testing.T) {
	t.Parallel()
	b := statesProject(t)
	files, sources := b.driver(t, []string{linksName})
	prog := cProgram{t.TempDir(), []string{"-O0"}, files, sources}.linked(t) // sanitized, it compiles for half a minute
	good := b.good(t, linksName)
	asks := append(good, outsides(t, good[0])...)
	refused := map[string]int{}
	for _, r := range b.judged(t, prog, asks) {
		refused[variantOf(r)]++
	}
	if refused[""] != 1 || refused["value"] != linkNumbers {
		t.Errorf("refused %v, want none of the good file and each of its %d numbers", refused, linkNumbers)
	}
}
