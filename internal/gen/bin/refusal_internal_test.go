package bingen

import (
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

// ADR-0028 §4 GEN-BIN: only the file size limit passes through, for build's E8155 fileSize; any other limit and any other refusal is ErrInternal, its cause kept in the chain.
func TestRefusal(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		internal bool
		is       error
	}{
		{"no error", nil, false, nil},
		{"file size", &binwire.LimitError{What: binwire.LimitFile}, false, nil},
		{"schema", &binwire.LimitError{What: binwire.LimitSchema}, true, nil},
		{"count", &binwire.LimitError{What: binwire.LimitCount}, true, nil},
		{"depth", &binwire.LimitError{What: binwire.LimitDepth}, true, nil},
		{"no form", binwire.ErrNoForm, true, binwire.ErrNoForm},
		{"encoder internal", binwire.ErrInternal, true, binwire.ErrInternal},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := refusal(c.err)
			if errors.Is(got, ErrInternal) != c.internal {
				t.Errorf("refusal(%v) = %v; ErrInternal %v wanted", c.err, got, c.internal)
			}
			var limit *binwire.LimitError
			if !c.internal && c.err != nil && (!errors.As(got, &limit) || limit.What != binwire.LimitFile) {
				t.Errorf("the file size limit is %v", got)
			}
			if c.is != nil && !errors.Is(got, c.is) {
				t.Errorf("%v lost %v", got, c.is)
			}
		})
	}
}
