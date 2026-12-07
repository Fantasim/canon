package bindiff_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// directedFile is one directed file of ADR-0028 §9.2's last column: the sample it is built from and the case Hostile names it.
type directedFile struct{ sample, name string }

// directedFiles are §9.2's directed files, in its table's order, that the vectors and fixtures have room for: one case each, so a file an operator builds second for its variant is never dropped; then noneArg's, which §9.2 does not list (BINARY.md §6.3, DECISIONS 685): fix.nonearg's bit area set from 3 to 2, o absent and its value read as a present Plain(o), refused at the record's end before rowLength.
var directedFiles = []directedFile{
	{"vec.scalars", "notData.magic"}, {"vec.scalars", "notData.short"}, {"vec.scalars", "version.version2"},
	{"vec.scalars", "length.append"}, {"vec.scalars", "headSize.headPlus4"}, {"vec.scalars", "headChecksum.headStale"},
	{"vec.scalars", "headChecksum.zeroWord"}, {"vec.scalars", "schemaLength.schemaZero"},
	{"vec.scalars", "schemaLength.schemaBig"}, {"vec.scalars", "schemaForm.atSign"}, {"vec.scalars", "schema.hexDigit"},
	{"vec.statuses", "kind.kindSwap"}, {"vec.scalars", "flags.flagBit1"}, {"vec.scalars", "flags.flagBit0"},
	{"vec.scalars", "reserved.byte15"}, {"vec.scalars", "rowCount.rowCountBad"}, {"vec.scalars", "padding.schemaPad"},
	{"vec.statuses", "padding.sectionPad"}, {"vec.scalars", "padding.chunkPad"}, {"vec.statuses", "section.dirFit"},
	{"flow.statuses", "section.fnsFit"}, {"vec.scalars", "chunkEnd.endOdd"}, {"vec.cells", "chunkEnd.endBack"},
	{"vec.scalars", "trailing.zeros8"}, {"vec.statuses", "keyEnd.keyEndBack"}, {"vec.statuses", "keyText.keyByte"},
	{"fix.swatches", "keyRange.keyBig"}, {"coded.streams", "keyRange.keyBig"}, {"coded.badges", "keyCode.keyFree"},
	{"vec.statuses", "order.orderR"}, {"coded.badges", "keyTwice.keyDup"}, {"coded.badges", "keySort.orderSwap"},
	{"coded.badges", "noRow.dropRow"}, {"vec.statuses", "bitSet.retiredPastR"}, {"vec.scalars", "bitSet.flipArea"},
	{"fix.slots", "bitSet.flipSet"}, {"vec.scalars", "headEnd.headGrow"}, {"vec.scalars", "chunkChecksum.chunkStale"},
	{"vec.statuses", "rowEnd.rowEndBack"}, {"vec.scalars", "chunkLength.chunkGrow"}, {"vec.scalars", "rowLength.rowGrow"},
	{"fix.awards", "keyField.set"}, {"coded.badges", "codeField.set"}, {"vec.scalars", "truncated.set"},
	{"vec.scalars", "varintLong.tenth"}, {"vec.scalars", "varintPadded.padded"}, {"fix.probe", "intRange.v256"},
	{"coded.rewards", "intRange.int32Past"}, {"fix.slots", "boolByte.set"}, {"vec.scalars", "float.nan"},
	{"vec.scalars", "float.negZero"}, {"vec.scalars", "utf8.set"}, {"vec.opts", "absentBit.flipArea"},
	{"vec.scalars", "member.set"}, {"vec.drop", "case.set"}, {"vec.misc", "selector.set"}, {"fix.task", "arm.set"},
	{"fix.tag", "literal.literal"}, {"vec.opts", "bitsMask.set"}, {"fix.probe", "count.count16M"},
	{"fix.carrier", "cells.cells8193.fns"}, {"fix.probe", "keyRepeat.copyKey"}, {"fix.probe", "keyRepeat.copyElem"},
	{"fix.tree", "depth.deep"}, {"fix.task", "armMismatch.set"}, {"coded.rewards", "unknownValue.set"},
	{"fix.use", "unknownValue.heldKey"}, {"vec.statuses", "noEntry.set"}, {"fix.carrier", "domain.set.fns"},
	{"flow.statuses", "domainOrder.swap.fns"}, {"fix.probe", "value.set"}, {"fix.probe", "byteLength.long"},
	{"fix.probe", "elementCount.set"}, {"fix.capped", "elementCount.dupRow"}, {"vec.scalars", "tsUnsafe.int2p60"}, {"wide.rows", "tsUnsafe.key2p60"},
	{"vec.statuses", "notAttached.endPastLength"}, {"vec.scalars", "headShort.headPastLength"},
	{"vec.scalars", "wholeFile.endPastLength"}, {"flow.statuses", "padding.fnsPad"}, {"flow.statuses", "rowLength.fnsGrow"},
	{"fix.nonearg", "noneArg.set"},
}

// ADR-0028 §9.2's last column, §9.6: Hostile's set for each sample holds each directed file the table names for it, each under its own name, its variant the case's first failure (TestHostileCoverage checks the variant).
func TestHostileDirectedFiles(t *testing.T) {
	all := hostileOf(t)
	for _, d := range directedFiles {
		if !slices.ContainsFunc(all[d.sample], func(c bindiff.Case) bool { return c.Name == d.name }) {
			t.Errorf("%s: no directed file %s", d.sample, d.name)
		}
	}
}
