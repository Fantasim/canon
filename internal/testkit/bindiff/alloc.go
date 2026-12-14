package bindiff

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Alloc is a file's block of a driver's alloc mode (ADR-0028 §9.5): the file's path, its verdict without the dump (Err the text after `ERR `, as the driver escapes it), and the bytes its reading allocated, as the driver counts them.
type Alloc struct {
	Path  string
	OK    bool
	Err   string
	Bytes uint64
}

// ParseAlloc reads a driver's alloc mode output: blocks of exactly a `== <path>` line, an `OK` or `ERR <text>` line and an `alloc <bytes>` line; ErrProtocol for anything else, a last line without its newline included. The C++ driver prints another form.
func ParseAlloc(r io.Reader) ([]Alloc, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf(whyWrap, ErrProtocol, err)
	}
	var out []Alloc
	for rest := string(data); rest != ""; {
		var a Alloc
		if a, rest, err = allocBlock(rest); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// allocBlock reads the block text starts with, and is the text after it.
func allocBlock(text string) (a Alloc, rest string, err error) {
	if a.Path, rest, err = cutMarked(text, blockMark, whyLine); err != nil {
		return Alloc{}, "", err
	}
	if after, ok := strings.CutPrefix(rest, okMark+lineEnd); ok {
		a.OK, rest = true, after
	} else if a.Err, rest, err = cutMarked(rest, errMark, whyStatus); err != nil {
		return Alloc{}, "", err
	}
	count, rest, err := cutMarked(rest, allocMark, whyAlloc)
	if err != nil {
		return Alloc{}, "", err
	}
	if a.Bytes, err = strconv.ParseUint(count, decimalBase, intBits); err != nil {
		return Alloc{}, "", fmt.Errorf(whyWrapText, ErrProtocol, whyAlloc)
	}
	return a, rest, nil
}

// cutMarked is the first line of text after mark, and the text after that line; ErrProtocol with why for a line without mark, and for one without its newline.
func cutMarked(text, mark, why string) (line, rest string, err error) {
	after, ok := strings.CutPrefix(text, mark)
	if !ok {
		return "", "", fmt.Errorf(whyWrapText, ErrProtocol, why)
	}
	if line, rest, ok = strings.Cut(after, lineEnd); !ok {
		return "", "", fmt.Errorf(whyWrapText, ErrProtocol, whyEnd)
	}
	return line, rest, nil
}
