package cppgen_test

import "regexp"

// pendingF32Opt leaves the fixture's `// pending EVAL-F32OPT begin` .. `end` block out of the C++ build while true: the evaluator still writes a present optional Float32 with binary64 digits in the block's conformance vectors (STDLIB.md §9.1 and CONFORMANCE.md §2.2: the static type decides; unit EVAL-F32OPT). At its landing set this to false and regenerate the goldens with -update.
const pendingF32Opt = true

var pendingBlock = regexp.MustCompile(`(?s)// pending EVAL-F32OPT begin\n.*?// pending EVAL-F32OPT end\n`)

// withoutPending is a fixture source without its pending block.
func withoutPending(src []byte) []byte {
	if !pendingF32Opt {
		return src
	}
	return pendingBlock.ReplaceAll(src, nil)
}
