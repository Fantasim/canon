package ppc

// accessKind is what a load or a store does: its width, whether it stores, whether it writes the address back to rA,
// and whether it extends a half by its sign or reverses its bytes.
type accessKind struct {
	n                              uint32
	store, update, signed, reverse bool
}

// displacements are the D-form loads and stores by primary opcode.
var displacements = map[uint32]accessKind{
	opLwz: {n: wordBytes}, opLwzu: {n: wordBytes, update: true},
	opLbz: {n: byteBytes}, opLbzu: {n: byteBytes, update: true},
	opLhz: {n: halfBytes}, opLhzu: {n: halfBytes, update: true},
	opLha: {n: halfBytes, signed: true}, opLhau: {n: halfBytes, signed: true, update: true},
	opStw: {n: wordBytes, store: true}, opStwu: {n: wordBytes, store: true, update: true},
	opStb: {n: byteBytes, store: true}, opStbu: {n: byteBytes, store: true, update: true},
	opSth: {n: halfBytes, store: true}, opSthu: {n: halfBytes, store: true, update: true},
}

// indexed are the X-form loads and stores by extended opcode.
var indexed = map[uint32]accessKind{
	xLwzx: {n: wordBytes}, xLwzux: {n: wordBytes, update: true},
	xLbzx: {n: byteBytes}, xLbzux: {n: byteBytes, update: true},
	xLhzx: {n: halfBytes}, xLhzux: {n: halfBytes, update: true},
	xLhax: {n: halfBytes, signed: true}, xLhaux: {n: halfBytes, signed: true, update: true},
	xStwx: {n: wordBytes, store: true}, xStwux: {n: wordBytes, store: true, update: true},
	xStbx: {n: byteBytes, store: true}, xStbux: {n: byteBytes, store: true, update: true},
	xSthx: {n: halfBytes, store: true}, xSthux: {n: halfBytes, store: true, update: true},
	xLwbrx: {n: wordBytes, reverse: true}, xLhbrx: {n: halfBytes, reverse: true},
	xStwbrx: {n: wordBytes, store: true, reverse: true}, xSthbrx: {n: halfBytes, store: true, reverse: true},
}

// transfer loads or stores at at, then writes at back to rA for an update form. An update form with rA 0, or a load
// whose rD is rA, is invalid.
func (m *machine) transfer(in instruction, a accessKind, at uint32) {
	if a.update && (in.ra() == 0 || !a.store && in.ra() == in.rd()) {
		m.unknown(in, "an invalid update form")
		return
	}
	switch {
	case a.store && a.reverse:
		m.store(at, a.n, reversed(m.r[in.rd()], a.n))
	case a.store:
		m.store(at, a.n, m.r[in.rd()])
	default:
		m.r[in.rd()] = a.extend(m.load(at, a.n))
	}
	if a.update {
		m.r[in.ra()] = at
	}
}

// extend is a loaded value as the register receives it.
func (a accessKind) extend(v uint32) uint32 {
	switch {
	case a.signed:
		return extend(v, halfWidth)
	case a.reverse:
		return reversed(v, a.n)
	}
	return v
}

func displaced(a accessKind) handler {
	return func(m *machine, in instruction) { m.transfer(in, a, m.base(in)+in.simm()) }
}

func indexedAccess(a accessKind) handler {
	return func(m *machine, in instruction) { m.transfer(in, a, m.base(in)+m.r[in.rb()]) }
}

// loadMultiple is lmw: the registers from rD to the last, from successive words. rA among them is invalid; rA 0, an
// address no compiler writes, is refused too.
func loadMultiple(m *machine, in instruction) {
	if in.ra() == 0 || in.ra() >= in.rd() {
		m.unknown(in, nameMultiple)
		return
	}
	at := m.base(in) + in.simm()
	for n := in.rd(); n < regCount; n, at = n+1, at+wordBytes {
		m.r[n] = m.load(at, wordBytes)
	}
}

func storeMultiple(m *machine, in instruction) {
	at := m.base(in) + in.simm()
	for n := in.rd(); n < regCount; n, at = n+1, at+wordBytes {
		m.store(at, wordBytes, m.r[n])
	}
}
