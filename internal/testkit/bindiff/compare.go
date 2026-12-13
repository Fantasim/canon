package bindiff

import (
	"errors"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Result is a reader's verdict on one file as a driver prints it (ADR-0028 §9.6 Decision 1): the file's path, then its verdict dump when it accepts the file, else its refusal's text.
type Result struct {
	Path string
	OK   bool
	Dump string
	Err  string
	done bool
}

// Text is the verdict as a driver prints it after its `==` line: `OK` and the dump's lines, or `ERR <text>`.
func (r Result) Text() string {
	if r.OK {
		return okMark + lineEnd + r.Dump
	}
	return errMark + r.Err + lineEnd
}

// Reference is binwire.Verdict's verdict on file, a file of value v of package p, for a reader of mode holding held that opens it from bytes, its label `<value>.cbin` (ADR-0028 §9.6 Decision 2); a Go error is Verdict's own.
func Reference(p *ir.Package, v *ir.Value, file []byte, mode binwire.Mode, held binwire.Held) (Result, error) {
	label := v.Name + types.BinaryDataExt
	dump, err := binwire.Verdict(p, v, file, binwire.Reader{Label: label, Mode: mode, Held: held})
	var r *binwire.RefusalError
	switch {
	case errors.As(err, &r):
		return Result{Err: escapeErr(r.Text(label)), done: true}, nil
	case err != nil:
		return Result{}, err
	}
	return Result{OK: true, Dump: dump}, nil
}

// errEscaper writes a refusal's text as one line: the backslash first, so the escapes are not escaped again.
var errEscaper = strings.NewReplacer(backslash, backslash+backslash, lineEnd, backslash+letterLF, carriage, backslash+letterCR)

// escapeErr is a refusal's text as the one line after `ERR ` that a driver prints (R1): the one place the expected side writes it.
func escapeErr(text string) string { return errEscaper.Replace(text) }

// Agree reports two verdicts of the same full text (ADR-0028 §9.6 Decision 2): both accept with the same dump, or both refuse with the same text, its offset included; a refusal of the same variant elsewhere is no agreement.
func Agree(got, want Result) bool { return got.Text() == want.Text() }

// Disagreement is a file on which a reader's verdict differs from the reference's: both texts.
type Disagreement struct {
	Path      string
	Got, Want string
}

// Compare pairs a driver's results with the reference's, file by file in order, their paths equal, and returns the files on which they disagree; ErrUnpaired when the two lists are not of the same files.
func Compare(got, want []Result) ([]Disagreement, error) {
	if len(got) != len(want) {
		return nil, fmt.Errorf(whyWrapText, ErrUnpaired, fmt.Sprintf(whyCount, len(got), len(want)))
	}
	var out []Disagreement
	for i := range got {
		if got[i].Path != want[i].Path {
			return nil, fmt.Errorf(whyWrapText, ErrUnpaired, fmt.Sprintf(whyPath, i, got[i].Path, want[i].Path))
		}
		if !Agree(got[i], want[i]) {
			out = append(out, Disagreement{Path: got[i].Path, Got: got[i].Text(), Want: want[i].Text()})
		}
	}
	return out, nil
}
