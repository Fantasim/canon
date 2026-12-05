package gogen

import _ "embed"

//go:embed runtime/rt.go.txt
var rtText string

// helperOrder is the order a file with decoders writes its helpers in, jsonRowID after them.
var helperOrder = []string{helperObject, helperKeys, helperNeed, helperMay, helperCell, helperRead, helperInt, helperSlot, helperSame}
