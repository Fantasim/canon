package build

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// DecodeResult is what Decode found: the check's findings, E8154 among them when the file does not decode; the file's display label; the identifier it names, "" when it has none; the matched value and its package, "" and nil when none; and the document, nil when the check has an error or the file does not decode (CLI.md §3.20, ADR-0028 API.md §13.3).
type DecodeResult struct {
	Check    *Result
	File     string
	Schema   string
	Package  string
	Value    string
	Document []byte
	IRPkg    *ir.Package // the matched package, for the golden harness; nil when unmatched
	IRValue  *ir.Value   // the matched value, for the golden harness; nil when unmatched
}

// Decode is `canon decode` (CLI.md §3.20, BINARY.md §6.1, §6.5; ADR-0028 §4 BUILD-DECODE): the file's size is taken first and a file that cannot be stat'ed or read is ErrBadFile, before any check; one past binwire.MaxFileBytes is `E8154` `length` and is not read; the selection is checked as Check does, an error finding stopping there (the `length` finding with it); the identifier is matched among the values an `emit bin` of the selected packages writes, in package then declaration order (`noValue` for none); then one binwire decode holding every table of the checked packages, its keys. A refusal is the `E8154` finding of its binwire variant, its file the display label.
func (p *Project) Decode(ctx context.Context, file string, selectors []string) (*DecodeResult, error) {
	abs, size, err := p.statFile(file)
	if err != nil {
		return nil, err
	}
	var data []byte
	if size <= binwire.MaxFileBytes {
		if data, err = p.readFile(ctx, abs, file); err != nil {
			return nil, err
		}
	}
	a, err := p.Analyze(ctx, selectors)
	if err != nil {
		return nil, err
	}
	d := &decoding{a: a, res: &DecodeResult{Check: a.Result(), File: p.shownAs(abs, file)}}
	if size > binwire.MaxFileBytes {
		if err := d.finding(variantLength, d.res.File, size); err != nil {
			return nil, err
		}
	}
	if d.res.Check.Summary.Errors > 0 || size > binwire.MaxFileBytes {
		return d.res, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return d.res, d.decode(ctx, data)
}

// readFile is the bytes of the file at abs, a failure ErrBadFile naming file.
func (p *Project) readFile(ctx context.Context, abs, file string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := p.fs.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf(fmtDecodeFile, ErrBadFile, file, displayErrorIn(p.dir, err))
	}
	return data, nil
}

// statFile is the absolute name of file and its size, taken before anything is read.
func (p *Project) statFile(file string) (string, int64, error) {
	abs, ok := p.Abs(file)
	if !ok {
		return "", 0, fmt.Errorf(fmtDecodeFile, ErrBadFile, file, errNoPlace)
	}
	info, err := p.fs.Stat(abs)
	if err != nil {
		return "", 0, fmt.Errorf(fmtDecodeFile, ErrBadFile, file, displayErrorIn(p.dir, err))
	}
	if info.IsDir() {
		return "", 0, fmt.Errorf(fmtDecodeFile, ErrBadFile, file, errIsDir)
	}
	return abs, info.Size(), nil
}

// shownAs is the label of the file at abs: its display path when it lies in the project or under a root, else the path as given (CLI.md §3.20).
func (p *Project) shownAs(abs, given string) string {
	if _, in := under(p.dir, abs); in {
		return p.Display(abs)
	}
	if shown := p.Display(abs); strings.HasPrefix(shown, rootMark) {
		return shown
	}
	return given
}

// decoding is one decode's state: the analysis it matches against and the result it fills.
type decoding struct {
	a   *Analysis
	res *DecodeResult
}

// decode is the identifier match and the one binwire decode of data.
func (d *decoding) decode(ctx context.Context, data []byte) error {
	schema, err := binwire.HeadSchema(data)
	if err != nil {
		return d.refusal(err)
	}
	d.res.Schema = schema
	p, v, err := d.match(schema)
	if err != nil {
		return err
	}
	if v == nil {
		return d.finding(variantNoValue, d.res.File, schema)
	}
	d.res.IRPkg, d.res.IRValue, d.res.Package, d.res.Value = p, v, p.Name, v.Name
	held, err := d.held(ctx)
	if err != nil {
		return err
	}
	doc, err := binwire.Decode(data, p, v, held)
	if err != nil {
		return d.refusal(err)
	}
	if d.res.Document, err = doc.Document(); err != nil {
		return internal(fmt.Errorf(fmtDecodeValue, p.Name, v.Name, err))
	}
	return nil
}

// match is the first value, in package then declaration order, an `emit bin` of a selected package writes whose Schema is schema; nil for none.
func (d *decoding) match(schema string) (*ir.Package, *ir.Value, error) {
	selected := d.a.Selected()
	for _, p := range d.a.IR() {
		if !slices.Contains(selected, p.Name) {
			continue
		}
		written, err := binWritten(p)
		if err != nil {
			return nil, nil, err
		}
		for _, v := range p.Values {
			if v.Schema == schema && written[v] {
				return p, v, nil
			}
		}
	}
	return nil, nil, nil
}

// binWritten is the values an `emit bin` of p writes.
func binWritten(p *ir.Package) (map[*ir.Value]bool, error) {
	written := map[*ir.Value]bool{}
	for _, e := range p.Emits {
		values, err := binValues(p, e)
		if err != nil {
			return nil, err
		}
		for _, v := range values {
			written[v] = true
		}
	}
	return written, nil
}

// held is every table let of every package the analysis loaded, the selection and its imports, with its entry keys' wire text (BINARY.md §6.3, ADR-0028 adjudications R23, R30). A public coded table is held too: its refs are read by code and their keys are the table's own, so holding it refuses nothing the code did not.
func (d *decoding) held(ctx context.Context) (binwire.Held, error) {
	held := binwire.Held{}
	for _, cp := range d.a.Program().Packages {
		for _, o := range cp.Decls {
			if o.Kind() != check.ObjLet || o.Type() == nil || o.Type().Base().Kind() != types.Table {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			v, ok := d.a.Loaded(ctx, eval.Root{Pkg: cp.Path, Name: o.Name()})
			if table, isTable := v.(*value.Table); ok && isTable {
				held[cp.Path+qnameSep+o.Name()] = entryKeys(table)
			}
		}
	}
	return held, nil
}

// entryKeys is the keys of table's entries.
func entryKeys(table *value.Table) map[string]bool {
	keys := make(map[string]bool, len(table.Entries))
	for _, e := range table.Entries {
		keys[e.Ident.Key.Text()] = true
	}
	return keys
}

// refusal reports err, a binwire refusal, as its E8154 finding; any other error is internal.
func (d *decoding) refusal(err error) error {
	var r *binwire.RefusalError
	if !errors.As(err, &r) {
		return internal(err)
	}
	return d.finding(r.Variant, append([]any{d.res.File}, r.Args...)...)
}

// finding reports E8154 of variant, with no span, in the matched value's package ("" before a match); an unknown variant or arguments that do not fit are an internal error.
func (d *decoding) finding(variant string, args ...any) error {
	b, err := diag.E8154.AtVariant(variant, args...)
	if err != nil {
		return internal(err)
	}
	bag := diag.NewBag(d.a.Files(), d.res.Package)
	b.Report(bag)
	d.res.Check.addOrphans([]*diag.Bag{bag}) // counts as no package: the check counted it
	return nil
}
