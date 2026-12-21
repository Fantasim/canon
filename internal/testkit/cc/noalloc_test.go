package cc_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const (
	quietDriver  = "#include <unistd.h>\nint main(void) {\n\tstatic const char s[] = \"ok\\n\";\n\treturn write(1, s, sizeof s - 1) < 0;\n}\n"
	mallocDriver = "#include <stdlib.h>\n#include <unistd.h>\nint main(void) {\n\tvolatile char *p = malloc(8);\n\tp[0] = 'a';\n\treturn write(1, \"ok\", 2) < 0;\n}\n"
	okOutput     = "ok\n"
	driverName   = "driver.c"
)

// DECISIONS 728, CODEGEN.md §8a.11 CT-09: a driver linked with aborting allocators runs to the end when it never allocates, and fails when it calls malloc.
func TestNoAlloc(t *testing.T) {
	row := hostedRows(t)[0]
	tests := []struct {
		name, source string
		wantErr      bool
	}{
		{"no allocation", quietDriver, false},
		{"malloc", mallocDriver, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, driverName, tt.source)
			out, err := cc.NoAlloc(t, dir, row, driverName)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v (output %q)", err, tt.wantErr, out)
			}
			if !tt.wantErr && !strings.HasSuffix(out, okOutput) {
				t.Errorf("output %q", out)
			}
		})
	}
}
