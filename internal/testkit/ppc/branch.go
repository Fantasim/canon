package ppc

// branch is b, ba, bl and bla.
func branch(m *machine, in instruction) {
	to := extend(uint32(in)&liMask, branchWidth)
	if !in.aa() {
		to += m.pc
	}
	m.link(in)
	m.next = to
}

func (m *machine) link(in instruction) {
	if in.lk() {
		m.lr = m.pc + wordBytes
	}
}

// taken decides a conditional branch by its BO field, counting CTR down unless BO says not to.
func (m *machine) taken(in instruction) bool {
	bo := in.rd()
	ok := true
	if bo&boNoDecr == 0 {
		m.ctr--
		ok = (m.ctr != 0) != (bo&boCtrZero != 0)
	}
	if bo&boNoTest == 0 {
		ok = ok && m.crBit(in.ra()) == bo>>boValueShift&1
	}
	return ok
}

// jump goes to to when the branch is taken, linking in either case.
func (m *machine) jump(in instruction, to uint32) {
	ok := m.taken(in)
	m.link(in)
	if ok {
		m.next = to
	}
}

func bc(m *machine, in instruction) {
	to := extend(uint32(in)&bdMask, halfWidth)
	if !in.aa() {
		to += m.pc
	}
	m.jump(in, to)
}

func bclr(m *machine, in instruction) { m.jump(in, m.lr&^(wordBytes-1)) }

// bcctr may not count CTR down: that form is invalid.
func bcctr(m *machine, in instruction) {
	if in.rd()&boNoDecr == 0 {
		m.unknown(in, "bcctr that counts CTR down")
		return
	}
	m.jump(in, m.ctr&^(wordBytes-1))
}

// moveSpecial is mfspr and mtspr of LR and CTR.
func moveSpecial(m *machine, in instruction) {
	spr := in.ra() | in.rb()<<sprHalf
	var reg *uint32
	switch spr {
	case sprLR:
		reg = &m.lr
	case sprCTR:
		reg = &m.ctr
	default:
		m.failRegister(spr)
		return
	}
	if in.xo() == xMfspr {
		m.r[in.rd()] = *reg
		return
	}
	*reg = m.r[in.rd()]
}
