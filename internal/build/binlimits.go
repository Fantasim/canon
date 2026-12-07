package build

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
)

// binLimits is E8155 after stage E from the placed emits of the selected packages, in a run without error: each value an `emit bin` writes is judged once by binwire.Limits, whatever its copies, so that `canon check` reports what `canon build` refuses (BINARY.md §7, DECISIONS 355). The file size is left to the encoding (fileSizeFound).
func (r *run) binLimits(free bool) error {
	if !free {
		return nil
	}
	judged := map[*ir.Value]bool{}
	for _, p := range r.ir {
		for _, e := range p.Emits {
			if err := r.judgeEmit(p, e, judged); err != nil {
				return err
			}
		}
	}
	return nil
}

// judgeEmit judges the values of e, a placed bin emit, not judged yet.
func (r *run) judgeEmit(p *ir.Package, e *ir.Emit, judged map[*ir.Value]bool) error {
	values, err := binValues(p, e)
	if err != nil {
		return err
	}
	for _, v := range values {
		if judged[v] {
			continue
		}
		judged[v] = true
		if err := r.judgeLimits(p, e, v); err != nil {
			return err
		}
	}
	return nil
}

// binValues are the values a placed bin emit writes: none for another target or an unplaced emit; a selection stage E validated and EmitValues refuses is an internal error.
func binValues(p *ir.Package, e *ir.Emit) ([]*ir.Value, error) {
	if e.Target != ir.TargetBin || e.Dir == "" {
		return nil, nil
	}
	values, err := ir.EmitValues(p, e)
	if err != nil {
		return nil, internal(fmt.Errorf(fmtEmit, p.Name, e.Out, err))
	}
	return values, nil
}

// judgeLimits reports v's limit past, if any, at the out entry of e; any other refusal of binwire.Limits is an internal error.
func (r *run) judgeLimits(p *ir.Package, e *ir.Emit, v *ir.Value) error {
	err := binwire.Limits(p, v)
	if err == nil {
		return nil
	}
	var limit *binwire.LimitError
	if !errors.As(err, &limit) {
		return internal(fmt.Errorf(fmtEmit, p.Name, e.Out, err))
	}
	return r.report(p, r.emitSpan(p, e), v.Name, limit)
}

// fileSizeFound is err, a generator's, as E8155 fileSize at e's out entry when it is the file size limit, nil then: no file of e is written (BINARY.md §7).
func (r *run) fileSizeFound(p *ir.Package, e *ir.Emit, err error) error {
	var limit *binwire.LimitError
	if !errors.As(err, &limit) || limit.What != binwire.LimitFile {
		return err
	}
	key := p.Name + qnameSep + limit.Path
	if sized := r.writes().sized; !sized[key] {
		sized[key] = true
		return r.report(p, r.emitSpan(p, e), limit.Path, limit)
	}
	return nil
}

// limitFinding is the E8155 variant of limit for value at span; a limit it does not know is an internal error.
func limitFinding(span source.Span, value string, limit *binwire.LimitError) (*diag.Builder, error) {
	switch limit.What {
	case binwire.LimitCount:
		return diag.E8155.AtCount(span, value, limit.Path, limit.N, limit.Max), nil
	case binwire.LimitDepth:
		return diag.E8155.AtDepth(span, value, limit.Path, limit.Max), nil
	case binwire.LimitSchema:
		return diag.E8155.AtSchema(span, value, limit.N, limit.Max), nil
	case binwire.LimitFile:
		return diag.E8155.AtFileSize(span, value, limit.N, limit.Max), nil
	}
	return nil, internal(fmt.Errorf(fmtBinLimit, limit.What))
}

// report reports the E8155 of limit for value at span in p's bag.
func (r *run) report(p *ir.Package, span source.Span, value string, limit *binwire.LimitError) error {
	b, err := limitFinding(span, value, limit)
	if err != nil {
		return err
	}
	b.Report(r.bags[p.Name])
	return nil
}
