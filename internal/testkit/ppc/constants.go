package ppc

// The layout of a run's address space: the heap starts at the first multiple of pageBytes past the segments, the stack
// ends at stackTop and holds stackBytes, below which the caller's memory limit leaves room for the heap.
const (
	pageBytes  = 1 << 12
	stackTop   = 0x7fff0000
	stackBytes = 1 << 23
	// stackFrame is what stands above the first stack pointer: the back chain and the link register's word.
	stackFrame = 16
	wordBytes  = 4
	halfBytes  = 2
	byteBytes  = 1
	regCount   = 32
	// The widths of the signed numbers an instruction holds or loads, in bits, and the sign bit of a word.
	byteWidth   = 8
	halfWidth   = 16
	branchWidth = 26
	signBit     = 1 << 31
	// maxSegment bounds the bytes a segment may ask for.
	maxSegment = 1 << 28
)

// The fields of an instruction word, as shifts from the least significant bit.
const (
	opShift   = 26
	rdShift   = 21
	raShift   = 16
	rbShift   = 11
	mbShift   = 6
	meShift   = 1
	xoShift   = 1
	fieldMask = 31
	xoMask    = 0x3ff
	immMask   = 0xffff
	liMask    = 0x03fffffc
	bdMask    = 0xfffc
	absolute  = 2
	linked    = 1
	record    = 1
	xoCount   = xoMask + 1
	opCount   = 64
)

// The condition register: a field of four bits each for less, greater, equal and summary overflow.
const (
	crFields    = 8
	crFieldBits = 4
	crFieldMask = 0xf
	crLess      = 8
	crGreater   = 4
	crEqual     = 2
	wordBits    = 32
	topBit      = wordBits - 1
	// crFieldTop is the shift of field 0, crBitTop of bit 0: the register is numbered from the most significant end.
	crFieldTop = wordBits - crFieldBits
	// mfocrf is the bit that makes mfcr the one-field form.
	mfocrf = 1 << 20
	// The reserved bits of an instruction: a compare's second field bit, mtcrf's two, and whole fields.
	cmpReserved   = 2 << rdShift
	mtcrfReserved = 1<<20 | 1<<11
	rdLowReserved = 3 << rdShift
	raLowReserved = 3 << raShift
	raReserved    = fieldMask << raShift
	rbReserved    = fieldMask << rbShift
	// The reserved bits of bclr, bcctr, sync (L's low bit aside: lwsync) and an X-form naming no register, and sc's one word.
	branchReserved = 7 << 13
	syncLow        = 1 << 21
	syncReserved   = rdReserved&^syncLow | raReserved | rbReserved
	noRegReserved  = rdReserved | raReserved | rbReserved
	rdReserved     = fieldMask << rdShift
	scWord         = opSc<<opShift | 2
	// crShiftField divides a CR bit number into its field.
	crShiftField = 2
)

// The options of a conditional branch's BO field.
const (
	boNoTest     = 16
	boNoDecr     = 4
	boCtrZero    = 2
	boValueShift = 3
)

// Primary opcodes.
const (
	opTwi      = 3
	opMulli    = 7
	opSubfic   = 8
	opCmpli    = 10
	opCmpi     = 11
	opAddic    = 12
	opAddicRec = 13
	opAddi     = 14
	opAddis    = 15
	opBc       = 16
	opSc       = 17
	opB        = 18
	opXL       = 19
	opRlwimi   = 20
	opRlwinm   = 21
	opRlwnm    = 23
	opOri      = 24
	opOris     = 25
	opXori     = 26
	opXoris    = 27
	opAndi     = 28
	opAndis    = 29
	opX        = 31
	opLwz      = 32
	opLwzu     = 33
	opLbz      = 34
	opLbzu     = 35
	opStw      = 36
	opStwu     = 37
	opStb      = 38
	opStbu     = 39
	opLhz      = 40
	opLhzu     = 41
	opLha      = 42
	opLhau     = 43
	opSth      = 44
	opSthu     = 45
	opLmw      = 46
	opStmw     = 47
	// The floating-point ones, which are named and not run: four loads, four stores, two groups of arithmetic.
	opLfs         = 48
	opLfsu        = 49
	opLfd         = 50
	opLfdu        = 51
	opStfs        = 52
	opStfsu       = 53
	opStfd        = 54
	opStfdu       = 55
	opFloatSingle = 59
	opFloatDouble = 63
)

