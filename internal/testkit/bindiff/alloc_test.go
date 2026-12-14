package bindiff_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// ADR-0028 §9.5: ParseAlloc reads the blocks of a driver's alloc mode, each a path, one status line, whose text after `ERR ` is kept as the driver escaped it, and one `alloc <bytes>` line; any other line, one missing or one more, a count that is no decimal number of bytes, and a cut last line are ErrProtocol.
func TestParseAlloc(t *testing.T) {
	cases := []struct {
		name, out string
		want      []bindiff.Alloc
		err       error
	}{
		{"empty", "", nil, nil},
		{
			"accepted, then refused", "== a b\nOK\nalloc 1024\n== b\nERR b.cbin: key \"c\\n\\\\\\rd\": x\nalloc 0\n",
			[]bindiff.Alloc{{Path: "a b", OK: true, Bytes: 1024}, {Path: "b", Err: `b.cbin: key "c\n\\\rd": x`}},
			nil,
		},
		{"a refusal that reads as another line", "== a\nERR alloc 3\nalloc 4\n", []bindiff.Alloc{{Path: "a", Err: "alloc 3", Bytes: 4}}, nil},
		{"past 2^53", "== a\nOK\nalloc 9007199254740993\n", []bindiff.Alloc{{Path: "a", OK: true, Bytes: 9007199254740993}}, nil},
		{"a line first", "heap 3\n== a\nOK\nalloc 1\n", nil, bindiff.ErrProtocol},
		{"no status", "== a\nalloc 1\n", nil, bindiff.ErrProtocol},
		{"no status at the end", "== a\n", nil, bindiff.ErrProtocol},
		{"two statuses", "== a\nOK\nOK\nalloc 1\n", nil, bindiff.ErrProtocol},
		{"a status with more", "== a\nOK 1\nalloc 1\n", nil, bindiff.ErrProtocol},
		{"another status", "== a\nFAIL\nalloc 1\n", nil, bindiff.ErrProtocol},
		{"a dump", "== a\nOK\n{T }\nalloc 1\n", nil, bindiff.ErrProtocol},
		{"no count", "== a\nOK\n== b\nOK\nalloc 1\n", nil, bindiff.ErrProtocol},
		{"no count at the end", "== a\nOK\n", nil, bindiff.ErrProtocol},
		{"another count", "== a\nOK\nbuf 1\n", nil, bindiff.ErrProtocol},
		{"two counts", "== a\nOK\nalloc 1\nalloc 1\n", nil, bindiff.ErrProtocol},
		{"a line after the count", "== a\nOK\nalloc 1\nheap 3\n", nil, bindiff.ErrProtocol},
		{"an empty count", "== a\nOK\nalloc \n", nil, bindiff.ErrProtocol},
		{"a negative count", "== a\nOK\nalloc -1\n", nil, bindiff.ErrProtocol},
		{"a fraction", "== a\nOK\nalloc 1.5\n", nil, bindiff.ErrProtocol},
		{"an exponent", "== a\nOK\nalloc 1e+21\n", nil, bindiff.ErrProtocol},
		{"NaN", "== a\nOK\nalloc NaN\n", nil, bindiff.ErrProtocol},
		{"an empty line", "== a\nOK\nalloc 1\n\n", nil, bindiff.ErrProtocol},
		{"no newline", "== a\nOK\nalloc 1", nil, bindiff.ErrProtocol},
		{"no newline after the path", "== a", nil, bindiff.ErrProtocol},
		{"no newline after the status", "== a\nOK", nil, bindiff.ErrProtocol},
	}
	for _, c := range cases {
		got, err := bindiff.ParseAlloc(strings.NewReader(c.out))
		if !errors.Is(err, c.err) || !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, %v, want %+v, %v", c.name, got, err, c.want, c.err)
		}
	}
	if got, err := bindiff.ParseAlloc(iotest.ErrReader(errors.New("cut"))); !errors.Is(err, bindiff.ErrProtocol) || got != nil {
		t.Errorf("a reader that fails: %+v, %v, want ErrProtocol", got, err)
	}
}
