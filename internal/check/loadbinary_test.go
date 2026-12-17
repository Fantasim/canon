package check_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// WIRE.md §6.1, §6.2: a .cbin literal path fits any type, so E7007 binaryData (the loader's) stands alone and the checker adds no E7116, with format:, load.csv, load.text, load.dir and a path in capitals.
func TestBinaryPathFitsAnyType(t *testing.T) {
	e7116 := diag.E7116.Def()
	runCodes(t, []codesCase{
		{"plain", "local let v: Int = load(\"x.cbin\")\n", nil},
		{"format csv", "local let v: Int = load(\"x.cbin\", format: csv)\n", nil},
		{"capitals", "local let v: Int = load(\"X.CBIN\", format: text)\n", nil},
		{"load.csv", "local let v: Int = load.csv(\"x.cbin\")\n", nil},
		{"load.text", "local let v: Int = load.text(\"x.cbin\")\n", nil},
		{"load.dir", "local let v: Int = load.dir(\"x.cbin\", format: csv)\n", nil},
		{"another path still fits nothing", "local let v: Int = load(\"x.txt\", format: csv)\n", []*diag.Def{e7116}},
	})
}
