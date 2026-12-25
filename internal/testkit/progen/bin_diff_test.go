package progen_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bcase is one file a driver reads: the value it is opened as, its bytes, and the label a disagreement names it by.
type bcase struct {
	v     *ir.Value
	data  []byte
	label string
}

// bdiff is what one driver's run gave: the files compared, the files skipped, every failure naming its driver, value
// and file, and the first refusals.
type bdiff struct {
	read, skipped int
	failures      []string
	first         bindiff.Coverage // the E8154 variant binwire refuses each file read with first
	by            map[string]int   // the files read, by driver name
	asked         map[string]bool  // the values a driver was given a file of, by askedKey
}

// askedKey names value of driver d.
func askedKey(d *bdriver, value string) string { return d.name + " " + d.e.Dir + " " + value }

// readerValues are the values of e's driver: a @reload value has no public Open in Go and C++ (CODEGEN.md §5.9).
func readerValues(d *bdriver) ([]*ir.Value, error) {
	vs, err := ir.EmitValues(d.p, d.e)
	if err != nil || d.mode == binwire.TypeScript {
		return vs, err
	}
	return slices.DeleteFunc(slices.Clone(vs), func(v *ir.Value) bool { return v.Reload }), nil
}

// diffDriver runs d on cases (those of a value d does not open dropped), written under dir, and compares each verdict
// with binwire.Verdict in d's mode with d's held set; a file binwire has no form for is skipped (binNeverBit).
func diffDriver(d *bdriver, dir string, cases []bcase) bdiff {
	out := bdiff{first: bindiff.Coverage{}, asked: map[string]bool{}}
	var want []bindiff.Result
	var reqs []bindiff.Request
	var kept []bcase
	for _, c := range cases {
		ref, err := bindiff.Reference(d.p, c.v, c.data, d.mode, d.held)
		switch {
		case errors.Is(err, binwire.ErrNoForm) && neverBitLanded():
			out.failures = append(out.failures, fmt.Sprintf("%s %s: binwire has no form for it, yet the catalogue has the variant %s: remove the BIN-NEVERBIT skip", d.name, c.label, binNeverPresent))
			continue
		case errors.Is(err, binwire.ErrNoForm):
			out.skipped++
			continue
		case err != nil:
			out.failures = append(out.failures, fmt.Sprintf("%s %s: binwire: %v", d.name, c.label, err))
			continue
		}
		name := filepath.Join(dir, fmt.Sprintf(binRequestFmt, len(reqs)))
		if err := os.WriteFile(name, c.data, binFilePerm); err != nil {
			out.failures = append(out.failures, err.Error())
			return out
		}
		ref.Path = name
		if !ref.OK {
			out.first.Add(firstVariant(d, c))
		}
		want, kept = append(want, ref), append(kept, c)
		out.asked[askedKey(d, c.v.Name)] = true
		reqs = append(reqs, bindiff.Request{Value: c.v.Name, Path: name})
	}
	if len(reqs) == 0 {
		out.failures = append(out.failures, fmt.Sprintf("%s (%s) was asked nothing, of %d cases", d.name, d.e.Dir, len(cases)))
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), d.limit)
	defer cancel()
	cmd := d.cmd(ctx)
	cmd.WaitDelay = waitDelay
	got, err := bindiff.Run(cmd, reqs)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		out.failures = append(out.failures, fmt.Sprintf("%s (%s) %s %v on its %d files, the first %s: %v", d.name, d.e.Dir, binNoEnd, d.limit, len(reqs), kept[0].label, err))
		return out
	}
	if err != nil {
		out.failures = append(out.failures, fmt.Sprintf("%s (%s): %v", d.name, d.e.Dir, err))
		return out
	}
	dis, err := bindiff.Compare(got, want)
	if err != nil {
		out.failures = append(out.failures, fmt.Sprintf("%s (%s): %v", d.name, d.e.Dir, err))
	}
	out.read = len(reqs)
	for _, x := range dis {
		c := kept[slices.Index(reqs, bindiff.Request{Value: valueOfPath(reqs, x.Path), Path: x.Path})]
		out.failures = append(out.failures, fmt.Sprintf("%s (%s) "+binDisagrees+" on %s:\n  driver: %s\n  Verdict: %s\n  file: %x",
			d.name, d.e.Dir, c.label, x.Got, x.Want, clipHex(c.data)))
	}
	return out
}

