package tsgen

import (
	_ "embed"
	"fmt"
	"strings"
)

// Generated text of a record's dump, read from text/.
var (
	//go:embed text/bin_driver_record.txt
	binDriverRecord string
	//go:embed text/bin_driver_slot.txt
	binDriverSlot string
)

// recordSource is the dump of a record or case as straight-line code (ADR-0028 §9.2): one function that reads each field by its literal key and dumps it, a plain value by the Out call itself and any other through a function made once, so that no site of it sees more than one target.
func recordSource(written, stored []slotDump) string {
	var consts, body strings.Builder
	made := 0
	slots := func(list []slotDump) {
		for _, s := range list {
			call, ok := driverInline[s.dump]
			if ok {
				call = fmt.Sprintf(call, driverVar)
			} else {
				name := fmt.Sprintf(driverDump, made)
				made++
				fmt.Fprintf(&consts, driverConst, name, s.dump)
				call = fmt.Sprintf(driverCall, name, driverVar)
			}
			fmt.Fprintf(&body, binDriverSlot, quote(s.name), call, driverVar)
		}
	}
	slots(written)
	vars := ""
	if len(written)+len(stored) > 0 {
		vars = fmt.Sprintf(driverVarLine, driverVar)
	}
	if len(stored) > 0 {
		body.WriteString(driverMark)
		slots(stored)
	}
	return fmt.Sprintf(binDriverRecord, consts.String(), body.String(), vars)
}
