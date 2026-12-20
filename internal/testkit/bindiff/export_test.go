package bindiff

import (
	"os/exec"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
)

// VariantOf is hostile.variant of file read as v of p, strict and with no held set, with the Go error it kept.
func VariantOf(p *ir.Package, v *ir.Value, file []byte) (string, error) {
	h := &hostile{p: p, v: v}
	return h.variant(file, binwire.Strict, nil), h.err
}

// VariantWithoutOf is hostile.variantWithout of file read as v of p, first's checks removed by without, with the error kept in h.err.
func VariantWithoutOf(p *ir.Package, v *ir.Value, file []byte, without Without) (string, error) {
	h := &hostile{p: p, v: v, without: without}
	return h.variantWithout(file, "x"), h.err
}

// RunOn is Run as on the host goos.
func RunOn(cmd *exec.Cmd, reqs []Request, goos string) ([]Result, error) {
	return runOn(cmd, reqs, goos)
}
