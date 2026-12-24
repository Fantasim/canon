package bindiff

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

// Snapshot is the reference of a reader that opens the files of a package's @reload values together, a C, Go or C++ snapshot (CODEGEN.md §5.11, §8a.12 CBR-14; ADR-0031 §5.2): binwire.Verdict's answer, file by file in the snapshot's order, with the one refusal such a reader has and binwire has not, `noEntry` at a ref into another of the values whose file lacks the key (BINARY.md §6, DECISIONS 688, 774). It holds a good file of each value.
type Snapshot struct {
	p      *ir.Package
	values []*ir.Value
	held   binwire.Held
	files  [][]byte
	keys   []map[string]bool // what each file's head holds, nil for a value that is no container
	good   []Result
}

// NewSnapshot is the reference of p's snapshot of values, in its order, given a good file of each and what the reader holds with none of them open (HeldOf). ErrNotGood for files such a reader refuses, or not one a value; ErrChained for values it cannot judge.
func NewSnapshot(p *ir.Package, values []*ir.Value, files [][]byte, held binwire.Held) (*Snapshot, error) {
	if p == nil || len(values) == 0 || len(files) != len(values) {
		return nil, fmt.Errorf(whyWrapText, ErrNotGood, fmt.Sprintf(whyCount, len(files), len(values)))
	}
	if name := chained(p, values); name != "" {
		return nil, fmt.Errorf(whyWrapText, ErrChained, name)
	}
	s := &Snapshot{p: p, values: values, held: held, files: make([][]byte, len(values)), keys: make([]map[string]bool, len(values)), good: make([]Result, len(values))}
	switch r, err := s.Reference(0, files); { // it holds no file yet, so it judges each of files
	case err != nil:
		return nil, err
	case !r.OK:
		return nil, fmt.Errorf(whyWrapText, ErrNotGood, r.Err)
	}
	for i, v := range values {
		var err error
		if s.good[i], _, err = verdict(p, v, files[i], binwire.Strict, held); err != nil {
			return nil, err
		}
		if s.keys[i], err = headKeys(v, files[i]); err != nil {
			return nil, err
		}
	}
	s.files = slices.Clone(files)
	return s, nil
}

// Reference is what the snapshot's reader answers a request for value i when the values' files are files, in their order: the head of each file is judged before a row of any, then the rows of each, a ref into another of the values naming a key that one's head holds, else `noEntry` where it is read; the first refusal is the whole answer, and names its file by its label; with none, value i's dump. A refusal binwire has not is marked Across.
func (s *Snapshot) Reference(i int, files [][]byte) (Result, error) {
	if i < 0 || i >= len(s.values) || len(files) != len(s.values) {
		return Result{}, fmt.Errorf(whyWrapText, ErrRequest, fmt.Sprintf(whyCount, len(files), len(s.values)))
	}
	alone, keys := slices.Clone(s.good), slices.Clone(s.keys)
	for k, file := range files {
		if s.kept(k, file) {
			continue
		}
		var inHead bool
		var err error
		if alone[k], inHead, err = s.head(k, file); err != nil || inHead {
			return alone[k], err
		}
		if keys[k], err = headKeys(s.values[k], file); err != nil {
			return Result{}, err
		}
	}
	return s.rows(i, files, alone, keys)
}

// kept reports file as the good one of value k.
func (s *Snapshot) kept(k int, file []byte) bool {
	return s.files[k] != nil && bytes.Equal(file, s.files[k])
}

// rows are the files' rows judged in the values' order: alone is each file's answer by itself, keys what each head holds. A good file is judged again only where the keys of another have changed.
func (s *Snapshot) rows(i int, files [][]byte, alone []Result, keys []map[string]bool) (Result, error) {
	held := maps.Clone(s.held)
	if held == nil {
		held = binwire.Held{}
	}
	same := true
	for k, v := range s.values {
		if ir.IsContainer(v) {
			held[s.p.Name+dot+v.Name] = keys[k]
		}
		same = same && maps.Equal(keys[k], s.keys[k])
	}
	for k, file := range files {
		if same && s.kept(k, file) {
			continue
		}
		if r, err := s.among(k, file, alone[k], held); err != nil || !r.OK {
			return r, err
		}
	}
	return alone[i], nil
}

// among is the answer on value k's file, alone by itself, of a reader that holds the other files' keys too: alone, or the refusal of an earlier ref whose key they lack. binwire, given those keys as closed ids, refuses it `unknownValue` at the same byte with the same arguments, where a snapshot's reader says `noEntry` (DECISIONS 688).
func (s *Snapshot) among(k int, file []byte, alone Result, held binwire.Held) (Result, error) {
	r, refusal, err := verdict(s.p, s.values[k], file, binwire.Strict, held)
	if err != nil || refusal == nil || refusal.Variant != unknownValue || r.Err == alone.Err {
		return r, err
	}
	site, _ := refusal.Args[siteArg].(string)
	key, _ := refusal.Args[keyArg].(string)
	text := diag.E8154.TextNoEntry(labelOf(s.values[k]), refusal.Offset, site, key)
	return Result{Err: escapeErr(text), Across: true, done: true}, nil
}

// head is binwire's answer on value k's file by itself, and whether it is its head that is refused: such a file is refused for the same reason with the first byte after its head turned, where any other is refused for its first chunk's checksum, which is checked before what the chunk holds (BINARY.md §6.2).
func (s *Snapshot) head(k int, file []byte) (Result, bool, error) {
	r, refusal, err := verdict(s.p, s.values[k], file, binwire.Strict, s.held)
	if err != nil || refusal == nil {
		return r, false, err
	}
	if len(file) < binwire.MinHeadBytes || u32(file, headSizeAt) >= len(file) {
		return r, true, nil
	}
	turned := slices.Clone(file)
	turned[u32(file, headSizeAt)] ^= 1
	_, refusal, err = verdict(s.p, s.values[k], turned, binwire.Strict, s.held)
	return r, refusal != nil && refusal.Variant != chunkChecksum, err
}

// Request is the line asking for value i of the snapshot, paths naming the file of each value in their order; ErrRequest when they are not one a value, or one is a path no line can carry.
func (s *Snapshot) Request(i int, paths []string) (Request, error) {
	if i < 0 || i >= len(s.values) || len(paths) != len(s.values) {
		return Request{}, fmt.Errorf(whyWrapText, ErrRequest, fmt.Sprintf(whyCount, len(paths), len(s.values)))
	}
	var with []string
	for k, path := range paths {
		if !carried(path) {
			return Request{}, fmt.Errorf(whyWrapText, ErrRequest, fmt.Sprintf(whyQuoted, path))
		}
		if k != i {
			with = append(with, s.values[k].Name+withMark+path)
		}
	}
	return Request{Value: s.values[i].Name, Path: paths[i], With: strings.Join(with, reqSep)}, nil
}
