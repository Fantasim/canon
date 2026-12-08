package tsgen

import "slices"

// RuntimeUnits are every runtime text's units by name, the helpers', the decoder's and the binary reader's (CODEGEN.md §8.2, §8.3); Mentions is the test closure keeps a unit by.
func RuntimeUnits() map[string]string {
	out := map[string]string{}
	for _, u := range slices.Concat(helpers().units, decodeUnit(), binaryUnit()) {
		out[u.name] = u.text
	}
	return out
}

// Mentions reports that text names name as a whole word, as closure reads it.
var Mentions = mentions

// BinaryUnits are the binary runtime's units by name, and the heap model's numbers (CODEGEN.md §8.3).
func BinaryUnits() map[string]string {
	out := map[string]string{}
	for _, u := range binaryUnit() {
		out[u.name] = u.text
	}
	return out
}

const TSSlotBytes, TSArrayBytes, TSMapBytes, TSMapEntrySlots, TSRowProps = tsSlotBytes, tsArrayBytes, tsMapBytes, tsMapEntrySlots, rowProps

// TSNumberBytes, TSBigIntBytes and TSStringBytes are the model's scalars (ADR-0028 §8 D4).
const TSNumberBytes, TSBigIntBytes, TSStringBytes = tsNumberBytes, tsBigIntBytes, tsStringBytes

// TSLiteralBytes and TSAddedBytes are the model's objects (ADR-0028 §8 D4).
var TSLiteralBytes, TSAddedBytes = tsLiteralBytes, tsAddedBytes
