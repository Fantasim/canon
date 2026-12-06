package ir_test

import "github.com/fantasim/canonlang/internal/ir"

// goBinPending are the package-scope names the Go data plan holds for the binary readers ahead of gen/go (ADR-0028 §7, IR-GOBIN; adjudication R3): Open<V>, open<V>, <V>AllocPerByte, bin<T>, binMinRow<T>, bin_<gopkg>_<T> and members<Pkg><E>. goPlanned drops one the generator does not write yet, as the hooks it reserves, so a name gen/go writes stays compared and this goes once GO-BIN-READ writes them.
func goBinPending(p *ir.Package, pl *ir.GoNamePlan) []string {
	out := goBinFuncs(p, pl)
	for _, v := range pl.Emitted() {
		out = append(out, pl.OpenName(v), pl.OpenFunc(v), pl.AllocName(v))
		if rec, ok := ir.GoRootClass(v).(*ir.Record); ok && ir.IsContainer(v) {
			out = append(out, pl.MinRowName(rec))
		}
	}
	for _, class := range pl.Foreign().Read {
		out = append(out, pl.BinReaderName(class))
	}
	for _, e := range pl.ForeignEnums() {
		out = append(out, pl.MembersVar(e))
	}
	return out
}

// goBinFuncs are bin<T> of each class of p the data plan reads: a record, a variant, a case with fields and a dependent type.
func goBinFuncs(p *ir.Package, pl *ir.GoNamePlan) []string {
	var out []string
	add := func(class any) {
		if pl.Decoded(class) {
			out = append(out, pl.BinFunc(class))
		}
	}
	for _, t := range p.Types {
		add(t)
		if v, ok := t.(*ir.Variant); ok {
			for _, c := range v.Cases {
				add(c)
			}
		}
	}
	return out
}
