package ppc

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
)

// calls are the system calls, by number: each reads its arguments from r3 on and leaves its answer in r3.
var calls = map[uint32]func(m *machine){
	sysExit:  callExit,
	sysRead:  callRead,
	sysWrite: callWrite,
	sysOpen:  callOpen,
	sysClose: callClose,
	sysLseek: callSeek,
	sysBrk:   callBrk,
}

func systemCall(m *machine, in instruction) {
	if uint32(in) != scWord {
		m.unknown(in, nameReserved)
		return
	}
	call, ok := calls[m.r[sysNumReg]]
	if !ok {
		m.fail(fmt.Errorf("%w system call %d", errUnknown, m.r[sysNumReg]))
		return
	}
	call(m)
}

func (m *machine) failRegister(spr uint32) {
	m.fail(fmt.Errorf("%w special register %d", errUnknown, spr))
}

// callExit ends the run with the low byte of r3, all that a parent process is given.
func callExit(m *machine) { m.exit, m.done = int(m.r[sysRetReg]&exitMask), true }

// callRead fills the buffer r4 of r5 bytes from the file r3, giving 0 at its end.
func callRead(m *machine) {
	fd, buf, n := m.r[sysRetReg], m.r[sysArg2], m.r[sysArg3]
	var src io.Reader
	switch f, ok := m.files[fd]; {
	case fd == fdStdin:
		src = m.cfg.Stdin
	case ok:
		src = f
	default:
		m.r[sysRetReg] = sysFail
		return
	}
	to := m.access(buf, n, true)
	if m.err != nil || src == nil {
		m.r[sysRetReg] = 0
		return
	}
	got, err := src.Read(to)
	if err != nil && !errors.Is(err, io.EOF) {
		m.fail(fmt.Errorf("read: %w", err))
	}
	m.r[sysRetReg] = 0
	if got > 0 && got <= math.MaxInt32 {
		m.r[sysRetReg] = uint32(got)
	}
}

// callWrite writes the r5 bytes at r4 to standard output or standard error.
func callWrite(m *machine) {
	var to io.Writer
	switch m.r[sysRetReg] {
	case fdStdout:
		to = m.cfg.Stdout
	case fdStderr:
		to = m.cfg.Stderr
	default:
		m.r[sysRetReg] = sysFail
		return
	}
	from := m.access(m.r[sysArg2], m.r[sysArg3], false)
	if m.err == nil && to != nil {
		if _, err := to.Write(from); err != nil {
			m.fail(fmt.Errorf("write: %w", err))
		}
	}
	m.r[sysRetReg] = m.r[sysArg3]
}

// callOpen opens the NUL-terminated name at r3 for reading, whatever its flags.
func callOpen(m *machine) {
	name, ok := m.cString(m.r[sysRetReg])
	m.r[sysRetReg] = sysFail
	if !ok || m.cfg.Open == nil {
		return
	}
	f, err := m.cfg.Open(name)
	if err != nil {
		return
	}
	m.files[m.nextFd] = f
	m.r[sysRetReg] = m.nextFd
	m.nextFd++
}

// cString is the NUL-terminated string at addr, false when it is longer than maxPathSize or leaves memory.
func (m *machine) cString(addr uint32) (string, bool) {
	var b bytes.Buffer
	for range maxPathSize {
		c := m.access(addr, byteBytes, false)[0]
		if m.err != nil {
			return "", false
		}
		if c == 0 {
			return b.String(), true
		}
		b.WriteByte(c)
		addr++
	}
	return "", false
}

func callClose(m *machine) {
	f, ok := m.files[m.r[sysRetReg]]
	delete(m.files, m.r[sysRetReg])
	m.r[sysRetReg] = sysFail
	if ok && f.Close() == nil {
		m.r[sysRetReg] = 0
	}
}

// callSeek moves file r3 to the offset r4, from the place r5.
func callSeek(m *machine) {
	f, ok := m.files[m.r[sysRetReg]]
	if !ok {
		m.r[sysRetReg] = sysFail
		return
	}
	by := int64(m.r[sysArg2])
	if negative(m.r[sysArg2]) {
		by -= 1 << wordBits
	}
	at, err := f.Seek(by, int(m.r[sysArg3]))
	if err != nil || at < 0 || at > math.MaxInt32 {
		m.r[sysRetReg] = sysFail
		return
	}
	m.r[sysRetReg] = uint32(at)
}

// callBrk moves the end of the heap to r3 and gives where it is: unchanged for 0, or past the memory limit.
func callBrk(m *machine) {
	want := m.r[sysRetReg]
	if want >= m.heap.base && int(want-m.heap.base) <= m.heapMax {
		if n := int(want - m.heap.base); n > len(m.heap.data) {
			m.heap.data = append(m.heap.data, make([]byte, n-len(m.heap.data))...)
		} else {
			m.heap.data = m.heap.data[:n]
		}
		m.brk = want
	}
	m.r[sysRetReg] = m.brk
}
