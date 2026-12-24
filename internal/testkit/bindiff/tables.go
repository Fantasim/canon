package bindiff

import (
	"hash/crc32"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
)

// castagnoli is CRC-32C's table (BINARY.md §3).
var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// mutators are ADR-0028 §9.6's operators, the first the fallback of one that finds no place.
var mutators = []mutator{
	{opByte, randomByte},
	{opBit, flipBit},
	{opInteresting, interestingByte},
	{opHeadWord, headWord},
	{opRowEnd, rowEnd},
	{opSplice, spliceRow},
	{opTruncate, truncate},
	{opGrow, grow},
}

// itemOps are the operators Hostile applies to each item of a row (BINARY.md §6.3).
var itemOps = []func(s slot) []candidate{
	setOps, varintOps, stringOps, floatOps, flipOps, copyOps, elemOps, dupOps, deepOps, heldOps,
}

// directed are ADR-0028 §9.2's directed files of the head, the sections and the chunks, in its table's order, then the TypeScript readings of a whole file (BINARY.md §6.4).
var directed = []candidate{
	sealed(opMagic, xorByte(magicByte, notMagic)), stale(opShort, cut(binwire.MinHeadBytes-1)),
	sealed(opVersion, setWord(versionAt, nextVersion)), sealed(opAppend, appended(1)),
	stale(opHeadPlus4, setWord(headSizeAt, headPlus4)), stale(opHeadStale, atFlip(headLast)),
	sealed(opZeroWord, zeroWordOne), sealed(opSchemaZero, setSchemaLen(0)),
	sealed(opSchemaBig, setSchemaLen(binwire.MaxSchemaBytes+1)), sealed(opAtSign, atPlace(atSign, notAtSign)),
	sealed(opHexDigit, hexDigit),
	sealed(opKindSwap, xorByte(kindAt, 1)), sealed(opFlagBit1, xorByte(flagsAt, flagBit1)),
	sealed(opFlagBit0, xorByte(flagsAt, binwire.FlagFns)), sealed(opReserved, setByte(reservedAt, 1)),
	sealed(opRowCount, rowCount), sealed(opSchemaPad, atPlace(schemaPad, 1)),
	sealed(opSectionPad, atPlace(sectionPad, 1)), sealed(opChunkPad, atPlace(chunkPad, 1)),
	sealed(opFnsPad, atPlace(fnsPad, 1)), sealed(opDirFit, dirFit), sealed(opFnsFit, fnsFit),
	sealed(opEndOdd, endOdd), sealed(opEndBack, endBack), sealed(opTrailing, appended(align)),
	sealed(opKeyEndBack, keyEndBack), edited(opKeyByte, keyByte), edited(opKeyBig, keyBig),
	edited(opKeyFree, keyFree), edited(opOrderR, orderPastR), edited(opKeyDup, keyDup),
	edited(opOrderSwap, orderSwap), edited(opDropRow, dropRow), edited(opRetired, retiredPastR),
	edited(opHeadGrow, headGrow), stale(opChunkStale, atFlip(rowByte)), sealed(opRowEndBack, rowEndBack),
	sealed(opRowEndPast, rowEndPast), edited(opChunkGrow, chunkGrow), edited(opRowGrow, rowGrow),
	edited(opFnsGrow, fnsGrow), edited(opDupRow, dupRow),
	inTS(stale(opTSHead, setWord(headSizeAt, pastLen))), inTS(sealed(opTSEnd, lastEndPast)),
	inTS(edited(opKey60, key60)),
}

// lateChunks are the directed files of a chunk past the first (BINARY.md §6.2 steps 1 to 4, in their order, a row's key field or code field last), kept after every other so that no tie is made of one another candidate gives.
var lateChunks = []candidate{
	stale(opLateStale, atFlip(lateRowByte)), sealed(opLateShort, lateShort), sealed(opLateEndBack, lateEndBack),
	sealed(opLateEndPast, lateEndPast), sealed(opEndInNext, endInNext), edited(opLateGrow, lateGrow),
	sealed(opLatePad, atPlace(latePad, 1)), edited(opLateRowGrow, lateRowGrow), edited(opLateOther, lateOther),
}

// tiePairs are TestFirstErrorOrder's pairs (BINARY.md §6, the total order), the first refused before the second.
var tiePairs = pairsOf(tieText)

// tsOnly are the refusals only a TypeScript reader given the whole file gives (BINARY.md §6.3, §6.4).
var tsOnly = strings.Fields(tsOnlyText)

// Tie is a pair of TestFirstErrorOrder (BINARY.md §6, the total order): the variant a file holding both faults is refused with, and the one it gives once the first's check is removed.
type Tie struct{ First, Second string }

// Ties are the pairs Hostile builds a tie file for, as `tie.<first>.<second>`: TestFirstErrorOrder's, in its order.
func Ties() []Tie { return slices.Clone(tiePairs) }

// pairsOf reads pairs written `<first> <second>`, separated by commas.
func pairsOf(text string) []Tie {
	var out []Tie
	for p := range strings.SplitSeq(text, pairSep) {
		if f := strings.Fields(p); len(f) == pairFields {
			out = append(out, Tie{f[0], f[1]})
		}
	}
	return out
}
