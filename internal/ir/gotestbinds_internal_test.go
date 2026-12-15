package ir

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	conformanceTemplate = "../gen/go/text/conformance.txt"
	conformanceTestHead = `{{define "conformanceTest"}}`
	conformanceBlank    = "_"
)

// shortBinding is a `:=` of the conformance test's body: its left side is a comma list of names.
var shortBinding = regexp.MustCompile(`(?m)(\w+(?:, \w+)*) :=`)

// CODEGEN.md §5.10, DECISIONS 305 (owed 85): goTestBinds is the hand copy of the names gen/go's conformance test binds around a split pure's call; the template's own bindings must be exactly those names, so a binding added to one is seen in the other.
func TestGoTestBindsTieTemplate(t *testing.T) {
	data, err := os.ReadFile(conformanceTemplate)
	if err != nil {
		t.Fatal(err)
	}
	_, body, found := strings.Cut(string(data), conformanceTestHead)
	if !found {
		t.Fatalf("%s has no %s", conformanceTemplate, conformanceTestHead)
	}
	body, _, _ = strings.Cut(body, "{{end}}\n")
	var bound []string
	for _, m := range shortBinding.FindAllStringSubmatch(body, -1) {
		for name := range strings.SplitSeq(m[1], ", ") {
			if name != conformanceBlank && !slices.Contains(bound, name) {
				bound = append(bound, name)
			}
		}
	}
	for _, name := range bound {
		if !slices.Contains(goTestBinds, name) {
			t.Errorf("the conformance template binds %q, which goTestBinds does not name", name)
		}
	}
	for _, name := range goTestBinds {
		if name != goTestingLocal && name != goTesting && !slices.Contains(bound, name) {
			t.Errorf("goTestBinds names %q, which the conformance template does not bind", name)
		}
	}
}
