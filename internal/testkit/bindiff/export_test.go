package bindiff

import (
	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
)

// VariantOf is hostile.variant of file read as v of p, strict and with no held set, with the Go error it kept.
func VariantOf(p *ir.Package, v *ir.Value, file []byte) (string, error) {
	h := &hostile{p: p, v: v}
	return h.variant(file, binwire.Strict, nil), h.err
}
