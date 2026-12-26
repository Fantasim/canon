package ppc

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

// wantError fails t unless err is want and says text.
func wantError(t *testing.T, err, want error, text string) {
	t.Helper()
	if !errors.Is(err, want) || !strings.Contains(err.Error(), text) {
		t.Errorf("err = %v, want %v saying %q", err, want, text)
	}
}

// ADR-0031 §9.2 BE-RUN: what the interpreter does not know stops the run, named with its address.
func TestRefusals(t *testing.T) {
	li := func(r uint32, v int) uint32 { return dform(opAddi, r, 0, v) }
	sc := uint32(opSc)<<opShift | 2
	for _, c := range []struct {
		name string
		code []uint32
		want error
		text string
	}{
		{"a float load", []uint32{dform(50, 1, 1, 0)}, errUnknown, "instruction lfd"},
		{"an unassigned opcode", []uint32{0}, errUnknown, "opcode 0"},
		{"an unassigned extended opcode", []uint32{xForm{opX, 1, 2, 3, 1000, 0}.word()}, errUnknown, "opcode 31 extended 1000"},
		{"an overflow form", []uint32{xForm{opX, 1, 2, 3, xAdd + 512, 0}.word()}, errUnknown, "extended 778"},
		{"a trap", []uint32{dform(opTwi, 31, 0, 0)}, errUnknown, "twi"},
		{"tw", []uint32{xForm{opX, 31, 0, 0, xTw, 0}.word()}, errUnknown, "instruction trap"},
		{"a 64-bit compare", []uint32{dform(opCmpi, 1, 3, 0)}, errUnknown, "64-bit"},
		{"a special register", []uint32{xForm{opX, 3, 12, 8, xMfspr, 0}.word()}, errUnknown, "special register 268"},
		{"mfocrf", []uint32{xForm{opX, 3, 0, 0, xMfcr, 0}.word() | mfocrf}, errUnknown, "mfocrf"},
		{"bcctr that counts CTR", []uint32{xForm{opXL, 0, 0, 0, xlBcctr, 0}.word()}, errUnknown, "bcctr"},
		{"an update form with rA 0", []uint32{dform(opLwzu, 3, 0, 0)}, errUnknown, "update form"},
		{"lwzx with Rc", []uint32{xForm{opX, 3, 4, 5, xLwzx, record}.word()}, errUnknown, "reserved bit"},
		{"cmpw with Rc", []uint32{xForm{opX, 0, 4, 5, xCmp, record}.word()}, errUnknown, "reserved bit"},
		{"a compare's reserved bit", []uint32{dform(opCmpi, 2, 3, 0)}, errUnknown, "reserved bit"},
		{"isel with Rc", []uint32{xForm{opX, 3, 4, 5, xIsel, record}.word()}, errUnknown, "reserved bit"},
		{"neg with an rB", []uint32{xForm{opX, 3, 4, 5, xNeg, 0}.word()}, errUnknown, "reserved bit"},
		{"a CR operation with LK", []uint32{xForm{opXL, 0, 0, 0, xlCrxor, record}.word()}, errUnknown, "reserved bit"},
		{"bclr's reserved bits", []uint32{xForm{opXL, 20, 0, 4, xlBclr, 0}.word()}, errUnknown, "reserved bit"},
		{"bcctr's reserved bits", []uint32{xForm{opXL, 20, 0, 16, xlBcctr, 0}.word()}, errUnknown, "reserved bit"},
		{"isync with a register", []uint32{xForm{opXL, 0, 1, 0, xlIsync, 0}.word()}, errUnknown, "reserved bit"},
		{"sync's reserved field", []uint32{xForm{opX, 4, 0, 0, xSync, 0}.word()}, errUnknown, "reserved bit"},
		{"sync with L=3", []uint32{xForm{opX, 3, 0, 0, xSync, 0}.word()}, errUnknown, "reserved bit"},
		{"sync with a register", []uint32{xForm{opX, 0, 0, 1, xSync, 0}.word()}, errUnknown, "reserved bit"},
		{"eieio with a register", []uint32{xForm{opX, 1, 0, 0, xEieio, 0}.word()}, errUnknown, "reserved bit"},
		{"dcbf with an rD", []uint32{xForm{opX, 1, 0, 3, xDcbf, 0}.word()}, errUnknown, "reserved bit"},
		{"dcbst with an rD", []uint32{xForm{opX, 16, 0, 3, xDcbst, 0}.word()}, errUnknown, "reserved bit"},
		{"sc with a level", []uint32{li(0, sysExit), sc | 1<<5}, errUnknown, "reserved bit"},
		{"sc without its bit", []uint32{li(0, sysExit), sc &^ 2}, errUnknown, "reserved bit"},
		{"lmw over its base", []uint32{dform(opLmw, 3, 4, 0)}, errUnknown, "its own base register"},
		{"lmw with rA 0", []uint32{dform(opLmw, 30, 0, 0)}, errUnknown, "rA 0"},
		{"a write longer than memory", []uint32{li(0, sysWrite), li(3, fdStdout), li(4, 16), li(5, -1), sc}, ErrFault, "a read of 4294967295 bytes at 0x00000010"},
		{"a read longer than memory", []uint32{li(0, sysRead), li(3, fdStdin), li(4, 16), li(5, -1), sc}, ErrFault, "a write of 4294967295 bytes at 0x00000010"},
		{"a system call", []uint32{li(0, 999), sc}, errUnknown, "system call 999"},
		{"a read outside memory", []uint32{li(3, 16), dform(opLwz, 4, 3, 0)}, ErrFault, "a read of 4 bytes at 0x00000010"},
		{"a write to the text", []uint32{dform(opAddis, 3, 0, 1), dform(opStw, 4, 3, 0)}, ErrFault, "a write"},
		{"a read across a segment's end", []uint32{dform(opAddis, 3, 0, 2), dform(opLwz, 4, 3, testRoom-1)}, ErrFault, "a read"},
		{"a fetch outside", []uint32{dform(opB, 0, 0, 0x100)}, ErrFault, "fetch"},
		{"the step limit", []uint32{dform(opB, 0, 0, 0)}, errSteps, "after 1048576 steps"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := testProgram(t, c.code, nil).Run(Config{Memory: testMem, Steps: testLimit})
			wantError(t, err, c.want, c.text)
			if !strings.Contains(err.Error(), "at 0x0001") {
				t.Errorf("no address: %v", err)
			}
		})
	}
}

