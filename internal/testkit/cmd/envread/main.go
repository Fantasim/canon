package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/shell"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run reads the file named by args and writes its variables to stdout, returning the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		_, _ = io.WriteString(stderr, usageText)
		return exitUsage
	}
	data, err := os.ReadFile(filepath.Clean(args[0]))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, failFmt, err)
		return exitFail
	}
	entries, err := shell.ReadEnv(data)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, failFmt, err)
		return exitFail
	}
	var out strings.Builder
	for _, e := range entries {
		out.WriteString(e.Name + nulByte + e.Value + nulByte)
	}
	if _, err := io.WriteString(stdout, out.String()); err != nil {
		_, _ = fmt.Fprintf(stderr, failFmt, err)
		return exitFail
	}
	return exitOK
}
