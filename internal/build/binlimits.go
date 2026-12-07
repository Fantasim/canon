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
	for _, v := range binValues(p, e) {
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

// binValues are the values a placed bin emit writes: none for another target, an unplaced emit or a selection the generator refuses.
func binValues(p *ir.Package, e *ir.Emit) []*ir.Value {
	if e.Target != ir.TargetBin || e.Dir == "" {
		return nil
	}
	values, err := ir.EmitValues(p, e)
	if err != nil {
		return nil
	}
	return values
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
	limitFinding(r.emitSpan(p, e), v.Name, limit).Report(r.bags[p.Name])
	return nil
}

// fileSizeFound is err, a generator's, as E8155 fileSize at e's out entry when it is the file size limit, nil then: no file of e is written (BINARY.md §7).
func (r *run) fileSizeFound(p *ir.Package, e *ir.Emit, err error) error {
	var limit *binwire.LimitError
	if !errors.As(err, &limit) || limit.What != binwire.LimitFile {
		return err
	}
	limitFinding(r.emitSpan(p, e), limit.Path, limit).Report(r.bags[p.Name])
	return nil
}

// limitFinding is the E8155 variant of limit for value at span.
func limitFinding(span source.Span, value string, limit *binwire.LimitError) *diag.Builder {
	switch limit.What {
	case binwire.LimitCount:
		return diag.E8155.AtCount(span, value, limit.Path, limit.N, limit.Max)
	case binwire.LimitDepth:
		return diag.E8155.AtDepth(span, value, limit.Path, limit.Max)
	case binwire.LimitSchema:
		return diag.E8155.AtSchema(span, value, limit.N, limit.Max)
	case binwire.LimitFile:
		return diag.E8155.AtFileSize(span, value, limit.N, limit.Max)
	}
	return diag.E8155.AtFileSize(span, value, limit.N, limit.Max)
}
