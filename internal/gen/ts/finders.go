package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// finders are the lookups of a container of rec's rows, one per @stable field: its type (an intersection with a `findBy<F>(value)` method each, the rows `row` stand for) and the `{ findBy<F>: "field" }` argument handed to canonTable, which builds an index each once, never a scan, except for coded, a coded table's code field, whose lookup goes through its id and has no index of its own (CODEGEN.md §5.9, §8.2). Both are empty when rec has no @stable field.
func (g *gen) finders(rec *ir.Record, row string, coded *ir.Field) (typ, readers string) {
	var sigs, reads []string
	seen := map[string]*ir.Field{}
	for _, f := range rec.Fields {
		if !f.Stable {
			continue
		}
		name := ir.TSFinderName(f)
		if first, dup := seen[name]; dup {
			g.failf(errCollision, collisionFormat, first.Name, f.Name, name)
			continue
		}
		seen[name] = f
		sigs = append(sigs, fmt.Sprintf(findSigFormat, name, g.bind(ir.TSLowerCamel(f.Name)), g.tsType(f.Type, f.BigInt), row))
		if f != coded {
			reads = append(reads, fmt.Sprintf(findReadFormat, name, quote(fieldProp(f))))
		}
	}
	if len(sigs) == 0 {
		return "", ""
	}
	if len(reads) > 0 {
		readers = fmt.Sprintf(findersArgFormat, strings.Join(reads, listSep))
	}
	return fmt.Sprintf(findersTypeFormat, strings.Join(sigs, findSep)), readers
}
