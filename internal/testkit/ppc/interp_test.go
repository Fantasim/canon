package ppc

import (
	"testing"
)

// instructionCase is a program of the architecture's definition, its registers before and what they are after: regs, CR field
// 0 when cr0 is given, CA when carry is.
type instructionCase struct {
	name  string
	set   map[int]uint32
	code  []uint32
	regs  map[int]uint32
	cr0   int
	carry int
}

// unchecked is a CR field or carry a case does not look at.
const unchecked = -1

func one(word uint32) []uint32 { return []uint32{word} }

func check(t *testing.T, cases []instructionCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := ran(t, c.set, nil, c.code...)
			if err != nil {
				t.Fatal(err)
			}
			for r, want := range c.regs { //canon:unordered each register is compared alone
				if m.r[r] != want {
					t.Errorf("r%d = %#x, want %#x", r, m.r[r], want)
				}
			}
			if c.cr0 != unchecked && int(m.field(0)) != c.cr0 {
				t.Errorf("CR0 = %d, want %d", m.field(0), c.cr0)
			}
			if c.carry != unchecked && int(m.ca) != c.carry {
				t.Errorf("CA = %d, want %d", m.ca, c.carry)
			}
		})
	}
}

// xo is an XO-form instruction of r5 = f(r3, r4); xl a logical one, rA = f(rS, rB), rS in rD's field.
func xo(ext, rc uint32) []uint32 { return one(xForm{opX, 5, 3, 4, ext, rc}.word()) }
func xl(ext, rc uint32) []uint32 { return one(xForm{opX, 3, 5, 4, ext, rc}.word()) }

// xo1 and xl1 are those of one operand, whose rB field is 0.
func xo1(ext, rc uint32) []uint32 { return one(xForm{opX, 5, 3, 0, ext, rc}.word()) }
func xl1(ext uint32) []uint32     { return one(xForm{opX, 3, 5, 0, ext, 0}.word()) }

// with puts a in r3 and b in r4.
func with(a, b uint32) map[int]uint32 { return map[int]uint32{3: a, 4: b} }

func r5(v uint32) map[int]uint32 { return map[int]uint32{5: v} }

// carried sets CA to 1 before word: addic r6, r7, -1 carries for any r7 but 0.
func carried(word []uint32) []uint32 {
	return append([]uint32{dform(opAddic, 6, 7, -1)}, word...)
}

func withCarry(a, b uint32) map[int]uint32 { return map[int]uint32{3: a, 4: b, 7: 1} }

// The architecture's definitions of integer arithmetic: carry out, borrow, overflow that wraps, and the record forms.
func TestArithmetic(t *testing.T) {
	const max32, min32 = 0x7fffffff, 0x80000000
	check(t, []instructionCase{
		{"add wraps and records negative", with(max32, 1), xo(xAdd, 1), r5(min32), crLess, unchecked},
		{"add records zero", with(^uint32(0), 1), xo(xAdd, 1), r5(0), crEqual, unchecked},
		{"addc carries", with(^uint32(0), 1), xo(xAddc, 0), r5(0), unchecked, 1},
		{"addc does not carry", with(1, 1), xo(xAddc, 0), r5(2), unchecked, 0},
		{"adde adds CA", withCarry(1, 2), carried(xo(xAdde, 0)), r5(4), unchecked, 0},
		{"addze", withCarry(5, 0), carried(xo1(xAddze, 0)), r5(6), unchecked, 0},
		{"addme without CA is minus one", with(5, 0), xo1(xAddme, 0), r5(4), unchecked, 1},
		{"subf is rB - rA", with(3, 10), xo(xSubf, 0), r5(7), unchecked, unchecked},
		{"subfc without borrow", with(3, 10), xo(xSubfc, 0), r5(7), unchecked, 1},
		{"subfc with borrow", with(10, 3), xo(xSubfc, 0), r5(^uint32(6)), unchecked, 0},
		{"subfe with CA", withCarry(3, 10), carried(xo(xSubfe, 0)), r5(7), unchecked, 1},
		{"subfze without CA", with(5, 0), xo1(xSubfze, 0), r5(^uint32(5)), unchecked, 0},
		{"subfme with CA", withCarry(5, 0), carried(xo1(xSubfme, 0)), r5(^uint32(5)), unchecked, 1},
		{"neg of the most negative is itself", with(min32, 0), xo1(xNeg, 1), r5(min32), crLess, unchecked},
		{"mullw keeps the low word", with(0x10001, 0x10001), xo(xMullw, 0), r5(0x00020001), unchecked, unchecked},
		{"mulhw is signed", with(^uint32(1), 3), xo(xMulhw, 0), r5(^uint32(0)), unchecked, unchecked},
		{"mulhwu is not", with(min32, 4), xo(xMulhwu, 0), r5(2), unchecked, unchecked},
		{"divw truncates toward zero", with(^uint32(6), 2), xo(xDivw, 1), r5(^uint32(2)), crLess, unchecked},
		{"divwu is unsigned", with(^uint32(6), 2), xo(xDivwu, 0), r5(0x7ffffffc), unchecked, unchecked},
		{"addi with rA 0 is li", nil, one(dform(opAddi, 5, 0, -2)), r5(^uint32(1)), unchecked, unchecked},
		{"addis shifts", with(1, 0), one(dform(opAddis, 5, 3, 2)), r5(0x20001), unchecked, unchecked},
		{"addic records nothing", with(^uint32(0), 0), one(dform(opAddic, 5, 3, 1)), r5(0), 0, 1},
		{"addic. records", with(^uint32(0), 0), one(dform(opAddicRec, 5, 3, 1)), r5(0), crEqual, 1},
		{"subfic", with(3, 0), one(dform(opSubfic, 5, 3, 7)), r5(4), unchecked, 1},
		{"mulli is signed", with(3, 0), one(dform(opMulli, 5, 3, -4)), r5(^uint32(11)), unchecked, unchecked},
	})
}