// neverBitLanded tells E8154 has the neverPresent variant (DECISIONS 690): from then a set Never? bit is a refusal, so a
// skipped ErrNoForm would hide a reader case.
func neverBitLanded() bool {
	return slices.ContainsFunc(diag.E8154.Def().Variants, func(v diag.Variant) bool { return v.Name == binNeverPresent })
}

// firstVariant is the E8154 variant binwire.Verdict refuses c with in d's mode with d's held set.
func firstVariant(d *bdriver, c bcase) string {
	_, err := binwire.Verdict(d.p, c.v, c.data, binwire.Reader{Mode: d.mode, Held: d.held})
	var r *binwire.RefusalError
	if errors.As(err, &r) {
		return r.Variant
	}
	return ""
}

// valueOfPath is the value of the request of path p.
func valueOfPath(reqs []bindiff.Request, p string) string {
	if i := slices.IndexFunc(reqs, func(r bindiff.Request) bool { return r.Path == p }); i >= 0 {
		return reqs[i].Value
	}
	return ""
}

// clipHex is the head of a file a failure prints.
func clipHex(b []byte) []byte { return b[:min(len(b), binHexClip)] }

// diffAll runs every driver on the cases of its values, each in a directory of its own under work, at once.
func diffAll(drivers []*bdriver, work string, casesOf func(d *bdriver) ([]bcase, error)) bdiff {
	results := make([]bdiff, len(drivers))
	var wg sync.WaitGroup
	for i, d := range drivers {
		wg.Go(func() {
			cases, err := casesOf(d)
			dir := filepath.Join(work, fmt.Sprintf("%s-%d", binFilesDir, i))
			if err == nil {
				err = os.MkdirAll(dir, binDirPerm)
			}
			if err != nil {
				results[i] = bdiff{failures: []string{err.Error()}}
				return
			}
			results[i] = diffDriver(d, dir, cases)
			results[i].by = map[string]int{d.name: results[i].read}
		})
	}
	wg.Wait()
	all := bdiff{first: bindiff.Coverage{}}
	for _, r := range results {
		all.add(r)
	}
	return all
}

// add adds r's counts and failures to d.
func (d *bdiff) add(r bdiff) {
	d.read += r.read
	d.skipped += r.skipped
	d.failures = append(d.failures, r.failures...)
	if d.first == nil {
		d.first = bindiff.Coverage{}
	}
	if d.by == nil {
		d.by = map[string]int{}
	}
	for name, n := range r.by { //canon:unordered sums
		d.by[name] += n
	}
	if d.asked == nil {
		d.asked = map[string]bool{}
	}
	maps.Copy(d.asked, r.asked)
	for v, n := range r.first { //canon:unordered sums
		d.first[v] += n
	}
}

// firstMet is the variants d's files are refused with first, each with its count, in name order, and the ties of
// TestFirstErrorOrder whose first variant none of them meets (owed 153).
func (d bdiff) firstMet() (met, ties string) {
	var parts, unmet []string
	for _, v := range slices.Sorted(maps.Keys(d.first)) {
		parts = append(parts, fmt.Sprintf("%s %d", v, d.first[v]))
	}
	for _, tie := range bindiff.Ties() {
		if d.first[tie.First] == 0 {
			unmet = append(unmet, tie.First+"/"+tie.Second)
		}
	}
	return strings.Join(parts, ", "), strings.Join(unmet, ", ")
}
