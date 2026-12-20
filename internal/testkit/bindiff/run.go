package bindiff

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// Request is one line a driver reads (ADR-0028 §9.6 Decision 1): the value to open, then the file's path.
type Request struct {
	Value, Path string
}

// Run runs cmd, a driver its caller built, on reqs: one `<value> <path>` line per request on its stdin, then its output parsed (Parse), one block per request in its order; ErrRequest, before it starts cmd, for a value or path that line cannot carry (empty, or holding a space, a line feed or a carriage return), ErrDriver when it fails, ErrProtocol when its blocks are not the requests' (ADR-0028 §9.6 Decision 1).
func Run(cmd *exec.Cmd, reqs []Request) ([]Result, error) { return runOn(cmd, reqs, runtime.GOOS) }

// runOn is Run on the host goos: on Windows a driver's stdout is read with each \r\n folded to \n, since its C runtime writes text-mode lines (no dump holds a raw \r: a refusal's text is escaped, DECISIONS 719 and ADR-0028 §9.6 Decision 1).
func runOn(cmd *exec.Cmd, reqs []Request, goos string) ([]Result, error) {
	var in, out, stderr bytes.Buffer
	for _, r := range reqs {
		if r.Path == "" || strings.ContainsAny(r.Path, reqSep+lineEnd+carriage) || strings.ContainsAny(r.Value, reqSep+lineEnd+carriage) {
			return nil, fmt.Errorf(whyWrapText, ErrRequest, fmt.Sprintf(whyQuoted, r.Value+reqSep+r.Path))
		}
		in.WriteString(r.Value + reqSep + r.Path + lineEnd)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = &in, &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf(whyStderr, ErrDriver, err, stderr.String(), head(out.Bytes()))
	}
	text := out.Bytes()
	if goos == windowsOS {
		text = bytes.ReplaceAll(text, []byte(crlf), []byte(lineEnd))
	}
	results, err := checked(text, reqs)
	if err != nil {
		return nil, fmt.Errorf(whyOutput, err, head(out.Bytes()), head(stderr.Bytes()))
	}
	return results, nil
}

// checked is the blocks of a driver's output, one per request in its order, or an ErrProtocol.
func checked(out []byte, reqs []Request) ([]Result, error) {
	results, err := Parse(bytes.NewReader(out))
	if err != nil {
		return nil, err
	}
	if len(results) != len(reqs) {
		return nil, fmt.Errorf(whyWrapText, ErrProtocol, fmt.Sprintf(whyCount, len(results), len(reqs)))
	}
	for i, r := range results {
		if r.Path != reqs[i].Path {
			return nil, fmt.Errorf(whyWrapText, ErrProtocol, fmt.Sprintf(whyPath, i, r.Path, reqs[i].Path))
		}
	}
	return results, nil
}

// head is the first outputHead bytes of b, as text.
func head(b []byte) string {
	return string(b[:min(len(b), outputHead)])
}

// Parse reads a driver's output (ADR-0028 §9.6 Decision 1): blocks of a `== <path>` line, then `OK` and the verdict dump's lines, or one `ERR <text>` line; ErrProtocol for anything else, a last line without its newline included.
func Parse(r io.Reader) ([]Result, error) {
	br := bufio.NewReader(r)
	var out []Result
	for {
		line, err := br.ReadString('\n')
		if errors.Is(err, io.EOF) && line == "" {
			return out, closeLast(out)
		}
		if err != nil {
			return nil, fmt.Errorf(whyWrapText, ErrProtocol, whyEnd)
		}
		if out, err = step(out, strings.TrimSuffix(line, lineEnd)); err != nil {
			return nil, err
		}
	}
}

