package cppgen

import (
	"reflect"
	"regexp"
	"testing"
)

// ADR-0028 §13.2 (structural pin standing for the cost assertion), CODEGEN.md §2.7: the standard-name scan holds no regexp.
func TestStdScanHasNoRegexp(t *testing.T) {
	re := reflect.TypeFor[*regexp.Regexp]()
	st := reflect.TypeFor[stdUse]()
	for i := range st.NumField() {
		if st.Field(i).Type == re {
			t.Errorf("stdUse.%s is a *regexp.Regexp", st.Field(i).Name)
		}
	}
}
