package ppc

// handler executes one instruction.
type handler func(m *machine, in instruction)

// primary, extended19 and extended31 dispatch by opcode: a nil entry is an instruction the interpreter does not know.
var (
	primary    = primaryTable()
	extended19 = table19()
	extended31 = table31()
	reserved19 = reservedTable19()
	reserved31 = reservedTable31()
)

// reservedTable19 and reservedTable31 are, by extended opcode, the bits a valid word holds 0.
func reservedTable19() (t [xoCount]uint32) {
	t[xlMcrf] = record | rdLowReserved | raLowReserved | rbReserved
	t[xlIsync] = record | noRegReserved
	t[xlBclr], t[xlBcctr] = branchReserved, branchReserved
	for xo := range crLogic { //canon:unordered each entry is set alone
		t[xo] = record
	}
	return t
}

func reservedTable31() (t [xoCount]uint32) {
	t[xCmp], t[xCmpl] = record|cmpReserved, record|cmpReserved
	t[xMfcr] = record | rbReserved | raReserved&^mfocrf
	t[xMtcrf] = record | mtcrfReserved
	for _, xo := range []uint32{xMfspr, xMtspr, xTw, xDcbtst, xDcbt} {
		t[xo] = record
	}
	t[xDcbst], t[xDcbf] = record|rdReserved, record|rdReserved
	t[xSync], t[xEieio] = record|syncReserved, record|noRegReserved
	for xo := range indexed { //canon:unordered each entry is set alone
		t[xo] = record
	}
	for _, xo := range []uint32{xNeg, xAddze, xAddme, xSubfze, xSubfme, xExtsb, xExtsh, xCntlzw} {
		t[xo] = rbReserved
	}
	for hi := range uint32(regCount) {
		t[hi<<isetShift|xIsel] = record
	}
	return t
}

func primaryTable() (t [opCount]handler) {
	for op, h := range map[uint32]handler{ //canon:unordered each entry is set alone
		opMulli: mulli, opSubfic: subfic, opCmpli: cmpli, opCmpi: cmpi, opAddic: addic, opAddicRec: addic,
		opAddi: addi, opAddis: addis, opBc: bc, opSc: systemCall, opB: branch, opXL: extendedXL,
		opRlwimi: rotate, opRlwinm: rotate, opRlwnm: rotate, opOri: ori, opOris: oris, opXori: xori, opXoris: xoris,
		opAndi: andi, opAndis: andis, opX: extendedX, opLmw: loadMultiple, opStmw: storeMultiple,
	} {
		t[op] = h
	}
	for op, a := range displacements { //canon:unordered each entry is set alone
		t[op] = displaced(a)
	}
	return t
}

func table19() (t [xoCount]handler) {
	t[xlMcrf], t[xlBclr], t[xlBcctr], t[xlIsync] = mcrf, bclr, bcctr, noop
	for xo, f := range crLogic { //canon:unordered each entry is set alone
		t[xo] = crOperation(f)
	}
	return t
}

func table31() (t [xoCount]handler) {
	t[xCmp], t[xCmpl], t[xMfcr], t[xMtcrf], t[xMfspr], t[xMtspr] = cmpx, cmplx, mfcr, mtcrf, moveSpecial, moveSpecial
	t[xSrawi], t[xSraw], t[xTw] = shiftArithmetic, shiftArithmetic, trap
	for _, xo := range []uint32{xDcbst, xDcbf, xDcbtst, xDcbt, xSync, xEieio} {
		t[xo] = noop
	}
	for xo, f := range arithmetic { //canon:unordered each entry is set alone
		t[xo] = toRD(f)
	}
	for xo, f := range logical { //canon:unordered each entry is set alone
		t[xo] = toRA(f)
	}
	for xo, a := range indexed { //canon:unordered each entry is set alone
		t[xo] = indexedAccess(a)
	}
	for hi := range uint32(regCount) {
		t[hi<<isetShift|xIsel] = isel
	}
	return t
}

func extendedXL(m *machine, in instruction) { dispatch(m, in, &extended19, &reserved19) }
func extendedX(m *machine, in instruction)  { dispatch(m, in, &extended31, &reserved31) }

func dispatch(m *machine, in instruction, t *[xoCount]handler, reserved *[xoCount]uint32) {
	switch h := t[in.xo()]; {
	case h == nil:
		m.unknown(in, "")
	case uint32(in)&reserved[in.xo()] != 0:
		m.unknown(in, nameReserved)
	default:
		h(m, in)
	}
}

func noop(*machine, instruction) {}

func trap(m *machine, in instruction) { m.unknown(in, nameTrap) }
