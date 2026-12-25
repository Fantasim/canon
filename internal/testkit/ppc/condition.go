package ppc

// setField puts the four bits v in CR field n.
func (m *machine) setField(n, v uint32) {
	shift := crFieldTop - crFieldBits*n
	m.cr = m.cr&^(crFieldMask<<shift) | v<<shift
}

func (m *machine) field(n uint32) uint32 { return m.cr >> (crFieldTop - crFieldBits*n) & crFieldMask }

func (m *machine) crBit(n uint32) uint32 { return m.cr >> (topBit - n) & 1 }

func (m *machine) setBit(n, v uint32) {
	m.cr = m.cr&^(1<<(topBit-n)) | (v&1)<<(topBit-n)
}

// record sets CR field 0 from a result, as a signed number against 0.
func (m *machine) record(v uint32) { m.setField(0, comparedSigned(v, 0)) }

// compare sets the field a compare names; its L bit, a 64-bit compare, is unknown on this processor.
func (m *machine) compare(in instruction, v uint32) {
	if in.rd()&1 != 0 {
		m.unknown(in, "a 64-bit compare")
		return
	}
	if uint32(in)&cmpReserved != 0 {
		m.unknown(in, nameReserved)
		return
	}
	m.setField(in.rd()>>crShiftField, v)
}

func cmpi(m *machine, in instruction) {
	m.compare(in, comparedSigned(m.r[in.ra()], in.simm()))
}
func cmpli(m *machine, in instruction) { m.compare(in, compared(m.r[in.ra()], in.uimm())) }
func cmpx(m *machine, in instruction) {
	m.compare(in, comparedSigned(m.r[in.ra()], m.r[in.rb()]))
}
func cmplx(m *machine, in instruction) { m.compare(in, compared(m.r[in.ra()], m.r[in.rb()])) }

func mcrf(m *machine, in instruction) {
	m.setField(in.rd()>>crShiftField, m.field(in.ra()>>crShiftField))
}

// crLogic are the logical operations between CR bits.
var crLogic = map[uint32]func(a, b uint32) uint32{
	xlCrnor:  func(a, b uint32) uint32 { return ^(a | b) },
	xlCrandc: func(a, b uint32) uint32 { return a &^ b },
	xlCrxor:  func(a, b uint32) uint32 { return a ^ b },
	xlCrnand: func(a, b uint32) uint32 { return ^(a & b) },
	xlCrand:  func(a, b uint32) uint32 { return a & b },
	xlCreqv:  func(a, b uint32) uint32 { return ^(a ^ b) },
	xlCrorc:  func(a, b uint32) uint32 { return a | ^b },
	xlCror:   func(a, b uint32) uint32 { return a | b },
}

func crOperation(f func(uint32, uint32) uint32) handler {
	return func(m *machine, in instruction) { m.setBit(in.rd(), f(m.crBit(in.ra()), m.crBit(in.rb()))) }
}

func mfcr(m *machine, in instruction) {
	if uint32(in)&mfocrf != 0 {
		m.unknown(in, "mfocrf")
		return
	}
	m.r[in.rd()] = m.cr
}

func mtcrf(m *machine, in instruction) {
	fields := uint32(in) >> mtcrfShift
	for n := range uint32(crFields) {
		if fields>>(crFields-1-n)&1 != 0 {
			m.setField(n, m.r[in.rd()]>>(crFieldTop-crFieldBits*n)&crFieldMask)
		}
	}
}