// A divisor of zero and the quotient that does not fit are undefined: the run stops.
func TestUndefinedDivision(t *testing.T) {
	for _, c := range []struct {
		name string
		ext  uint32
		a, b uint32
	}{{"divw by 0", xDivw, 1, 0}, {"divwu by 0", xDivwu, 1, 0}, {"divw overflow", xDivw, 0x80000000, ^uint32(0)}} {
		t.Run(c.name, func(t *testing.T) {
			_, err := ran(t, with(c.a, c.b), nil, xo(c.ext, 0)...)
			wantError(t, err, errUndefined, "")
		})
	}
}

// The logical operations, the rotates with their masks, and the shifts.
func TestLogicAndShifts(t *testing.T) {
	const a, b = 0xff00ff00, 0x0ff00ff0
	rot := func(op, sh, mb, me, rc uint32) []uint32 { return one(xForm{op, 3, 5, sh, bounds(mb, me), rc}.word()) }
	check(t, []instructionCase{
		{"and", with(a, b), xl(xAnd, 0), r5(0x0f000f00), unchecked, unchecked},
		{"andc", with(a, b), xl(xAndc, 0), r5(0xf000f000), unchecked, unchecked},
		{"or", with(a, b), xl(xOr, 0), r5(0xfff0fff0), unchecked, unchecked},
		{"orc", with(a, b), xl(xOrc, 0), r5(0xff0fff0f), unchecked, unchecked},
		{"xor records", with(a, a), xl(xXor, 1), r5(0), crEqual, unchecked},
		{"nand", with(a, b), xl(xNand, 0), r5(0xf0fff0ff), unchecked, unchecked},
		{"nor", with(a, b), xl(xNor, 0), r5(0x000f000f), unchecked, unchecked},
		{"eqv", with(a, b), xl(xEqv, 0), r5(0x0f0f0f0f), unchecked, unchecked},
		{"cntlzw of 0 is 32", with(0, 0), xl1(xCntlzw), r5(32), unchecked, unchecked},
		{"cntlzw", with(0x00010000, 0), xl1(xCntlzw), r5(15), unchecked, unchecked},
		{"extsb", with(0x80, 0), xl1(xExtsb), r5(0xffffff80), unchecked, unchecked},
		{"extsh", with(0x17fff, 0), xl1(xExtsh), r5(0x7fff), unchecked, unchecked},
		{"slw by 4", with(1, 4), xl(xSlw, 0), r5(16), unchecked, unchecked},
		{"slw by 32 is 0", with(1, 32), xl(xSlw, 0), r5(0), unchecked, unchecked},
		{"srw by 40 is 0", with(^uint32(0), 40), xl(xSrw, 0), r5(0), unchecked, unchecked},
		{"sraw of an even negative", with(^uint32(7), 1), xl(xSraw, 0), r5(^uint32(3)), unchecked, 0},
		{"sraw loses a one", with(^uint32(6), 1), xl(xSraw, 1), r5(^uint32(3)), crLess, 1},
		{"sraw by 40 of a negative", with(^uint32(0), 40), xl(xSraw, 0), r5(^uint32(0)), unchecked, 1},
		{"sraw of a positive", with(7, 1), xl(xSraw, 0), r5(3), unchecked, 0},
		{"srawi", with(^uint32(6), 0), one(xForm{opX, 3, 5, 1, xSrawi, 0}.word()), r5(^uint32(3)), unchecked, 1},
		{"rlwinm extracts", with(0x12345678, 0), rot(opRlwinm, 8, 24, 31, 0), r5(0x12), unchecked, unchecked},
		{"rlwinm wraps its mask", with(^uint32(0), 0), rot(opRlwinm, 0, 28, 3, 1), r5(0xf000000f), crLess, unchecked},
		{"rlwimi inserts", map[int]uint32{3: 0xab, 5: 0x11223344}, rot(opRlwimi, 8, 16, 23, 0), r5(0x1122ab44), unchecked, unchecked},
		{"rlwnm takes the count of rB", map[int]uint32{3: 0x80000001, 4: 33}, one(xForm{opRlwnm, 3, 5, 4, bounds(0, 31), 0}.word()), r5(3), unchecked, unchecked},
		{"ori", with(0xf0000000, 0), one(dform(opOri, 3, 5, 0x8001)), r5(0xf0008001), unchecked, unchecked},
		{"oris", with(1, 0), one(dform(opOris, 3, 5, 0x8000)), r5(0x80000001), unchecked, unchecked},
		{"xori", with(0xff, 0), one(dform(opXori, 3, 5, 0x0f)), r5(0xf0), unchecked, unchecked},
		{"xoris", with(^uint32(0), 0), one(dform(opXoris, 3, 5, 0xffff)), r5(0xffff), unchecked, unchecked},
		{"andi. records", with(0x0100, 0), one(dform(opAndi, 3, 5, 0x00ff)), r5(0), crEqual, unchecked},
		{"andis.", with(0x80000000, 0), one(dform(opAndis, 3, 5, 0x8000)), r5(0x80000000), crLess, unchecked},
		{"isel takes rA", map[int]uint32{3: 1, 4: 2}, []uint32{dform(opCmpi, 0, 3, 1), xForm{opX, 5, 3, 4, 2<<isetShift | xIsel, 0}.word()}, r5(1), unchecked, unchecked},
		{"isel takes rB", map[int]uint32{3: 1, 4: 2}, []uint32{dform(opCmpi, 0, 3, 0), xForm{opX, 5, 3, 4, 2<<isetShift | xIsel, 0}.word()}, r5(2), unchecked, unchecked},
	})
}

