package tsgen

import (
	"testing"

	"github.com/fantasim/canonlang/internal/check"
)

// DECISIONS 525 (D-OPTPARAM): the member index of a match arm naming `none` is check.NoneIndex, which the IR contract (ir.MatchArm) fixes.
func TestNoneMemberIsCheckNoneIndex(t *testing.T) {
	if noneMember != check.NoneIndex {
		t.Errorf("none arm %d, check.NoneIndex %d", noneMember, check.NoneIndex)
	}
}
