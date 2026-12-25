//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
)

// The lines of the bench table's generated reader that the plants of its Read follow, and the fill a Read runs once.
var (
	itemsRead = regexp.MustCompile(`(?m)^void \S+_d_Items_Read_L[0-9a-f]+\(.*\{\n`)
	itemsFill = regexp.MustCompile(`(?m)^    \S+_fill_\S+\(v->b_, &p, out, end\);\n`)
)

// spinningRead is body with a Read that spins before it reads.
func spinningRead(t *testing.T, body string) string {
	t.Helper()
	at := itemsRead.FindStringIndex(body)
	if at == nil {
		t.Fatalf("no %s to plant after", itemsRead)
	}
	return body[:at[1]] + plantSpin + body[at[1]:]
}

// repeatedFill is body with a Read that fills its view plantFills times, each fill kept by a barrier.
func repeatedFill(t *testing.T, body string) string {
	t.Helper()
	read := itemsRead.FindStringIndex(body)
	if read == nil {
		t.Fatalf("no %s", itemsRead)
	}
	at := itemsFill.FindStringIndex(body[read[1]:])
	if at == nil {
		t.Fatalf("no %s in Read", itemsFill)
	}
	from, to := read[1]+at[0], read[1]+at[1]
	again := fmt.Sprintf(plantFillFmt, strings.Replace(strings.TrimSpace(body[from:to]), plantCursor, plantOwnCursor, 1))
	return body[:from] + strings.Repeat(again, plantFills-1) + body[from:]
}

// DECISIONS 792 (1): on the generated table the scan is bounded against the open, so a Read that does its work
// plantFills times, or one made slower, misses C-scan on both compilers, and the reader as generated meets it.
func TestCPlantedRead(t *testing.T) {
	if !*flagStandIn {
		t.Skip("guarded by -datagen.standin: builds three toolchains")
	}
	b := newBench(t, generatedBounds)
	b.scales, b.dir = []int{1}, t.TempDir()
	b.wait = func(time.Duration) {} // a plant is slower by its nature, at any distance
	b.canon = benchkit.BuildCanon(context.Background(), t)
	dir := b.buildFull()
	src := b.stageIR(dir)
	b.rd = b.sub.buildReaders(t, filepath.Join(b.dir, workDirName), src)
	gen, err := filepath.Glob(filepath.Join(dir, outDir, plantedGlob))
	if err != nil || len(gen) != 1 {
		t.Fatalf("the generated C reader: %v, %v", gen, err)
	}
	body, err := os.ReadFile(gen[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		plant func(*testing.T, string) string
	}{
		{"as generated", nil}, {"fills six times", repeatedFill}, {"spins", spinningRead},
	} {
		if c.plant != nil {
			write(t, filepath.Dir(gen[0]), filepath.Base(gen[0]), []byte(c.plant(t, string(body))))
			b.rd.c = b.sub.buildC(t, t.TempDir(), src.cSrc)
		}
		b.results, b.sides = nil, map[string]*side{}
		for _, cb := range b.cBenches() {
			b.cWalkOpen(cb, 1, b.files[1])
			b.cScan(cb, 1, b.files[1])
		}
		b.settle()
		for _, r := range b.results {
			if r.id != idCScan {
				continue
			}
			t.Logf(plantedFmt, c.name, r.target, r.got, r.bound)
			if missed := r.got > r.bound; missed != (c.plant != nil) {
				t.Errorf("%s, %s: C-scan %.4g against %.4g, missed %v", c.name, r.target, r.got, r.bound, missed)
			}
		}
	}
}
