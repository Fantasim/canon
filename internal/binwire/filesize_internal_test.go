package binwire

import (
	"errors"
	"testing"
)

// BINARY.md §7 (BIN-25), DECISIONS 607: Encode stops at the first value it meets once its bytes pass MaxFileBytes, LimitFile with those bytes, and goes on at exactly MaxFileBytes.
func TestEncodeStopsAtFileSize(t *testing.T) {
	for _, c := range []struct {
		n    int
		past bool
	}{{MaxFileBytes, false}, {MaxFileBytes + 1, true}} {
		e := newEncoder("v", nil, nil)
		e.out.n = c.n
		err := e.value(&irInt, num(1))
		var le *LimitError
		if got := errors.As(err, &le) && le.What == LimitFile && le.N == int64(c.n) && le.Path == "v"; got != c.past || !c.past && err != nil {
			t.Errorf("after %d bytes: %v", c.n, err)
		}
	}
}