// Signed and unsigned compares set their field, and the CR operations move and combine its bits.
func TestConditions(t *testing.T) {
	cmp := func(ext, field uint32) uint32 { return xForm{opX, field << crShiftField, 3, 4, ext, 0}.word() }
	mfcr := xForm{opX, 5, 0, 0, xMfcr, 0}.word()
	crop := func(ext, bt, ba, bb uint32) uint32 { return xForm{opXL, bt, ba, bb, ext, 0}.word() }
	lessThenEqual := []uint32{dform(opCmpi, 0, 3, 0), dform(opCmpi, 1<<crShiftField, 4, 5)}
	bits := with(^uint32(0), 5) // CR0 is less (1000), CR1 is equal (0010)
	op := func(ext, ba, bb uint32) []uint32 { return append(lessThenEqual, crop(ext, 8, ba, bb), mfcr) }
	const base = 0x82000000
	check(t, []instructionCase{
		{"cmpw is signed", with(^uint32(0), 1), []uint32{cmp(xCmp, 7), mfcr}, r5(crLess), unchecked, unchecked},
		{"cmplw is not", with(^uint32(0), 1), []uint32{cmp(xCmpl, 7), mfcr}, r5(crGreater), unchecked, unchecked},
		{"cmpwi", with(^uint32(0), 0), []uint32{dform(opCmpi, 0, 3, -1), mfcr}, r5(crEqual << crFieldTop), crEqual, unchecked},
		{"cmplwi", with(^uint32(0), 0), []uint32{dform(opCmpli, 0, 3, 0xffff), mfcr}, r5(crGreater << crFieldTop), crGreater, unchecked},
		{"cror", bits, op(xlCror, 0, 6), r5(base | 1<<23), unchecked, unchecked},
		{"crand", bits, op(xlCrand, 0, 1), r5(base), unchecked, unchecked},
		{"crxor", bits, op(xlCrxor, 0, 6), r5(base), unchecked, unchecked},
		{"crnor", bits, op(xlCrnor, 1, 2), r5(base | 1<<23), unchecked, unchecked},
		{"crandc", bits, op(xlCrandc, 0, 1), r5(base | 1<<23), unchecked, unchecked},
		{"crnand", bits, op(xlCrnand, 0, 6), r5(base), unchecked, unchecked},
		{"creqv", bits, op(xlCreqv, 1, 2), r5(base | 1<<23), unchecked, unchecked},
		{"crorc", bits, op(xlCrorc, 1, 2), r5(base | 1<<23), unchecked, unchecked},
		{"mcrf", with(^uint32(0), 0), []uint32{dform(opCmpi, 0, 3, 0), xForm{opXL, 5 << crShiftField, 0, 0, xlMcrf, 0}.word(), mfcr}, r5(0x80000800), unchecked, unchecked},
		{"mtcrf of fields 0 and 7", with(0x12345678, 0), []uint32{xForm{opX, 3, 0, 0, xMtcrf, 0}.word() | 0x81<<mtcrfShift, mfcr}, r5(0x10000008), unchecked, unchecked},
		{"isync is nothing", nil, one(xForm{opXL, 0, 0, 0, xlIsync, 0}.word()), nil, unchecked, unchecked},
		{"sync is nothing", nil, one(xForm{opX, 0, 0, 0, xSync, 0}.word()), nil, unchecked, unchecked},
		{"lwsync is nothing", nil, one(xForm{opX, 1, 0, 0, xSync, 0}.word()), nil, unchecked, unchecked},
		{"eieio, dcbf and dcbst are nothing", nil, []uint32{xForm{opX, 0, 0, 0, xEieio, 0}.word(), xForm{opX, 0, 4, 5, xDcbf, 0}.word(), xForm{opX, 0, 4, 5, xDcbst, 0}.word()}, nil, unchecked, unchecked},
	})
}

