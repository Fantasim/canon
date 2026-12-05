package canon_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// sharedDepMapDepths are the depths the nested dependent map case checks, smallest first: each
// level doubles the places of the leaf map, whose steps, charged per place, stay below the
// default budget at the last.
var sharedDepMapDepths = []int{12, 17, 22}

// The nested dependent map case's source parts: the items the maps are keyed by, the leaf's type
// function, the leaf, each level and full holding the top.
const (
	sharedDepMapHead = "/// P.\npackage p\n\n/// It.\nrecord It {\n  /// N.\n  n: Int\n}\n\n" +
		"/// Items.\nlet items: table It = {\n  i1 { n: 1 }\n  i2 { n: 2 }\n}\n\n/// P.\ntype P(e: ref items) = Int\n\n"
	sharedDepMapLeaf  = "{e0 in items: P(e0)}"
	sharedDepMapM0    = "local let m0: %s = { i1: 1, i2: 2 }\n"
	sharedDepMapLevel = "{e%d in items: %s}"
	sharedDepMapLet   = "local let m%d: %s = { i1: m%d, i2: m%d }\n"
	sharedDepMapFull  = "\n/// Full.\nlet full: %s = m%d\n"
)

// sharedDepMapChain is m0 typed {e0 in items: P(e0)}, and m_i = {i1: m_{i-1}, i2: m_{i-1}} typed
// {e_i in items: T_{i-1}}, full holding m_depth.
func sharedDepMapChain(depth int) string {
	var src strings.Builder
	src.WriteString(sharedDepMapHead)
	typ := sharedDepMapLeaf
	fmt.Fprintf(&src, sharedDepMapM0, typ)
	for i := 1; i <= depth; i++ {
		typ = fmt.Sprintf(sharedDepMapLevel, i, typ)
		fmt.Fprintf(&src, sharedDepMapLet, i, typ, i-1, i-1)
	}
	fmt.Fprintf(&src, sharedDepMapFull, typ, depth)
	return src.String()
}

// DECISIONS 654, EVALUATION.md §5, §12.1: nested dependent maps sharing one chain check in linear time.
func TestSharedDepMapScale(t *testing.T) {
	first := sharedDepMapDepths[0]
	small := fastestDep(t, sharedDepMapChain(first), first)
	for _, d := range sharedDepMapDepths[1:] {
		if took := fastestDep(t, sharedDepMapChain(d), d); took > sharedVerifyGrowth*max(small, time.Millisecond) {
			t.Fatalf("depth %d: %v, depth %d: %v, more than %dx", first, small, d, took, sharedVerifyGrowth)
		}
	}
}
