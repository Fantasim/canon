package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/benchkit/genflag"
	"github.com/fantasim/canonlang/internal/testkit/progen"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// options are the flags of doc.go's usage line.
type options struct {
	out     string
	variant string
	rows    int
}

// run parses the flags and writes the project, returning the process exit code.
func run(args []string, stderr io.Writer) int {
	o := options{}
	fs := flag.NewFlagSet(filepath.Base(os.Args[0]), flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.out, genflag.Out, "", genflag.OutUsage)
	fs.StringVar(&o.variant, flagVariant, variantFull, usageVar)
	fs.IntVar(&o.rows, flagRows, rows1x, usageRows)
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if err := validate(o, fs.NArg()); err != nil {
		_, _ = fmt.Fprintf(stderr, fmtFail, err)
		return exitUsage
	}
	if err := writeProject(o.out, o.variant, o.rows); err != nil {
		_, _ = fmt.Fprintf(stderr, fmtFail, err)
		return exitFail
	}
	return exitOK
}

// validate refuses a missing -out, a dirty one, a non-positive -rows and an unknown -variant before anything is written.
func validate(o options, extraArgs int) error {
	if extraArgs > 0 {
		return errArgs
	}
	if o.out == "" {
		return errNoOut
	}
	if o.rows <= 0 {
		return errBadRows
	}
	if _, ok := emitTexts[o.variant]; !ok {
		return errBadVariant
	}
	return checkOutEmpty(o.out)
}

// checkOutEmpty refuses an existing, non-empty out: two runs into one directory would mix their rows.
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

// readText is the embedded text file name.
func readText(name string) (string, error) {
	b, err := texts.ReadFile(name)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errWrite, err)
	}
	return string(b), nil
}

// enumDecls are the thirty enums the optional enum fields name, each member `m<i>`.
func enumDecls() string {
	var b strings.Builder
	for _, e := range enumsOf() {
		members := make([]string, e.size)
		for i := range members {
			members[i] = fmt.Sprintf(enumLitFmt, memberPrefix, i)
		}
		fmt.Fprintf(&b, enumDeclFmt, e.name, strings.Join(members, listSep))
	}
	return b.String()
}

// recordFields are the field lines of the Item record.
func recordFields(fields []fieldSpec) string {
	var b strings.Builder
	for _, f := range fields {
		typ := f.typ
		if f.optional {
			typ += optionalMark
		}
		if f.def != "" {
			typ += fmt.Sprintf(defaultFmt, f.def)
		}
		fmt.Fprintf(&b, fieldDeclFmt, f.name, f.name, typ)
	}
	return b.String()
}

// entries are n table entries, one per line, each drawn by draw.
func entries(n int, draw func(int) string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(entryIndent + draw(i) + "\n")
	}
	return b.String()
}

// emitsOf is the emit lines of variant.
func emitsOf(variant string) (string, error) {
	files, ok := emitTexts[variant]
	if !ok {
		return "", errBadVariant
	}
	var b strings.Builder
	for _, name := range files {
		t, err := readText(name)
		if err != nil {
			return "", err
		}
		b.WriteString(t)
	}
	return b.String(), nil
}

// itemsSource is the text of the project's one package: n rows of variant.
func itemsSource(variant string, n int) (string, error) {
	emits, err := emitsOf(variant)
	if err != nil {
		return "", err
	}
	head, err := readText(textSchema)
	if err != nil {
		return "", err
	}
	r := progen.NewRand(seed)
	fields := fieldsOf(r, n)
	g := newRowGen(r, fields, n)
	return fmt.Sprintf(head, enumDecls(), recordFields(fields), entries(textRefTarget, textEntry), entries(n, g.entry), emits), nil
}

// writeProject writes the project of variant with n rows under out.
func writeProject(out, variant string, n int) error {
	src, err := itemsSource(variant, n)
	if err != nil {
		return err
	}
	projectText, err := readText(textProject)
	if err != nil {
		return err
	}
	file, err := readText(textItemFile)
	if err != nil {
		return err
	}
	for rel, text := range map[string]string{project.FileName: projectText, filepath.Join(rootDir, canonFile): src, filepath.Join(fileDir, fileCanon): file} { //canon:unordered each file alone
		path := filepath.Join(out, rel)
		if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
			return fmt.Errorf("%w: %w", errWrite, err)
		}
		if err := os.WriteFile(path, []byte(text), filePerm); err != nil {
			return fmt.Errorf("%w: %w", errWrite, err)
		}
	}
	return nil
}