// Extended opcodes of opcode 19.
const (
	xlMcrf   = 0
	xlBclr   = 16
	xlCrnor  = 33
	xlCrandc = 129
	xlIsync  = 150
	xlCrxor  = 193
	xlCrnand = 225
	xlCrand  = 257
	xlCreqv  = 289
	xlCrorc  = 417
	xlCror   = 449
	xlBcctr  = 528
)

// Extended opcodes of opcode 31.
const (
	xCmp    = 0
	xTw     = 4
	xSubfc  = 8
	xAddc   = 10
	xMulhwu = 11
	// xIsel is the low five bits of every isel.
	xIsel   = 15
	xMfcr   = 19
	xLwzx   = 23
	xSlw    = 24
	xCntlzw = 26
	xAnd    = 28
	xCmpl   = 32
	xSubf   = 40
	xDcbst  = 54
	xLwzux  = 55
	xAndc   = 60
	xMulhw  = 75
	xDcbf   = 86
	xLbzx   = 87
	xNeg    = 104
	xLbzux  = 119
	xNor    = 124
	xSubfe  = 136
	xAdde   = 138
	xMtcrf  = 144
	xStwx   = 151
	xStwux  = 183
	xSubfze = 200
	xAddze  = 202
	xStbx   = 215
	xSubfme = 232
	xAddme  = 234
	xMullw  = 235
	xDcbtst = 246
	xStbux  = 247
	xAdd    = 266
	xDcbt   = 278
	xLhzx   = 279
	xEqv    = 284
	xLhzux  = 311
	xXor    = 316
	xMfspr  = 339
	xLhax   = 343
	xLhaux  = 375
	xSthx   = 407
	xOrc    = 412
	xSthux  = 439
	xOr     = 444
	xDivwu  = 459
	xMtspr  = 467
	xNand   = 476
	xDivw   = 491
	xLwbrx  = 534
	xSrw    = 536
	xSync   = 598
	xStwbrx = 662
	xLhbrx  = 790
	xSraw   = 792
	xSrawi  = 824
	xEieio  = 854
	xSthbrx = 918
	xExtsh  = 922
	xExtsb  = 954
)

// Special registers, and the bits of a shift amount register that hold it.
const (
	sprLR     = 8
	sprCTR    = 9
	sprHalf   = 5
	shiftMask = 63
	halfShift = 16
	// isetShift puts isel's condition bit, the high five bits of its extended opcode, in place.
	isetShift = 5
	// mtcrfShift is the shift of mtcrf's eight-bit field mask.
	mtcrfShift = 12
)

// System calls of 32-bit PowerPC Linux; sysFail is -1 as a register.
const (
	sysExit  = 1
	sysRead  = 3
	sysWrite = 4
	sysOpen  = 5
	sysClose = 6
	sysLseek = 19
	sysBrk   = 45

	sysFail     = 0xffffffff
	firstFd     = 3
	fdStdin     = 0
	fdStdout    = 1
	fdStderr    = 2
	sysNumReg   = 0
	sysRetReg   = 3
	sysArg2     = 4
	sysArg3     = 5
	maxPathSize = 4096
	exitMask    = 0xff
)

// SmallTable is the flag that gives the runtime its small checksum table (canon_c_bin.c).
const SmallTable = "-DCANON_BIN_CRC_SMALL"

// The build of a program: its tools, flags and files.
const (
	linkerProgram = "ld.lld"
	powerpcRow    = "freestanding clang powerpc"
	softFloat     = "-msoft-float"
	undefineLinux = "-U__linux__"
	systemInclude = "-isystem"
	optimised     = "-O2"
	unoptimised   = "-O0"
	sized         = "-Os"
	smallName     = "small table"
	outputFlag    = "-o"
	libcDir       = "libc"
	includeDir    = "include"
	libcSource    = "libc.c"
	dirPerm       = 0o755
	filePerm      = 0o644

	noLinkerMsg = "not on PATH: ld.lld"
	noRowMsg    = "clang cannot build for powerpc"
)

// linkFlags make a static executable of the interpreter's architecture, entered at _start.
var linkFlags = []string{"-m", "elf32ppc", "-static", "--image-base=0x100000", "-e", "_start"}

// What an unknown word is called when it has a mnemonic.
const (
	nameTrap   = "trap"
	nameFloat  = "a floating-point instruction"
	nameOpcode = "opcode"
	// nameReserved and nameMultiple are invalid forms, refused.
	nameReserved = "with a reserved bit set"
	nameMultiple = "lmw of its own base register, or of rA 0"
)
