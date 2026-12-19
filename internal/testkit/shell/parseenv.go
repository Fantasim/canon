package shell

import (
	"encoding/hex"
	"strings"
	"testing"
)

// ParseEnv reads each file with node's util.parseEnv, in one node process, and returns the
// variables of each, in the order of files. A file that is not valid UTF-8 reads as node decodes it.
func ParseEnv(t *testing.T, node Tool, files ...[]byte) []map[string]string {
	t.Helper()
	if len(files) == 0 {
		return nil
	}
	var in strings.Builder
	for _, f := range files {
		in.WriteString(hex.EncodeToString(f))
		in.WriteString(newline)
	}
	out, err := execute(strings.NewReader(in.String()), node.Path, flagEval, parseEnvScript)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), newline), newline)
	if len(lines) != len(files) {
		t.Fatalf("node read %d files, returned %d", len(files), len(lines))
	}
	maps := make([]map[string]string, len(lines))
	for i, l := range lines {
		m, err := decodePairs(l)
		if err != nil {
			t.Fatal(err)
		}
		maps[i] = m
	}
	return maps
}

// decodePairs reads one line of parseEnvScript's output.
func decodePairs(line string) (map[string]string, error) {
	m := map[string]string{}
	if line == "" {
		return m, nil
	}
	for pair := range strings.SplitSeq(line, pairSep) {
		k, v, ok := strings.Cut(pair, hexSep)
		kb, kerr := hex.DecodeString(k)
		vb, verr := hex.DecodeString(v)
		if !ok || kerr != nil || verr != nil {
			return nil, errParseEnvOutput
		}
		m[string(kb)] = string(vb)
	}
	return m, nil
}
