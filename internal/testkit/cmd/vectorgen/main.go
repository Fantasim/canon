package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// options are the flags of doc.go's usage line.
type options struct {
	seed uint64
	out  string
	n    int
	recv int
}

// run parses the flags and writes the project, returning the process exit code.
func run(args []string, stderr io.Writer) int {
	o := options{}
	fs := flag.NewFlagSet(filepath.Base(os.Args[0]), flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Uint64Var(&o.seed, flagSeed, defaultSeed, usageSeed)
	fs.StringVar(&o.out, flagTarget, "", usageOut)
	fs.IntVar(&o.n, flagN, defaultN, usageN)
	fs.IntVar(&o.recv, flagRecv, 0, usageRecv)
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if err := validate(o, fs.NArg()); err != nil {
		_, _ = fmt.Fprintf(stderr, fmtFail, err)
		return exitUsage
	}
	if err := checkOutEmpty(o.out); err != nil {
		_, _ = fmt.Fprintf(stderr, fmtFail, err)
		return exitUsage
	}
	if err := writeProject(o.out, newProbe(o.seed, o.n, o.recv)); err != nil {
		_, _ = fmt.Fprintf(stderr, fmtFail, err)
		return exitFail
	}
	return exitOK
}

// validate refuses a missing -out, a non-positive -n and a -recv outside 0..-n before anything is written.
func validate(o options, extraArgs int) error {
	switch {
	case extraArgs > 0:
		return errArgs
	case o.out == "":
		return errNoOut
	case o.n <= 0:
		return errBadN
	case o.recv < 0 || o.recv > o.n:
		return errBadRecv
	}
	return nil
}

// checkOutEmpty refuses an existing, non-empty -out: two probes in one directory would mix.
func checkOutEmpty(out string) error {
	entries, err := os.ReadDir(out)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("%w: %w", errWrite, err)
	case len(entries) > 0:
		return errOutDirty
	}
	return nil
}
