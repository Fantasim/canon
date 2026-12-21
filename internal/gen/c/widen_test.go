package cgen_test

import (
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

// DECISIONS 750 (5): canon_c_f32_to_f64 gives every binary32's bits as the host's own conversion gives them.
func TestFloatWidening(t *testing.T) {
	files := []ir.File{{Path: "canon_c.h", Content: []byte(cruntime.Header)}}
	dir := writeFiles(t, files, map[string]string{"widen.c": driver(t, "widen_main.c", "canon_c.h")})
	for _, row := range hostedC99(t) {
		if got := run(t, dir, row, "widen.c"); got != "ok\n" {
			t.Errorf("%s: %s", row.Name, got)
		}
	}
}
