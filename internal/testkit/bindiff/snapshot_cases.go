package bindiff

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/types"
)

// SnapshotCase is one opening of a snapshot, a file or two of it damaged: what it is called, the value asked for, and the file of each value, in the snapshot's order.
type SnapshotCase struct {
	Name  string
	Value int
	Files [][]byte
}

// Cases are, for each value of the snapshot, its good files; then, in place of the value's own, the strict cases of Hostile, mutants mutants (Mutants), and one file for each string and each integer of one byte of its rows, every ref's key among them wherever it stands, changed for another; then the files of the value and of the next one damaged at once: both in their heads, both in their rows, or the first in its rows and the second in its head, which is read before them.
func (s *Snapshot) Cases(mutants int) ([]SnapshotCase, error) {
	var out []SnapshotCase
	for i, v := range s.values {
		alone, err := s.damagedAlone(i, mutants)
		if err != nil {
			return nil, err
		}
		for _, d := range slices.Concat([]damagedFiles{{name: goodName}}, alone, s.damagedTogether(i)) {
			files := slices.Clone(s.files)
			copy(files[i:], d.files)
			out = append(out, SnapshotCase{Name: v.Name + pathSep + d.name, Value: i, Files: files})
		}
	}
	return out, nil
}

// damagedFiles are the file of a value of a snapshot, then the next one's, damaged, and what the damage is called.
type damagedFiles struct {
	name  string
	files [][]byte
}

// damagedAlone are the damaged files of value i, the others good.
func (s *Snapshot) damagedAlone(i, mutants int) ([]damagedFiles, error) {
	good, v := s.files[i], s.values[i]
	cases, err := Hostile(good, s.p, v, nil)
	if err != nil {
		return nil, err
	}
	var out []damagedFiles
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			out = append(out, damagedFiles{c.Name, [][]byte{c.File}})
		}
	}
	for k, m := range Mutants(good, mutants) {
		out = append(out, damagedFiles{fmt.Sprintf(mutantName, k, m.Ops), [][]byte{m.File}})
	}
	list, err := binwire.Listing(good, s.p, v)
	if err != nil {
		return nil, fmt.Errorf(whyWrap, ErrNotGood, err)
	}
	for _, it := range parseListing(list, len(good)) {
		if file, ok := changedItem(good, it); ok {
			out = append(out, damagedFiles{it.path + changedName, [][]byte{file}})
		}
	}
	return out, nil
}

// damagedTogether are the files of value i and of the next one damaged at once, none for the last.
func (s *Snapshot) damagedTogether(i int) []damagedFiles {
	if i+1 == len(s.values) {
		return nil
	}
	good, next := s.files[i], s.files[i+1]
	head, rows := turnedAt(good, rowCountAt), turnedAt(good, u32(good, headSizeAt))
	nextHead, nextRows := turnedAt(next, rowCountAt), turnedAt(next, u32(next, headSizeAt))
	return []damagedFiles{{twoHeadsName, [][]byte{head, nextHead}}, {twoRowsName, [][]byte{rows, nextRows}}, {rowsHeadName, [][]byte{rows, nextHead}}}
}

// Asked are the lines asking a snapshot's driver for its Cases, with what each is called and what the driver is to answer; Own and Other count the refusals at a ref across the snapshot (DECISIONS 688), in the file asked for, whose key another lacks, and in another, whose key the one asked for lacks.
type Asked struct {
	Names      []string
	Requests   []Request
	Want       []Result
	Own, Other int
}

// Ask writes in dir the files of Cases(mutants), each once, and gives the lines asking for them.
func (s *Snapshot) Ask(dir string, mutants int) (*Asked, error) {
	cases, err := s.Cases(mutants)
	if err != nil {
		return nil, err
	}
	a, written := &Asked{}, map[string]string{}
	for _, c := range cases {
		paths := make([]string, len(c.Files))
		for k, file := range c.Files {
			if paths[k] = written[string(file)]; paths[k] != "" {
				continue
			}
			paths[k] = filepath.Join(dir, fmt.Sprintf(askedFile, len(written))+types.BinaryDataExt)
			if err := os.WriteFile(paths[k], file, askedPerm); err != nil {
				return nil, fmt.Errorf(whyWrap, errFiles, err)
			}
			written[string(file)] = paths[k]
		}
		if err := a.add(s, c, paths); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// add adds the line of case c of s, whose files are at paths.
func (a *Asked) add(s *Snapshot, c SnapshotCase, paths []string) error {
	want, err := s.Reference(c.Value, c.Files)
	if err != nil {
		return err
	}
	req, err := s.Request(c.Value, paths)
	if err != nil {
		return err
	}
	want.Path = req.Path
	switch {
	case !want.Across:
	case strings.HasPrefix(want.Err, labelOf(s.values[c.Value])):
		a.Own++
	default:
		a.Other++
	}
	a.Names, a.Requests, a.Want = append(a.Names, s.p.Name+dot+c.Name), append(a.Requests, req), append(a.Want, want)
	return nil
}

// Differ runs cmd, a driver its caller built, on the lines (Run), and says of each it does not answer as it is to what it said and what it was to say.
func (a *Asked) Differ(cmd *exec.Cmd) ([]string, error) {
	got, err := Run(cmd, a.Requests)
	if err != nil {
		return nil, err
	}
	var out []string
	for i, r := range got {
		if !Agree(r, a.Want[i]) {
			out = append(out, fmt.Sprintf(askedDiffer, a.Names[i], head([]byte(r.Text())), head([]byte(a.Want[i].Text()))))
		}
	}
	return out, nil
}

// changedItem is file with the last byte of the item it changed for another, its checksums right; false for an item that is neither a string of one character at least nor an integer of one byte, and for one of the head.
func changedItem(file []byte, it item) ([]byte, bool) {
	with := byte(changedInt)
	switch _, err := strconv.ParseInt(it.what, decimalBase, intBits); {
	case it.at < u32(file, headSizeAt):
		return nil, false
	case isString(it.what) && it.n > 1:
		with = changedByte
	case err != nil || it.n != 1:
		return nil, false
	}
	out := slices.Clone(file)
	out[it.at+it.n-1] = with
	return Reseal(out), true
}

// turnedAt is file with bit 0 of the byte at at turned, its checksum left as it was.
func turnedAt(file []byte, at int) []byte {
	out := slices.Clone(file)
	out[at] ^= 1
	return out
}
