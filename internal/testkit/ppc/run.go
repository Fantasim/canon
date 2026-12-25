package ppc

import (
	"errors"
	"fmt"
	"io"
)

// Config is what a run is given. A nil reader is at its end, a nil writer drops what it is given, and a nil Open
// opens nothing. Memory bounds the segments, the stack and the heap together; Steps the instructions executed.
type Config struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// Open opens a file the program asks for by name, for reading.
	Open   func(name string) (File, error)
	Memory int
	Steps  uint64
}

// A File is a file a program reads.
type File interface {
	io.ReadSeeker
	io.Closer
}

// Result is how a run that ended by itself ended.
type Result struct {
	Exit  int
	Steps uint64
}

// machine is the state of one run.
type machine struct {
	r               [regCount]uint32
	pc, next        uint32
	lr, ctr, cr, ca uint32
	segs            []region
	heap, stack     region
	// text is the executable segment last fetched from, which starts on a word boundary or none is used.
	text    region
	heapMax int
	// brk is the end of the heap.
	brk    uint32
	cfg    Config
	files  map[uint32]File
	nextFd uint32
	exit   int
	done   bool
	steps  uint64
	err    error
}

// Run runs the program from its entry until it exits. An error is a fault, an unknown instruction, the step limit or
// a failed stream of cfg; the steps taken are given in every case.
func (p *Program) Run(cfg Config) (Result, error) {
	m, err := p.machine(cfg)
	if err != nil {
		return Result{}, err
	}
	defer m.close()
	for !m.done {
		m.step()
		if m.err != nil {
			return Result{Steps: m.steps}, fmt.Errorf("%w at %#08x%s after %d steps", m.err, m.pc, p.where(m.pc), m.steps)
		}
	}
	return Result{Exit: m.exit, Steps: m.steps}, nil
}

// machine is a run's state before its first instruction.
func (p *Program) machine(cfg Config) (*machine, error) {
	m := &machine{pc: p.entry, cfg: cfg, files: map[uint32]File{}, nextFd: firstFd}
	var end, used uint64
	for _, s := range p.segs {
		s.data = append([]byte(nil), s.data...)
		m.segs = append(m.segs, s)
		end = max(end, uint64(s.base)+uint64(len(s.data)))
		used += uint64(len(s.data))
	}
	if int64(used)+stackBytes > int64(cfg.Memory) {
		return nil, fmt.Errorf("%w: %d bytes for %d of segments and a stack of %d", errConfig, cfg.Memory, used, stackBytes)
	}
	m.heapMax = cfg.Memory - stackBytes - int(used)
	m.heap = region{base: uint32((end + pageBytes - 1) / pageBytes * pageBytes), write: true}
	m.brk = m.heap.base
	m.stack = region{base: stackTop - stackBytes, data: make([]byte, stackBytes), write: true}
	m.r[1] = stackTop - stackFrame
	return m, nil
}

// step executes one instruction.
func (m *machine) step() {
	if m.steps >= m.cfg.Steps {
		m.fail(errSteps)
		return
	}
	in := m.fetch()
	if m.err != nil {
		return
	}
	m.steps++
	m.next = m.pc + wordBytes
	if h := primary[in.op()]; h != nil {
		h(m, in)
	} else {
		m.unknown(in, "")
	}
	if m.err == nil {
		m.pc = m.next
	}
}

// fail keeps the first error of the run.
func (m *machine) fail(err error) {
	if m.err == nil {
		m.err = err
	}
}

// unknown fails the run at in, which has name when it has a mnemonic.
func (m *machine) unknown(in instruction, name string) {
	if name == "" {
		name = mnemonic(in)
	}
	m.fail(fmt.Errorf("%w instruction %s (word %#08x)", errUnknown, name, uint32(in)))
}

func (m *machine) close() {
	for _, f := range m.files {
		if err := f.Close(); err != nil && !errors.Is(err, io.EOF) {
			m.fail(err)
		}
	}
}
