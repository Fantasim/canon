package shell

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Kind is the shape of a variable a sourced file defined: KindScalar, KindIndexed or KindAssoc.
type Kind byte

// Elem is one element of an array: its subscript and its value.
type Elem struct{ Key, Value string }

// Var is one variable a sourced file defined: a scalar's Value, or an array's Elems in subscript
// order (an associative array's sorted by key bytes).
type Var struct {
	Kind  Kind
	Value string
	Elems []Elem
}

// Result is what a sourced file defined: the sorted names and each one's bytes, and the sorted
// names the file removed (present before, absent after).
type Result struct {
	Names   []string
	Vars    map[string]Var
	Removed []string
}

// Source sources file, an absolute path, twice in a function in tool (env -i, set -eu, an empty working
// directory) and returns the variables it defined: absent, or holding other bytes, in a run that
// sourced /dev/null. A file that removes a variable fails the test.
func Source(t *testing.T, tool Tool, file string) Result {
	t.Helper()
	res, err := sourceFile(tool, t.TempDir(), file)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// sourceFile is Source's work in dir: the result, and an error when a run failed or the file removed a variable.
func sourceFile(tool Tool, dir, file string) (Result, error) {
	before, err := variables(tool, dir, devNull)
	if err != nil {
		return Result{}, err
	}
	after, err := variables(tool, dir, file)
	if err != nil {
		return Result{}, err
	}
	res := defined(before, after)
	if len(res.Removed) > 0 {
		return res, fmt.Errorf(removedFmt, errRemoved, res.Removed)
	}
	return res, nil
}

// variables is every variable tool holds after sourcing file twice in dir.
func variables(tool Tool, dir, file string) (map[string]Var, error) {
	script, parse := posixScript, parseSet
	if tool.Name == nameBash {
		script, parse = bashScript, parseDump
	}
	args := []string{flagC, script, nameSh, file}
	if tool.Name == nameBusybox {
		args = append([]string{nameSh}, args...)
	}
	out, err := executeWithin(runTimeout, dir, nil, tool.Path, args...)
	if err != nil {
		return nil, err
	}
	return parse(out)
}

// defined is the variables of after that before does not hold, or holds with other bytes.
func defined(before, after map[string]Var) Result {
	res := Result{Vars: map[string]Var{}}
	for _, name := range slices.Sorted(maps.Keys(before)) {
		if _, ok := after[name]; !ok {
			res.Removed = append(res.Removed, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(after)) {
		v := after[name]
		if b, ok := before[name]; ok && b.Kind == v.Kind && b.Value == v.Value && slices.Equal(b.Elems, v.Elems) {
			continue
		}
		res.Names = append(res.Names, name)
		res.Vars[name] = v
	}
	return res
}

// Stream is the defined variables as NUL-delimited fields, in name order: name, kind, then a
// scalar's value, or an array's element count and its subscript and value pairs.
func (r Result) Stream() []byte {
	var b bytes.Buffer
	field := func(s string) { b.WriteString(s); b.WriteString(nulSep) }
	for _, name := range r.Names {
		v := r.Vars[name]
		field(name)
		field(string(rune(v.Kind)))
		if v.Kind == KindScalar {
			field(v.Value)
			continue
		}
		field(strconv.Itoa(len(v.Elems)))
		for _, e := range v.Elems {
			field(e.Key)
			field(e.Value)
		}
	}
	return b.Bytes()
}

// cursor reads the fields of a dump.
type cursor struct {
	fields []string
	next   int
}

// take is the next field.
func (c *cursor) take() (string, error) {
	if c.next >= len(c.fields) {
		return "", errDump
	}
	c.next++
	return c.fields[c.next-1], nil
}

// parseDump reads bashScript's output.
func parseDump(out []byte) (map[string]Var, error) {
	vars := map[string]Var{}
	text := strings.TrimSuffix(string(out), nulSep)
	if text == "" {
		return vars, nil
	}
	c := &cursor{fields: strings.Split(text, nulSep)}
	for c.next < len(c.fields) {
		name, _ := c.take()
		kind, err := c.take()
		if err != nil || len(kind) != 1 {
			return nil, errDump
		}
		v, err := readVar(c, Kind(kind[0]))
		if err != nil {
			return nil, err
		}
		vars[name] = v
	}
	return vars, nil
}

// readVar reads the fields of one variable of the given kind.
func readVar(c *cursor, kind Kind) (Var, error) {
	switch kind {
	case KindScalar:
		value, err := c.take()
		return Var{Kind: kind, Value: value}, err
	case KindIndexed, KindAssoc:
		return readArray(c, kind)
	}
	return Var{}, errDump
}

// readArray reads an element count and that many subscript and value pairs.
func readArray(c *cursor, kind Kind) (Var, error) {
	field, err := c.take()
	count, cerr := strconv.Atoi(field)
	if err != nil || cerr != nil || count < 0 {
		return Var{}, fmt.Errorf(elemCountFmt, errDump, field)
	}
	v := Var{Kind: kind}
	for range count {
		key, kerr := c.take()
		value, verr := c.take()
		if kerr != nil || verr != nil {
			return Var{}, errDump
		}
		v.Elems = append(v.Elems, Elem{Key: key, Value: value})
	}
	if kind == KindAssoc {
		slices.SortFunc(v.Elems, func(a, b Elem) int { return cmp.Compare(a.Key, b.Key) })
	}
	return v, nil
}