// The branches: a CTR loop, a call and its return through LR, a jump through CTR, a condition taken or not.
func TestBranches(t *testing.T) {
	li := func(r uint32, v int) uint32 { return dform(opAddi, r, 0, v) }
	inc := dform(opAddi, 5, 5, 1)
	bcWord := func(bo, bi uint32, off int) uint32 { return dform(opBc, bo, bi, off) }
	mtspr := func(rs, spr uint32) uint32 { return xForm{opX, rs, spr, 0, xMtspr, 0}.word() }
	mfspr := func(rd, spr uint32) uint32 { return xForm{opX, rd, spr, 0, xMfspr, 0}.word() }
	const bdnz, beq, bne, always = 16, 12, 4, 20
	check(t, []instructionCase{
		{"bdnz loops", nil, []uint32{li(3, 3), mtspr(3, sprCTR), inc, bcWord(bdnz, 0, -4)}, r5(3), unchecked, unchecked},
		{"beq taken", with(0, 0), []uint32{dform(opCmpi, 0, 3, 0), bcWord(beq, 2, 8), inc}, r5(0), unchecked, unchecked},
		{"bne not taken", with(0, 0), []uint32{dform(opCmpi, 0, 3, 0), bcWord(bne, 2, 8), inc}, r5(1), unchecked, unchecked},
		{"b skips", nil, []uint32{dform(opB, 0, 0, 8), inc}, r5(0), unchecked, unchecked},
		{"bl and blr return", nil, []uint32{dform(opB, 0, 0, 12) | linked, inc, dform(opB, 0, 0, 12), inc, xForm{opXL, always, 0, 0, xlBclr, 0}.word()}, r5(2), unchecked, unchecked},
		{"mflr gives the next word", nil, []uint32{dform(opB, 0, 0, 4) | linked, mfspr(5, sprLR)}, r5(testText + wordBytes), unchecked, unchecked},
		{"bctr", nil, []uint32{dform(opAddis, 3, 0, testText>>halfShift), dform(opOri, 3, 3, 20), mtspr(3, sprCTR), xForm{opXL, always, 0, 0, xlBcctr, 0}.word(), inc}, r5(0), unchecked, unchecked},
	})
}
