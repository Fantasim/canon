package ppc

import "math/bits"

// add3 is a+b+c, with c 0 or 1, and keeps the carry out in CA.
func (m *machine) add3(a, b, c uint32) uint32 {
	sum, carry := bits.Add32(a, b, c)
	m.ca = carry
	return sum
}

// base is rA, or 0 when the field is 0, as an address and addi read it.
func (m *machine) base(in instruction) uint32 {
	if in.ra() == 0 {
		return 0
	}
	return m.r[in.ra()]
}

func addi(m *machine, in instruction)  { m.r[in.rd()] = m.base(in) + in.simm() }
func addis(m *machine, in instruction) { m.r[in.rd()] = m.base(in) + in.uimm()<<halfShift }

// addic is addic and addic.: both carry, the second records.
func addic(m *machine, in instruction) {
	m.r[in.rd()] = m.add3(m.r[in.ra()], in.simm(), 0)
	if in.op() == opAddicRec {
		m.record(m.r[in.rd()])
	}
}

func subfic(m *machine, in instruction) { m.r[in.rd()] = m.add3(^m.r[in.ra()], in.simm(), 1) }
func mulli(m *machine, in instruction)  { m.r[in.rd()] = m.r[in.ra()] * in.simm() }

// arithmetic are the XO-form operations of opcode 31 on rA and rB, giving rD.
var arithmetic = map[uint32]func(m *machine, a, b uint32) uint32{
	xAdd:    func(_ *machine, a, b uint32) uint32 { return a + b },
	xAddc:   func(m *machine, a, b uint32) uint32 { return m.add3(a, b, 0) },
	xAdde:   func(m *machine, a, b uint32) uint32 { return m.add3(a, b, m.ca) },
	xAddme:  func(m *machine, a, _ uint32) uint32 { return m.add3(a, ^uint32(0), m.ca) },
	xAddze:  func(m *machine, a, _ uint32) uint32 { return m.add3(a, 0, m.ca) },
	xSubf:   func(_ *machine, a, b uint32) uint32 { return b - a },
	xSubfc:  func(m *machine, a, b uint32) uint32 { return m.add3(^a, b, 1) },
	xSubfe:  func(m *machine, a, b uint32) uint32 { return m.add3(^a, b, m.ca) },
	xSubfme: func(m *machine, a, _ uint32) uint32 { return m.add3(^a, ^uint32(0), m.ca) },
	xSubfze: func(m *machine, a, _ uint32) uint32 { return m.add3(^a, 0, m.ca) },
	xNeg:    func(_ *machine, a, _ uint32) uint32 { return -a },
	xMullw:  func(_ *machine, a, b uint32) uint32 { return a * b },
	xMulhwu: func(_ *machine, a, b uint32) uint32 { hi, _ := bits.Mul32(a, b); return hi },
	xMulhw:  func(_ *machine, a, b uint32) uint32 { return multiplyHighSigned(a, b) },
	xDivwu:  divideUnsigned,
	xDivw:   divideSigned,
}

func divideUnsigned(m *machine, a, b uint32) uint32 {
	if b == 0 {
		m.fail(errUndefined)
		return 0
	}
	return a / b
}

// divideSigned refuses a divisor of 0 and the one quotient that does not fit.
func divideSigned(m *machine, a, b uint32) uint32 {
	if b == 0 || a == signBit && b == ^uint32(0) {
		m.fail(errUndefined)
		return 0
	}
	return quotientSigned(a, b)
}

// toRD runs an arithmetic operation, recording when its record bit is set.
func toRD(f func(*machine, uint32, uint32) uint32) handler {
	return func(m *machine, in instruction) {
		v := f(m, m.r[in.ra()], m.r[in.rb()])
		m.r[in.rd()] = v
		if in.rc() {
			m.record(v)
		}
	}
}

// isel takes rA (0 for field 0) when the CR bit its extended opcode names is set, else rB.
func isel(m *machine, in instruction) {
	v := m.r[in.rb()]
	if m.crBit(in.mb()) != 0 {
		v = m.base(in)
	}
	m.r[in.rd()] = v
}
