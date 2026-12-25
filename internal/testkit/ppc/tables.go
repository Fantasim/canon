package ppc

// handler executes one instruction.
type handler func(m *machine, in instruction)

// primary, extended19 and extended31 dispatch by opcode: a nil entry is an instruction the interpreter does not know.
var (
	primary    = primaryTable()
	extended19 = table19()
	extended31 = table31()
)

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

func extendedXL(m *machine, in instruction) { dispatch(m, in, &extended19) }
func extendedX(m *machine, in instruction)  { dispatch(m, in, &extended31) }

func dispatch(m *machine, in instruction, t *[xoCount]handler) {
	if h := t[in.xo()]; h != nil {
		h(m, in)
		return
	}
	m.unknown(in, "")
}

func noop(*machine, instruction) {}

func trap(m *machine, in instruction) { m.unknown(in, nameTrap) }
