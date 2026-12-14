package progen_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// CODEGEN.md §2.1 (DECISIONS 612): where each duplicated emit's is expected.
func TestDuplicateEmitSite(t *testing.T) {
	for _, tc := range []struct {
		rule, src string
		sites     func(target) []progen.Site
		want      []string // each site's focus text, in order
	}{
		{
			"CODEGEN.md §2.1: a duplicated cpp emit shares its root: root at the later copy's out entry",
			"package m\nemit cpp { out: \"o/\" }\n",
			duplicateRoot, []string{`"o/"`},
		},
		{
			"CODEGEN.md §2.1: a list out gives a finding per entry, all inside the duplicate's whole out",
			"package m\nemit go { out: [\"@features/a\", \"@sovcommon/a\"] }\n",
			duplicateRoot, []string{`["@features/a", "@sovcommon/a"]`},
		},
		{
			"CODEGEN.md §2.1: a json emit is once, never root",
			"package m\nemit json { out: \"o/\" }\n",
			duplicateRoot, nil,
		},
		{
			"CODEGEN.md §2.1: a duplicated json emit is once, at the later target word",
			"package m\nemit json { out: \"o/\" }\n",
			duplicateOnce, []string{"json"},
		},
		{
			"CODEGEN.md §2.1: a code emit is never once",
			"package m\nemit cpp { out: \"o/\" }\n",
			duplicateOnce, nil,
		},
		{
			"CODEGEN.md §2.1: equal options under another root are options at the later target word",
			"package m\nemit go { out: \"@services/a/\" }\n",
			duplicateOptions, []string{"go"},
		},
		{
			"CODEGEN.md §2.1: no copy under a root another emit of the target writes to (that is root's)",
			"package m\nemit go { out: \"@services/a/\" }\nemit go { out: \"@features/b/\", mode: types }\nemit go { out: \"@sovcommon/b/\", mode: data }\n",
			duplicateOptions, nil,
		},
		{
			"CODEGEN.md §2.1: two cpp emits with another values set differ in options, not in namespace: namespace",
			"package m\nlet a: Int = 1\nlet b: Int = 2\nemit cpp { out: \"@services/a/\" }\n",
			duplicateNamespace, []string{"cpp"},
		},
		{
			"CODEGEN.md §2.1: a defines emit declares no C++ name, so no namespace to share",
			"package m\nlet a: Int = 1\nlet b: Int = 2\nemit cpp { out: \"@services/a/\", mode: defines }\n",
			duplicateNamespace, nil,
		},
		{
			"CODEGEN.md §2.1: a duplicated ts emit shares its root too",
			"package m\nemit ts { out: \"o.ts\" }\n",
			duplicateRoot, []string{`"o.ts"`},
		},
		{
			"CODEGEN.md §2.1: a root-name out gives one finding, at the name",
			"package m\nemit go { out: services }\n",
			duplicateRoot, []string{"services"},
		},
		{
			"CODEGEN.md §2.8: a relative out has no known owner, so no copy under another root",
			"package m\nemit go { out: \"o/\" }\n",
			duplicateOptions, nil,
		},
		{
			"CODEGEN.md §2.1: one public let cannot make a proper subset: no namespace copy",
			"package m\nlet a: Int = 1\nemit cpp { out: \"@services/a/\" }\n",
			duplicateNamespace, nil,
		},
		{
			"CODEGEN.md §2.1: an emit that already lists values is no namespace site",
			"package m\nlet a: Int = 1\nlet b: Int = 2\nemit cpp { out: \"@services/a/\", values: [a] }\n",
			duplicateNamespace, nil,
		},
	} {
		var got []string
		for _, s := range tc.sites(fixtureTarget(tc.src)) {
			got = append(got, editTexts(s)[s.Focus])
		}
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("%s: focus texts %q, want %q", tc.rule, got, tc.want)
		}
	}
}
