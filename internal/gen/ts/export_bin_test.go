package tsgen

// BinaryUnits are the binary runtime's units by name, and the heap model's numbers (CODEGEN.md §8.3).
func BinaryUnits() map[string]string {
	out := map[string]string{}
	for _, u := range binaryUnit() {
		out[u.name] = u.text
	}
	return out
}

const TSSlotBytes, TSObjectBytes, TSArrayBytes, TSRowProps = tsSlotBytes, tsObjectBytes, tsArrayBytes, rowProps
