package canon_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
)

// plainKeyRead is a read of second's x through bb by a constant key, which the dev layer's literal masks.
const plainKeyRead = "const KX = \"x\"\n\nlet ix: Int = bb.oo[KX].w\n"

// plainCC is the constant key and cc, a record the qa layer amends.
const plainCC = "const KX = \"x\"\n\nlet cc: S = { name: \"c\" }\n"

// plainQA is a layer qa reading bb.oo[KX] in an amendment's value: only qa alone reads second's x.
const plainQA = "package p\nlayer qa\n\namend cc {\n  w: bb.oo[KX].w\n}\n"

// plainQAFile is the qa layer's file.
const plainQAFile = "p/qa.layer.canon"

// plainRename renames second's x to z, the dev layer active, with or without AllowErrors.
func plainRename(t *testing.T, files map[string]string, allow bool) (*canon.EditResult, *memFS, error) {
	t.Helper()
	p, m := sharedOpen(t, files, []string{"dev"})
	res, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Rename(secondX, canon.Key("z"))}, AllowErrors: allow})
	return res, m, err
}

// plainErrors counts the E4002 findings of fs at file:line named by layer.
func plainErrors(fs []canon.Finding, file string, line int, layer string) int {
	n := 0
	for _, f := range fs {
		if f.Code == string(diag.E4002.Def().Code) && f.File == file && f.Line == line && f.Layer == layer {
			n++
		}
	}
	return n
}

// plainUnwritten fails t when a file of files changed on m.
func plainUnwritten(t *testing.T, m *memFS, files map[string]string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if read(t, m, name) != files[name] {
			t.Errorf("API.md E19: %s written by a refused edit:\n%s", name, read(t, m, name))
		}
	}
}

// API.md E18, E19 (DECISIONS 561 (D-RECHECKPLAIN)): under the dev layer, whose literal masks bb.oo[KX],
// renaming second's x breaks the base world plain canon check judges: the edit is refused with
// E4002 at the read, named by no layer, nothing written; with AllowErrors it is written and reported.
func TestRecheckJudgesTheBase(t *testing.T) {
	src := formatted(t, srcMain, strings.ReplaceAll(baseKeySrc, "{more}", plainKeyRead))
	files := map[string]string{srcMain: src, sharedLayer: baseKeyLayer}
	line := lineOf(src, "let ix:")
	res, m, err := plainRename(t, files, false)
	var re *canon.RejectedError
	if !errors.As(err, &re) || res == nil || res.Applied {
		t.Fatalf("API.md E19: %v, want the rename rejected by the base world's re-check", err)
	}
	if plainErrors(re.Findings, srcMain, line, "") != 1 || plainErrors(res.Findings, srcMain, line, "") != 1 {
		t.Errorf("API.md E18: rejected with %v, want a missing key at %s:%d named by no layer", re.Findings, srcMain, line)
	}
	plainUnwritten(t, m, files)
	res, _, err = plainRename(t, files, true)
	if err != nil || res == nil || !res.Applied {
		t.Fatalf("API.md E19: with AllowErrors: %v, want the rename written", err)
	}
	if plainErrors(res.Findings, srcMain, line, "") != 1 || res.Summary.Errors != 1 {
		t.Errorf("API.md E19: with AllowErrors: findings %v, summary %+v, want a missing key at %s:%d named by no layer", res.Findings, res.Summary, srcMain, line)
	}
}

// API.md E18, F11 (DECISIONS 561 (D-RECHECKPLAIN)): a break only the qa layer judged alone shows (dev,
// active, masks it in [dev] and [dev, qa]) refuses the rename, its E4002 in qa's file named qa.
func TestRecheckJudgesEachLayerAlone(t *testing.T) {
	src := formatted(t, srcMain, strings.ReplaceAll(baseKeySrc, "{more}", plainCC))
	files := map[string]string{srcMain: src, sharedLayer: baseKeyLayer, plainQAFile: plainQA}
	res, m, err := plainRename(t, files, false)
	var re *canon.RejectedError
	if !errors.As(err, &re) || res == nil || res.Applied {
		t.Fatalf("API.md E19: %v, want the rename rejected by qa's world", err)
	}
	if plainErrors(re.Findings, plainQAFile, lineOf(plainQA, "  w:"), "qa") != 1 || res.Summary.Errors != 1 {
		t.Errorf("API.md E18, F11: rejected with %v, want one missing key at %s:%d named qa", re.Findings, plainQAFile, lineOf(plainQA, "  w:"))
	}
	plainUnwritten(t, m, files)
}

// API.md E18, F11 (DECISIONS 561 (D-RECHECKPLAIN)): a base break that qa alone also has, no amendment
// of qa producing it, is the base's: reported once, named by no layer, never again as qa's.
func TestRecheckBaseFindingOnce(t *testing.T) {
	more := plainKeyRead + "\nlet cc: S = { name: \"c\" }\n"
	src := formatted(t, srcMain, strings.ReplaceAll(baseKeySrc, "{more}", more))
	qa := "package p\nlayer qa\n\namend cc {\n  w: 2\n}\n"
	files := map[string]string{srcMain: src, sharedLayer: baseKeyLayer, plainQAFile: qa}
	line := lineOf(src, "let ix:")
	res, _, err := plainRename(t, files, true)
	if err != nil || res == nil || !res.Applied {
		t.Fatalf("API.md E19: with AllowErrors: %v, want the rename written", err)
	}
	all := slices.DeleteFunc(slices.Clone(res.Findings), func(f canon.Finding) bool { return f.Code != string(diag.E4002.Def().Code) })
	if len(all) != 1 || plainErrors(all, srcMain, line, "") != 1 || res.Summary.Errors != 1 {
		t.Errorf("API.md E18, F11: missing keys %v, want exactly one at %s:%d named by no layer", all, srcMain, line)
	}
}

// API.md E18 (DECISIONS 561 (D-RECHECKPLAIN)): a base break that lb stacked last on dev also has, no
// amendment of lb producing it, is the base's: reported once, named by no layer, never as lb's, and
// listed after the session's own findings.
func TestRecheckBaseFindingOnceStacked(t *testing.T) {
	src := formatted(t, srcMain, strings.ReplaceAll(baseKeySrc, "{more}", plainKeyRead))
	lb := "package p\nlayer lb\n\namend bb {\n  oo: aa.second.oo\n}\n"
	files := map[string]string{srcMain: src, sharedLayer: baseKeyLayer, "p/lb.layer.canon": lb}
	line := lineOf(src, "let ix:")
	res, _, err := plainRename(t, files, true)
	if err != nil || res == nil || !res.Applied {
		t.Fatalf("API.md E19: with AllowErrors: %v, want the rename written", err)
	}
	missing := isCode(diag.E4002.Def().Code)
	all := slices.DeleteFunc(slices.Clone(res.Findings), func(f canon.Finding) bool { return !missing(f) })
	if len(all) != 1 || plainErrors(all, srcMain, line, "") != 1 || res.Summary.Errors != 1 {
		t.Errorf("API.md E18: missing keys %v, want exactly one at %s:%d named by no layer", all, srcMain, line)
	}
	if i := slices.IndexFunc(res.Findings, missing); i != len(res.Findings)-1 {
		t.Errorf("API.md E18: the base's finding is at %d of %v, want it after the session's", i, res.Findings)
	}
}
