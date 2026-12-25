package ppc

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"testing"
)

// The test programs' two segments, and the instruction encoders.
const (
	testText  = 0x10000
	testData  = 0x20000
	testRoom  = 256
	testLimit = 1 << 20
	testMem   = 1 << 24
)

// dform is an instruction with a 16-bit immediate; xform one of opcode 31 or 19; mform a rotate.
func dform(op, rd, ra uint32, imm int) uint32 {
	return op<<opShift | rd<<rdShift | ra<<raShift | uint32(imm)&immMask
}

// An xForm is the fields of an instruction of opcode 31 or 19, or of a rotate: rb is a rotate's count, xo its two mask bounds.
type xForm struct{ op, rd, ra, rb, xo, rc uint32 }

func (f xForm) word() uint32 {
	return f.op<<opShift | f.rd<<rdShift | f.ra<<raShift | f.rb<<rbShift | f.xo<<xoShift | f.rc
}

// bounds are a rotate's mask bounds mb and me in the field xo holds.
func bounds(mb, me uint32) uint32 { return mb<<(mbShift-xoShift) | me }

// An image is what testImage makes: code at testText, data writable at testData, the machine and byte order of its
// header, and more program headers.
type image struct {
	code    []uint32
	data    []byte
	machine elf.Machine
	order   binary.ByteOrder
	extra   []elf.Prog32
}

// testImage is a static ELF32 executable of i.
func testImage(t testing.TB, i image) []byte {
	t.Helper()
	text := make([]byte, 0, len(i.code)*wordBytes)
	for _, w := range i.code {
		text = binary.BigEndian.AppendUint32(text, w)
	}
	const header, entry = 52, 32
	progs := append([]elf.Prog32{
		{Type: uint32(elf.PT_LOAD), Vaddr: testText, Filesz: uint32(len(text)), Memsz: uint32(len(text)), Flags: uint32(elf.PF_R | elf.PF_X)},
		{Type: uint32(elf.PT_LOAD), Vaddr: testData, Filesz: uint32(len(i.data)), Memsz: testRoom, Flags: uint32(elf.PF_R | elf.PF_W)},
	}, i.extra...)
	at := uint32(header + entry*len(progs))
	progs[0].Off, progs[1].Off = at, at+uint32(len(text))
	ident := [elf.EI_NIDENT]byte{0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS32), byte(elf.ELFDATA2MSB), byte(elf.EV_CURRENT)}
	if i.order == binary.LittleEndian {
		ident[elf.EI_DATA] = byte(elf.ELFDATA2LSB)
	}
	var b bytes.Buffer
	h := elf.Header32{
		Ident: ident, Type: uint16(elf.ET_EXEC), Machine: uint16(i.machine), Version: 1, Entry: testText,
		Phoff: header, Ehsize: header, Phentsize: entry, Phnum: uint16(len(progs)),
	}
	for _, part := range []any{h, progs} {
		if err := binary.Write(&b, i.order, part); err != nil {
			t.Fatal(err)
		}
	}
	b.Write(text)
	b.Write(i.data)
	return b.Bytes()
}

// testProgram is the loaded image of code and data.
func testProgram(t testing.TB, code []uint32, data []byte) *Program {
	t.Helper()
	p, err := Load(testImage(t, image{code: code, data: data, machine: elf.EM_PPC, order: binary.BigEndian}))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// ran runs code from the registers of set until it falls past its last word, and gives the machine and its error.
func ran(t testing.TB, set map[int]uint32, data []byte, code ...uint32) (*machine, error) {
	t.Helper()
	m, err := testProgram(t, code, data).machine(Config{Memory: testMem, Steps: testLimit})
	if err != nil {
		t.Fatal(err)
	}
	for r, v := range set { //canon:unordered each register is set alone
		m.r[r] = v
	}
	end := uint32(testText + len(code)*wordBytes)
	for m.pc != end && m.err == nil {
		m.step()
	}
	return m, m.err
}
