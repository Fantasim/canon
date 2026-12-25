//go:build linux

package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// The refusals of a program's lines.
var (
	errNoLine   = errors.New("no line of the mode")
	errNoNumber = errors.New("a word that is no key=number")
	errNoKey    = errors.New("a key the program does not print")
	errTwiceKey = errors.New("a key printed twice")
)

// fields are the `key=value` words of p's lines starting with name, one map per line, each holding every key of keys: a
// key read and not printed would be a zero that passes (DECISIONS 794).
func fields(t *testing.T, p proc, name string, keys ...string) []map[string]int64 {
	t.Helper()
	lines, err := parseLines(p.stdout, name, keys...)
	if err != nil {
		t.Fatalf("%v, mode %s: %v", p.args, name, err)
	}
	return lines
}

// parseLines is fields over the output out.
func parseLines(out, name string, keys ...string) ([]map[string]int64, error) {
	var lines []map[string]int64
	for _, line := range strings.Split(out, "\n") {
		words := strings.Fields(line)
		if len(words) == 0 || words[0] != name {
			continue
		}
		m, err := parseWords(words[1:])
		if err != nil {
			return nil, fmt.Errorf("line %q: %w", line, err)
		}
		for _, k := range keys {
			if _, ok := m[k]; !ok {
				return nil, fmt.Errorf("line %q: key %s: %w", line, k, errNoKey)
			}
		}
		lines = append(lines, m)
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("%s in %q: %w", name, out, errNoLine)
	}
	return lines, nil
}

// parseWords is the map of the words of one line.
func parseWords(words []string) (map[string]int64, error) {
	m := map[string]int64{}
	for _, w := range words {
		k, v, ok := strings.Cut(w, "=")
		n, err := strconv.ParseInt(v, decimal, int64Bits)
		if !ok || err != nil {
			return nil, fmt.Errorf("%q: %w", w, errNoNumber)
		}
		if _, twice := m[k]; twice {
			return nil, fmt.Errorf("key %s: %w", k, errTwiceKey)
		}
		m[k] = n
	}
	return m, nil
}

// DECISIONS 794: a key a program does not print, or prints twice, is refused by name.
func TestAHarnessLineHoldsEachKeyOnce(t *testing.T) {
	for _, c := range []struct {
		out  string
		want error
	}{
		{"row ps=1", nil}, {"row ns=1", errNoKey}, {"row ps=1\nrow ns=1", errNoKey}, {"row ps=1 ps=2", errTwiceKey},
		{"row ps=x", errNoNumber}, {"walk ps=1", errNoLine},
	} {
		if _, err := parseLines(c.out, modeRow, keyPS); !errors.Is(err, c.want) {
			t.Errorf("%q: %v, want %v", c.out, err, c.want)
		}
	}
}
