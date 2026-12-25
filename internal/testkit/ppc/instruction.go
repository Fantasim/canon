package ppc

import "fmt"

// instruction is one instruction word.
type instruction uint32

func (i instruction) op() uint32 { return uint32(i) >> opShift }
func (i instruction) rd() uint32 { return uint32(i) >> rdShift & fieldMask }
func (i instruction) ra() uint32 { return uint32(i) >> raShift & fieldMask }
func (i instruction) rb() uint32 { return uint32(i) >> rbShift & fieldMask }

// mb and me are a rotate's mask bounds; xo the extended opcode of opcodes 19 and 31.
func (i instruction) mb() uint32 { return uint32(i) >> mbShift & fieldMask }
func (i instruction) me() uint32 { return uint32(i) >> meShift & fieldMask }
func (i instruction) xo() uint32 { return uint32(i) >> xoShift & xoMask }

// uimm is the 16-bit immediate, simm the same sign extended.
func (i instruction) uimm() uint32 { return uint32(i) & immMask }
func (i instruction) simm() uint32 { return extend(uint32(i), halfWidth) }

// rc reports the record bit, which sets CR field 0; lk the link bit of a branch, aa its absolute bit.
func (i instruction) rc() bool { return uint32(i)&record != 0 }
func (i instruction) lk() bool { return uint32(i)&linked != 0 }
func (i instruction) aa() bool { return uint32(i)&absolute != 0 }

// mnemonics name the instructions a compiler for powerpc could emit that this interpreter does not run.
var mnemonics = map[uint32]string{
	opTwi: "twi", opLfs: "lfs", opLfsu: "lfsu", opLfd: "lfd", opLfdu: "lfdu",
	opStfs: "stfs", opStfsu: "stfsu", opStfd: "stfd", opStfdu: "stfdu",
	opFloatSingle: nameFloat, opFloatDouble: nameFloat,
}

// mnemonic is in's name, or its opcode numbers.
func mnemonic(in instruction) string {
	if name, ok := mnemonics[in.op()]; ok {
		return name
	}
	if in.op() == opX || in.op() == opXL {
		return fmt.Sprintf("%s %d extended %d", nameOpcode, in.op(), in.xo())
	}
	return fmt.Sprintf("%s %d", nameOpcode, in.op())
}
