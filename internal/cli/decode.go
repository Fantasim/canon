package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	canon "github.com/fantasim/canonlang/api"
)

// runDecode is `canon decode <file> [packages…]` (CLI.md §3.20): on success the document bytes only, else the error findings and the summary.
func runDecode(inv *invocation) int {
	return inv.decodeOn(nil)
}

// decodeOn is runDecode reading through fsys, the OS's when nil.
func (inv *invocation) decodeOn(fsys canon.FS) int {
	if len(inv.args) == 0 {
		return inv.fail(fmt.Errorf(fmtArgs, cmdDecode, errBadDecode))
	}
	inv.opt.layers = nil // a layer changes values, never a schema (CLI.md §3.20)
	p, err := inv.openProjectFS(fsys)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = p.Close() }()
	rest := *inv
	rest.args = inv.args[1:]
	selectors := rest.selectors(p.Root())
	res, err := p.Decode(inv.ctx, inv.decodeFile(inv.args[0]), canon.DecodeOptions{Packages: selectors})
	if errors.Is(err, canon.ErrUnknownPackage) {
		err = rest.asTyped(p, selectors, err)
	}
	if err != nil {
		return inv.fail(err)
	}
	if res.Check.HasErrors() {
		return inv.decodeFindings(res)
	}
	if err := inv.writeDecoded(res); err != nil {
		return inv.fail(err)
	}
	return exitOK
}

// decodeFile is arg as the API takes it: a path relative to the working directory made absolute when a file is there, else a display path as given (CLI.md §3.20).
func (inv *invocation) decodeFile(arg string) string {
	if strings.HasPrefix(arg, rootMarkArg) || filepath.IsAbs(arg) {
		return arg
	}
	abs := inv.abs(arg)
	if _, err := os.Stat(abs); err != nil {
		return arg
	}
	return filepath.ToSlash(abs)
}

// decodeFindings prints the error findings, not the warnings, and the summary in check's form (CLI.md §3.20); exit 1.
func (inv *invocation) decodeFindings(res *canon.DecodeResult) int {
	errs := make([]canon.Finding, 0, res.Check.Summary.Errors)
	for _, f := range res.Check.Findings {
		if f.Severity == canon.SeverityError {
			errs = append(errs, f)
		}
	}
	sum := res.Check.Summary
	sum.Warnings = 0
	if err := inv.writeFindings(errs, sum, res.Check.Duration); err != nil {
		return inv.fail(err)
	}
	return exitErrors
}

// decodeLine is the line canon decode --json prints on success (CLI.md §3.20).
type decodeLine struct {
	Decode struct {
		File     string          `json:"file"`
		Schema   string          `json:"schema"`
		Package  string          `json:"package"`
		Value    string          `json:"value"`
		Document json.RawMessage `json:"document"`
	} `json:"decode"`
}

// writeDecoded prints the document as it is, or in JSON its line with the document compacted.
func (inv *invocation) writeDecoded(res *canon.DecodeResult) error {
	if inv.opt.format != formatJSON {
		return writeText(inv.env.Stdout, string(res.Document))
	}
	var doc bytes.Buffer
	if err := json.Compact(&doc, res.Document); err != nil {
		return fmt.Errorf(fmtWrap, err)
	}
	var line decodeLine
	line.Decode.File, line.Decode.Schema = res.File, res.Schema
	line.Decode.Package, line.Decode.Value = res.Package, res.Value
	line.Decode.Document = doc.Bytes()
	return inv.writeJSONLine(line)
}