// Load takes a static big-endian ELF32 PowerPC executable alone, and Run a Config that holds it.
func TestLoadRefusals(t *testing.T) {
	code := []uint32{0}
	for _, c := range []struct {
		name string
		file []byte
	}{
		{"not an ELF", []byte("hello")},
		{"another machine", testImage(t, image{code: code, machine: elf.EM_ARM, order: binary.BigEndian})},
		{"little-endian", testImage(t, image{code: code, machine: elf.EM_PPC, order: binary.LittleEndian})},
		{"dynamic", testImage(t, image{code: code, machine: elf.EM_PPC, order: binary.BigEndian, extra: []elf.Prog32{{Type: uint32(elf.PT_DYNAMIC)}}})},
		{"a segment past the stack", testImage(t, image{code: code, machine: elf.EM_PPC, order: binary.BigEndian, extra: []elf.Prog32{{Type: uint32(elf.PT_LOAD), Vaddr: stackTop - stackBytes, Memsz: 8}}})},
		{"truncated", testImage(t, image{code: code, machine: elf.EM_PPC, order: binary.BigEndian})[:60]},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Load(c.file)
			wantError(t, err, ErrProgram, "")
		})
	}
	_, err := testProgram(t, code, nil).Run(Config{Memory: 1, Steps: 1})
	wantError(t, err, errConfig, "")
}

// named is a File over bytes, counting its closing.
type named struct {
	*bytes.Reader
	closed *int
}

func (n named) Close() error { *n.closed++; return nil }

// The system calls: standard input and output, a file opened by name, sought and closed, the heap's end, and the exit.
func TestSystemCalls(t *testing.T) {
	li := func(r uint32, v int) uint32 { return dform(opAddi, r, 0, v) }
	lis := func(r uint32, v int) uint32 { return dform(opAddis, r, 0, v) }
	mr := func(to, from uint32) uint32 { return xForm{opX, from, to, from, xOr, 0}.word() }
	sc := uint32(opSc)<<opShift | 2
	call := func(number, a int, rest ...uint32) []uint32 {
		return append(append([]uint32{li(0, number), li(3, a)}, rest...), sc)
	}
	buffer := []uint32{lis(4, testData>>halfShift), dform(opOri, 4, 4, 16)}
	var code []uint32
	add := func(words []uint32) { code = append(code, words...) }
	add(call(sysRead, fdStdin, append(buffer, li(5, 8))...))
	add([]uint32{mr(6, 3)}) // 2 bytes were read
	add(call(sysWrite, fdStdout, append(buffer, mr(5, 6))...))
	add([]uint32{li(0, sysOpen), lis(3, testData>>halfShift), sc, mr(30, 3)})
	add([]uint32{li(0, sysLseek), mr(3, 30), li(4, 1), li(5, 0), sc})
	add([]uint32{li(0, sysRead), mr(3, 30), lis(4, testData>>halfShift), dform(opOri, 4, 4, 32), li(5, 8), sc, mr(6, 3)})
	add([]uint32{li(0, sysWrite), li(3, fdStderr), lis(4, testData>>halfShift), dform(opOri, 4, 4, 32), mr(5, 6), sc})
	add([]uint32{li(0, sysClose), mr(3, 30), sc})
	add([]uint32{li(0, sysBrk), li(3, 0), sc, mr(29, 3), dform(opAddi, 3, 29, 64), li(0, sysBrk), sc, dform(opStw, 3, 29, 0)})
	add([]uint32{li(0, sysBrk), li(3, -1), sc, mr(28, 3)}) // past the limit: unchanged
	add([]uint32{xForm{opX, 31, 29, 28, xSubf, 0}.word(), li(0, sysExit), mr(3, 31), sc})
	p := testProgram(t, code, append([]byte("name\x00"), 0))
	var out, errOut bytes.Buffer
	closed := 0
	res, err := p.Run(Config{
		Stdin: strings.NewReader("ab"), Stdout: &out, Stderr: &errOut, Memory: testMem, Steps: testLimit,
		Open: func(name string) (File, error) {
			if name != "name" {
				return nil, io.EOF
			}
			return named{bytes.NewReader([]byte("xyz")), &closed}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != "ab" || errOut.String() != "yz" || closed != 1 || res.Exit != 64 || res.Steps == 0 {
		t.Errorf("stdout %q, stderr %q, %d closed, exit %d", out.String(), errOut.String(), closed, res.Exit)
	}
}
