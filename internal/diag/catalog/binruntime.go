package catalog

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// binTexts is E8154 as the binary runtime checks read it: its variants in table order.
type binTexts struct {
	variants []Message
	tsOnly   []string
}

// binTextsOf is the E8154 texts of the catalogue, and false when it has no E8154.
func (c *Catalog) binTextsOf() (binTexts, bool) {
	for _, code := range c.Codes {
		if code.ID == binCode {
			return binTexts{variants: code.Messages, tsOnly: c.BinTSOnly}, true
		}
	}
	return binTexts{}, false
}

// isTemplate reports whether lit is the raw template of an E8154 variant.
func (b binTexts) isTemplate(lit string) bool {
	return slices.ContainsFunc(b.variants, func(m Message) bool { return m.Template == lit })
}

// parseBinTSOnly reads the five TypeScript-only variants from ERRORS.md §1.6; nil when absent.
func parseBinTSOnly(errorsMD []byte) []string {
	m := reBinTSOnly.FindSubmatch(errorsMD)
	if m == nil {
		return nil
	}
	var out []string
	for _, v := range reBinVariant.FindAllStringSubmatch(string(m[1]), allMatches) {
		out = append(out, v[1])
	}
	return out
}

// checkBinText checks a helper text against E8154 (ERRORS.md §2.1, §1.6).
func (c *Catalog) checkBinText(name, text string) error {
	b, ok := c.binTextsOf()
	if !ok {
		return nil
	}
	errs := b.checkLiterals(name, text)
	if def, ts := definedRefusal(text); def != "" {
		errs = append(errs, b.checkSet(name, text, def, ts))
	}
	return errors.Join(errs...)
}

// checkLiterals checks every string literal of a refusal call and of a k<Variant> constant.
func (b binTexts) checkLiterals(name, text string) []error {
	var errs []error
	for _, loc := range reBinCall.FindAllStringIndex(text, allMatches) {
		for _, at := range b.badLiterals(text, loc[locEnd]-1) {
			errs = append(errs, b.literalError(name, text, at))
		}
	}
	for _, loc := range reBinConst.FindAllStringSubmatchIndex(text, allMatches) {
		if !b.hasConstant(text[loc[locNameStart]:loc[locNameEnd]]) {
			continue
		}
		if lit, _, isLit := literalAt(text, loc[locEnd]); isLit && !b.isTemplate(lit) {
			errs = append(errs, b.literalError(name, text, loc[locEnd]))
		}
	}
	return errs
}

// hasConstant reports whether k<name> names an E8154 variant's text constant.
func (b binTexts) hasConstant(name string) bool {
	return slices.ContainsFunc(b.variants, func(m Message) bool { return upperFirst(m.Variant) == name })
}

func (b binTexts) literalError(name, text string, at int) error {
	lit, _, _ := literalAt(text, at)
	return fmt.Errorf(fmtBinLiteral, errRuntime, name, strings.Count(text[:at], lineBreak)+1, lit, binCode)
}

// badLiterals lists the offsets of non-template literals inside the call opening at text[open].
func (b binTexts) badLiterals(text string, open int) []int {
	var bad []int
	depth := 0
	for i := open; i < len(text); i++ {
		if lit, end, isLit := literalAt(text, i); isLit {
			if !b.isTemplate(lit) {
				bad = append(bad, i)
			}
			i = end - 1
			continue
		}
		switch text[i] {
		case callOpen:
			depth++
		case callClose:
			depth--
		}
		if depth == 0 {
			return bad
		}
	}
	return bad
}

// literalAt reads the literal opening at s[i]: its raw content and the offset after it.
func literalAt(s string, i int) (string, int, bool) {
	if i >= len(s) || !strings.ContainsRune(literalQuotes, rune(s[i])) {
		return "", i, false
	}
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == escapeChar && q != backtick[0]:
			j++
		case s[j] == q:
			return s[i+1 : j], j + 1, true
		}
	}
	return "", len(s), false
}

// definedRefusal names the refusal function a text defines ("" for none) and whether it is TypeScript's.
func definedRefusal(text string) (string, bool) {
	switch {
	case reGoBinDef.MatchString(text):
		return "binFail", false
	case reTsBinDef.MatchString(text):
		return "canonBinFail", true
	case reCppBinDef.MatchString(text) && reCppBinNS.MatchString(text):
		return "canon::bin::Fail", false
	}
	return "", false
}

// wantedSet is the variants ERRORS.md §1.6 gives a helper.
func (b binTexts) wantedSet(ts bool) []string {
	var out []string
	for _, m := range b.variants {
		site := slices.ContainsFunc(m.Args, func(a Arg) bool { return a.Name == binSiteArg })
		five := slices.Contains(b.tsOnly, m.Variant)
		if !site && m.Variant != binNoValue && (ts || !five) {
			out = append(out, m.Variant)
		}
	}
	return out
}

// checkSet compares the variants a text holds with §1.6's; with no list of the five it judges nothing.
func (b binTexts) checkSet(name, text, def string, ts bool) error {
	if len(b.tsOnly) == 0 {
		return nil
	}
	want := b.wantedSet(ts)
	var missing, extra []string
	for _, m := range b.variants {
		held := strings.Contains(text, m.Template)
		switch wanted := slices.Contains(want, m.Variant); {
		case wanted && !held:
			missing = append(missing, m.Variant)
		case !wanted && held:
			extra = append(extra, m.Variant)
		}
	}
	var errs []error
	if len(missing) > 0 {
		errs = append(errs, fmt.Errorf(fmtBinMissing, errRuntime, name, def, binCode, strings.Join(missing, listSep)))
	}
	if len(extra) > 0 {
		errs = append(errs, fmt.Errorf(fmtBinExtra, errRuntime, name, def, binCode, strings.Join(extra, listSep)))
	}
	return errors.Join(errs...)
}
