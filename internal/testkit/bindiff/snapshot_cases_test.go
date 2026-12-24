package bindiff_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// placeAt is an index in an item's path.
var placeAt = regexp.MustCompile(`\[\d+\]`)

// crossedPlaces are the places of a ref in the rows of crossed's value only, whose classes no other value holds and which each hold refs in one place alone.
var crossedPlaces = []string{"arms.goal", "cells.$at[]", "deep.at[][]", "keys.at{key}", "stored.$at[]", "values.at[]"}

// refusedAcross are the places of value i of s, without their indexes, in name order, whose change alone among cases s refuses across the snapshot; it fails a case of good files refused.
func refusedAcross(t *testing.T, s snap, i int, cases []bindiff.SnapshotCase) []string {
	t.Helper()
	var places []string
	for _, c := range cases {
		r := honest(t, s, i, c.Files)
		if strings.HasSuffix(c.Name, ": as built") && !r.OK {
			t.Errorf("%s: the good files are refused: %s", c.Name, r.Err)
		}
		if path, ok := strings.CutSuffix(c.Name, " changed"); ok && r.Across {
			_, path, _ = strings.Cut(path, ": "+s.values[i].Name+".")
			places = append(places, placeAt.ReplaceAllString(path, "[]"))
		}
	}
	slices.Sort(places)
	return slices.Compact(places)
}

// BINARY.md §6, DECISIONS 688, 788 (ADR-0031 §5.2): Cases gives each value of a snapshot its good files, which its reader accepts, the mutants asked for, and one with each ref's key changed, wherever it stands, which it refuses across the snapshot, `noEntry`.
func TestSnapshotCases(t *testing.T) {
	const mutants = 2
	for name, s := range snapsOf(t) {
		all, err := s.ref.Cases(mutants)
		if err != nil {
			t.Fatal(err)
		}
		for i, v := range s.values {
			cases := slices.DeleteFunc(slices.Clone(all), func(c bindiff.SnapshotCase) bool { return c.Value != i })
			kept := slices.DeleteFunc(slices.Clone(cases), func(c bindiff.SnapshotCase) bool { return !strings.Contains(c.Name, ": mutant ") })
			if len(kept) != mutants || cases[0].Name != v.Name+": as built" {
				t.Errorf("%s.%s: %d mutants, the first case %q", name, v.Name, len(kept), cases[0].Name)
			}
			if places := refusedAcross(t, s, i, cases); name == "crossed" && v.Name == "only" && !slices.Equal(places, crossedPlaces) {
				t.Errorf("only is refused across the snapshot at %q, want %q", places, crossedPlaces)
			}
		}
	}
}

// ADR-0031 §5.2: Ask writes each file once and gives a line and an answer a case; Differ says of a driver what it answers otherwise: here a fake one that accepts every file and dumps its line.
func TestSnapshotAsk(t *testing.T) {
	s, dir := snapsOf(t)["paths"], t.TempDir()
	asked, err := s.ref.Ask(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := s.ref.Cases(1)
	if err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(cases); len(asked.Names) != n || len(asked.Requests) != n || len(asked.Want) != n || len(written) > n+1 || asked.Own == 0 {
		t.Errorf("%d cases: %d names, %d lines, %d answers, %d files, %d refused across", n, len(asked.Names), len(asked.Requests), len(asked.Want), len(written), asked.Own)
	}
	cmd := exec.CommandContext(context.Background(), os.Args[0])
	cmd.Env = append(os.Environ(), fakeDriver+"=echo")
	bad, err := asked.Differ(cmd)
	if err != nil || len(bad) != len(cases) || !strings.HasPrefix(bad[0], asked.Names[0]+": ") {
		t.Errorf("%d of %d answers differ, want each (%v): %.300q", len(bad), len(cases), err, bad[:min(len(bad), 1)])
	}
	if _, err := s.ref.Ask(filepath.Join(dir, "gone"), 1); err == nil {
		t.Error("files are written in a directory that is not there")
	}
}
