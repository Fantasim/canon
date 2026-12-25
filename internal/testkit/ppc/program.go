package ppc

import (
	"bytes"
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"
)

// A Program is a loaded executable: its segments, its entry and the functions its symbols name. Run does not change it.
type Program struct {
	segs  []region
	entry uint32
	funcs []function
}

// function is a symbol of the file, by which a failed run names where it stopped.
type function struct {
	at, size uint32
	name     string
}

// Load reads data, a static big-endian ELF32 PowerPC executable.
func Load(data []byte) (*Program, error) {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrProgram, err)
	}
	if f.Class != elf.ELFCLASS32 || f.ByteOrder != binary.ByteOrder(binary.BigEndian) || f.Machine != elf.EM_PPC || f.Type != elf.ET_EXEC {
		return nil, fmt.Errorf("%w: %v %v %v %v", ErrProgram, f.Class, f.Data, f.Machine, f.Type)
	}
	if f.Entry > math.MaxUint32 {
		return nil, fmt.Errorf("%w: entry %#x", ErrProgram, f.Entry)
	}
	p := &Program{entry: uint32(f.Entry), funcs: functions(f)}
	for _, h := range f.Progs {
		if err := p.segment(h); err != nil {
			return nil, err
		}
	}
	if len(p.segs) == 0 {
		return nil, fmt.Errorf("%w: no segment to load", ErrProgram)
	}
	return p, nil
}

// segment keeps h when it is loaded, refusing a file that needs a loader.
func (p *Program) segment(h *elf.Prog) error {
	switch h.Type {
	case elf.PT_INTERP, elf.PT_DYNAMIC:
		return fmt.Errorf("%w: it is not static", ErrProgram)
	case elf.PT_LOAD:
	default:
		return nil
	}
	if h.Filesz > h.Memsz || h.Memsz > maxSegment || h.Vaddr > stackTop-stackBytes-maxSegment {
		return fmt.Errorf("%w: a segment at %#x of %d bytes", ErrProgram, h.Vaddr, h.Memsz)
	}
	data := make([]byte, h.Memsz)
	if _, err := io.ReadFull(h.Open(), data[:h.Filesz]); err != nil {
		return fmt.Errorf("%w: %w", ErrProgram, err)
	}
	p.segs = append(p.segs, region{base: uint32(h.Vaddr), data: data, write: h.Flags&elf.PF_W != 0, exec: h.Flags&elf.PF_X != 0})
	return nil
}

// functions are the file's function symbols by address, none when it was stripped.
func functions(f *elf.File) []function {
	syms, err := f.Symbols()
	if err != nil {
		return nil
	}
	var out []function
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) == elf.STT_FUNC && s.Value <= math.MaxUint32 && s.Size <= math.MaxUint32 {
			out = append(out, function{uint32(s.Value), uint32(s.Size), s.Name})
		}
	}
	slices.SortFunc(out, func(a, b function) int { return cmp.Compare(a.at, b.at) })
	return out
}

// where names the function holding pc, or nothing.
func (p *Program) where(pc uint32) string {
	i, found := slices.BinarySearchFunc(p.funcs, pc, func(f function, at uint32) int { return cmp.Compare(f.at, at) })
	if !found {
		i--
	}
	if i < 0 || pc-p.funcs[i].at >= p.funcs[i].size {
		return ""
	}
	return " in " + p.funcs[i].name
}
