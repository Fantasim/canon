package shell

import (
	"bytes"
	"fmt"
)

// Entry is one variable of an env file: its name and its value, the bytes after the first =.
type Entry struct{ Name, Value string }

// ReadEnv is the reference reader of rule B (SHELL.md SH-23): the marker line (SH-05) is skipped,
// each other line splits at its first =, and the value is the rest of the line up to its \n, byte
// for byte. A line without an =, with an empty name, or a last line without its \n is an error.
func ReadEnv(data []byte) ([]Entry, error) {
	var entries []Entry
	rest := data
	for n := 1; len(rest) > 0; n++ {
		end := bytes.IndexByte(rest, lineEnd)
		if end < 0 {
			return nil, fmt.Errorf(lineErrFmt, n, ErrNoNewline)
		}
		line := rest[:end]
		rest = rest[end+1:]
		if n == 1 && bytes.HasPrefix(line, []byte(markerPrefix)) {
			continue
		}
		e, err := readLine(line)
		if err != nil {
			return nil, fmt.Errorf(lineErrFmt, n, err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// readLine splits one line at its first =.
func readLine(line []byte) (Entry, error) {
	eq := bytes.IndexByte(line, nameEnd)
	switch {
	case eq < 0:
		return Entry{}, ErrNoSeparator
	case eq == 0:
		return Entry{}, ErrEmptyName
	}
	return Entry{Name: string(line[:eq]), Value: string(line[eq+1:])}, nil
}
