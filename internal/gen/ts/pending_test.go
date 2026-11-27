package tsgen_test

import (
	"regexp"
	"strings"
)

// conformanceFileSuffix ends a generated conformance file.
const conformanceFileSuffix = ".conformance.test.ts"

// pendingFn is a fn of a conformance file by the name of its test and of its import.
type pendingFn struct{ test, ident string }

// pendingF32Opt are the fns whose conformance vectors the evaluator still writes with binary64 digits for a present optional Float32 (EVAL-F32OPT; STDLIB.md §9.1, CONFORMANCE.md §2.2: the static type decides). Their tests are left out of the conformance files the TS tests write; at the landing of EVAL-F32OPT set this to nil.
var pendingF32Opt = []pendingFn{{"optCoal", "optCoal"}, {"optLet", "optLet"}, {"Holder.fieldCoal", "$holderFieldCoal"}, {"coal", "coal"}}

var firstTest = regexp.MustCompile(`(?m)^test\(`)

// withoutPending drops the pending fns' tests and imports from a conformance file, and the whole file when no test is left; any other file is as it is.
func withoutPending(path string, content []byte) ([]byte, bool) {
	if !strings.HasSuffix(path, conformanceFileSuffix) || len(pendingF32Opt) == 0 {
		return content, true
	}
	text := string(content)
	for _, fn := range pendingF32Opt {
		block := regexp.MustCompile(`(?ms)^test\("` + regexp.QuoteMeta(fn.test) + ` conformance".*?^\}\);\n\n?`)
		text = block.ReplaceAllString(text, "")
		text = strings.NewReplacer("{ "+fn.ident+", ", "{ ", ", "+fn.ident+",", ",", ", "+fn.ident+" }", " }").Replace(text)
	}
	return []byte(text), firstTest.MatchString(text)
}
