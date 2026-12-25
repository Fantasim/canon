package ppc

import "math/bits"

func ori(m *machine, in instruction)   { m.r[in.ra()] = m.r[in.rd()] | in.uimm() }
func oris(m *machine, in instruction)  { m.r[in.ra()] = m.r[in.rd()] | in.uimm()<<halfShift }
func xori(m *machine, in instruction)  { m.r[in.ra()] = m.r[in.rd()] ^ in.uimm() }
func xoris(m *machine, in instruction) { m.r[in.ra()] = m.r[in.rd()] ^ in.uimm()<<halfShift }
func andi(m *machine, in instruction)  { m.andImmediate(in, in.uimm()) }
func andis(m *machine, in instruction) { m.andImmediate(in, in.uimm()<<halfShift) }

// andImmediate is andi. and andis., which always record.
func (m *machine) andImmediate(in instruction, imm uint32) {
	m.r[in.ra()] = m.r[in.rd()] & imm
	m.record(m.r[in.ra()])
}

// logical are the X-form operations of opcode 31 on rS and rB, giving rA.
var logical = map[uint32]func(s, b uint32) uint32{
	xAnd:    func(s, b uint32) uint32 { return s & b },
	xAndc:   func(s, b uint32) uint32 { return s &^ b },
	xOr:     func(s, b uint32) uint32 { return s | b },
	xOrc:    func(s, b uint32) uint32 { return s | ^b },
	xXor:    func(s, b uint32) uint32 { return s ^ b },
	xNand:   func(s, b uint32) uint32 { return ^(s & b) },
	xNor:    func(s, b uint32) uint32 { return ^(s | b) },
	xEqv:    func(s, b uint32) uint32 { return ^(s ^ b) },
	xSlw:    func(s, b uint32) uint32 { return s << (b & shiftMask) },
	xSrw:    func(s, b uint32) uint32 { return s >> (b & shiftMask) },
	xCntlzw: func(s, _ uint32) uint32 { return uint32(bits.LeadingZeros32(s)) },
	xExtsb:  func(s, _ uint32) uint32 { return extend(s, byteWidth) },
	xExtsh:  func(s, _ uint32) uint32 { return extend(s, halfWidth) },
}

// toRA runs a logical operation, recording when its record bit is set.
func toRA(f func(uint32, uint32) uint32) handler {
	return func(m *machine, in instruction) {
		v := f(m.r[in.rd()], m.r[in.rb()])
		m.r[in.ra()] = v
		if in.rc() {
			m.record(v)
		}
	}
}

// shiftArithmetic is sraw and srawi: CA is set when a negative rS loses a one bit.
func shiftArithmetic(m *machine, in instruction) {
	by := in.rb()
	if in.xo() == xSraw {
		by = m.r[in.rb()] & shiftMask
	}
	s := m.r[in.rd()]
	v := shiftSigned(s, by)
	lost := s
	if by < wordBits {
		lost = s & (1<<by - 1)
	}
	m.ca = 0
	if negative(s) && lost != 0 {
		m.ca = 1
	}
	m.r[in.ra()] = v
	if in.rc() {
		m.record(v)
	}
}

// mask is the ones from bit mb to bit me, counted from the most significant, wrapping past bit 31 when mb > me.
func mask(mb, me uint32) uint32 {
	from, to := ^uint32(0)>>mb, ^uint32(0)<<(topBit-me)
	if mb <= me {
		return from & to
	}
	return from | to
}

// rotate is rlwinm, rlwnm and rlwimi.
func rotate(m *machine, in instruction) {
	by := in.rb()
	if in.op() == opRlwnm {
		by = m.r[in.rb()] & fieldMask
	}
	keep := mask(in.mb(), in.me())
	v := bits.RotateLeft32(m.r[in.rd()], int(by)) & keep
	if in.op() == opRlwimi {
		v |= m.r[in.ra()] &^ keep
	}
	m.r[in.ra()] = v
	if in.rc() {
		m.record(v)
	}
}
