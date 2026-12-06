package cppruntime

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// marksPerText is how many times each runtime text holds the stamp: the check, the guard's define and the namespace's two lines.
const marksPerText = 4

// CODEGEN.md §7.4, DECISIONS 436, 626: each embedded text holds @CANON_STAMP@ four times; the stamp is the first 12 lowercase hex digits of the SHA-256 of the three texts, held by the written texts at those four places and nowhere else.
func TestStamp(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, text, written, guard string
	}{
		{"canon_runtime.h", headerText, Header, "CANON_RUNTIME_RT_V1"},
		{"canon_runtime_json.h", jsonText, JSON, "CANON_RUNTIME_JSON_RT_V1"},
		{"canon_runtime_bin.h", binText, Bin, "CANON_RUNTIME_BIN_RT_V1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if n := strings.Count(c.text, stampMark); n != marksPerText {
				t.Errorf("the embedded text holds %s %d times, want %d", stampMark, n, marksPerText)
			}
			if n := strings.Count(c.written, Stamp); n != marksPerText || strings.Contains(c.written, stampMark) {
				t.Errorf("the written text holds the stamp %d times, want %d, and %s never", n, marksPerText, stampMark)
			}
			for _, place := range []string{
				"\n#if defined(" + c.guard + ") && !defined(" + c.guard + "_" + Stamp + ")\n",
				"\n#define " + c.guard + "_" + Stamp + "\n",
				"\ninline namespace rt_v1_" + Stamp + " {\n",
				"\n}  // namespace rt_v1_" + Stamp + "\n",
			} {
				if strings.Count(c.written, place) != 1 {
					t.Errorf("the written text does not hold %q once", place)
				}
			}
		})
	}
	t.Run("stampOf", func(t *testing.T) {
		t.Parallel()
		if len(Stamp) != stampLen || strings.Trim(Stamp, "0123456789abcdef") != "" {
			t.Errorf("stamp %q is not %d lowercase hexadecimal digits", Stamp, stampLen)
		}
		if got := stampOf(headerText, jsonText, binText); got != Stamp {
			t.Errorf("stampOf(the texts) = %s, Stamp %s", got, Stamp)
		}
	})
}

// TestStampThreeTexts proves CODEGEN.md §7.4 (DECISIONS 436 as 626 amends it): the stamp is sha256(header + json + bin)[:12], and a one-byte change to any one of the three texts moves it.
func TestStampThreeTexts(t *testing.T) {
	t.Parallel()
	sum := sha256.Sum256([]byte(headerText + jsonText + binText))
	if want := hex.EncodeToString(sum[:])[:stampLen]; Stamp != want {
		t.Errorf("Stamp %s, want sha256(header + json + bin)[:12] = %s", Stamp, want)
	}
	edit := func(s string) string { return s[:len(s)-1] + "\t" }
	for i, texts := range [][3]string{
		{edit(headerText), jsonText, binText},
		{headerText, edit(jsonText), binText},
		{headerText, jsonText, edit(binText)},
	} {
		if stampOf(texts[0], texts[1], texts[2]) == Stamp {
			t.Errorf("a one-byte change to text %d of three keeps the stamp", i+1)
		}
	}
}
