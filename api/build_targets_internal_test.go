package canon

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// API.md B1b: every ir.Target has a non-empty API name, so the next target cannot be silently
// unnamed (ir.TargetC is the last target; apiTarget would report "" for a missing row).
func TestTargetNamesCoverEveryTarget(t *testing.T) {
	if len(targetNames) != int(ir.TargetC)+1 {
		t.Fatalf("targetNames has %d rows, want %d (one per ir.Target)", len(targetNames), int(ir.TargetC)+1)
	}
	for i, name := range targetNames {
		if name == "" {
			t.Errorf("targetNames[%d] is empty", i)
		}
	}
}