// step reads one line into the blocks read so far.
func step(out []Result, line string) ([]Result, error) {
	if path, ok := strings.CutPrefix(line, blockMark); ok {
		if err := closeLast(out); err != nil {
			return nil, err
		}
		return append(out, Result{Path: path}), nil
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(whyWrapText, ErrProtocol, whyLine)
	}
	last := &out[len(out)-1]
	text, isErr := strings.CutPrefix(line, errMark)
	switch {
	case last.OK:
		last.Dump += line + lineEnd
	case last.Err != "" || last.done:
		return nil, fmt.Errorf(whyWrapText, ErrProtocol, whyAfterErr)
	case line == okMark:
		last.OK = true
	case isErr:
		last.Err, last.done = text, true
	default:
		return nil, fmt.Errorf(whyWrapText, ErrProtocol, whyStatus)
	}
	return out, nil
}

// closeLast refuses a last block with no `OK` or `ERR` line.
func closeLast(out []Result) error {
	if len(out) > 0 && !out[len(out)-1].OK && !out[len(out)-1].done {
		return fmt.Errorf(whyWrapText, ErrProtocol, whyStatus)
	}
	return nil
}

// HeldOf is the held-id set of a driver for emit e of package p, p as e's copy sees it (ir.CopyOf; BINARY.md §6.3, ADR-0028 §9.4 adjudication R23): every table, `<package>.<let>` with its entry keys, of each package p imports whose copy of e's target is baked or embedded and selects it; pkgs holds those packages. A Go or C++ copy also holds each load.defines table p's refs name, with its define names, whose values it carries (CODEGEN.md §5.8). Nil when it holds none.
func HeldOf(pkgs []*ir.Package, p *ir.Package, e *ir.Emit) binwire.Held {
	var held binwire.Held
	for _, imp := range p.Imports {
		copyOf := copyFor(imp.Emits, e.Target)
		i := slices.IndexFunc(pkgs, func(q *ir.Package) bool { return q.Name == imp.Name })
		if copyOf != nil && i >= 0 {
			held = tablesOf(held, pkgs[i], copyOf)
		}
	}
	if e.Target == ir.TargetGo || e.Target == ir.TargetCpp {
		held = definesOf(held, p)
	}
	return held
}

// definesOf adds to held each load.defines table of p.Defines, with its define names: the key a ref to it carries (CODEGEN.md §5.8).
func definesOf(held binwire.Held, p *ir.Package) binwire.Held {
	for _, d := range p.Defines {
		if held == nil {
			held = binwire.Held{}
		}
		names := make(map[string]bool, len(d.Names))
		for _, n := range d.Names {
			names[n] = true
		}
		held[d.Pkg+dot+d.Value] = names
	}
	return held
}

// tablesOf adds to held each table of package q that copy selects, with its keys.
func tablesOf(held binwire.Held, q *ir.Package, copyOf *ir.Emit) binwire.Held {
	for _, v := range q.Values {
		if selects(copyOf, v.Name) {
			held = withTable(held, q, v)
		}
	}
	return held
}

// withTable adds v, a value of package q, to held with its keys when it is a table.
func withTable(held binwire.Held, q *ir.Package, v *ir.Value) binwire.Held {
	tbl, ok := v.V.(*value.Table)
	if !ok || v.Type.Kind != types.Table {
		return held
	}
	if held == nil {
		held = binwire.Held{}
	}
	held[q.Name+dot+v.Name] = keysOf(tbl)
	return held
}

// copyFor is the first emit of target t, when it is baked or embedded: a copy that holds its tables' closed ids.
func copyFor(emits []*ir.Emit, t ir.Target) *ir.Emit {
	i := slices.IndexFunc(emits, func(e *ir.Emit) bool { return e.Target == t })
	if i < 0 || emits[i].Mode != ir.ModeBaked && emits[i].Mode != ir.ModeEmbedded {
		return nil
	}
	return emits[i]
}

// selects reports an emit that writes value name: every value, or the ones it names (EMT-06).
func selects(e *ir.Emit, name string) bool {
	return len(e.Values) == 0 || slices.Contains(e.Values, name)
}

// keysOf are a table's entry keys as their wire text, retired ones included (BINARY.md §6.5).
func keysOf(t *value.Table) map[string]bool {
	keys := map[string]bool{}
	for _, e := range t.Entries {
		if e.Ident != nil {
			keys[e.Ident.Key.Text()] = true
		}
	}
	return keys
}
