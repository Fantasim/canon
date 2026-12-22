package catalog

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// binTexts is E8154 as the binary runtime checks read it: its variants in table order.
type binTexts struct {
	variants []Message
	tsOnly   []string
	cOnly    []string
}

// binTextsOf is the E8154 texts of the catalogue, and false when it has no E8154.
func (c *Catalog) binTextsOf() (binTexts, bool) {
	for _, code := range c.Codes {
		if code.ID == binCode {
			return binTexts{variants: code.Messages, tsOnly: c.BinTSOnly, cOnly: c.BinCOnly}, true
		}
	}
	return binTexts{}, false
}

// isTemplate reports whether lit is the raw template of an E8154 variant.
func (b binTexts) isTemplate(lit string) bool {
	return slices.ContainsFunc(b.variants, func(m Message) bool { return m.Template == lit })
}

// parseBinTSOnly reads the five TypeScript-only variants from ERRORS.md §1.6; nil when absent.
func parseBinTSOnly(errorsMD []byte) []string { return parseBinList(reBinTSOnly, errorsMD) }

// parseBinCOnly reads the one C-only variant from ERRORS.md §1.6; nil when absent.
func parseBinCOnly(errorsMD []byte) []string { return parseBinList(reBinCOnly, errorsMD) }

// parseBinList reads the variant names in the parenthesis re finds: nil when absent, empty when found twice or not only backticked names.
func parseBinList(re *regexp.Regexp, errorsMD []byte) []string {
	m := re.FindAllSubmatch(errorsMD, allMatches)
	if m == nil {
		return nil
	}
	out := []string{}
	if len(m) != 1 || !reBinList.Match(m[0][1]) {
		return out
	}
	for _, v := range reBinVariant.FindAllStringSubmatch(string(m[0][1]), allMatches) {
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
	def, ts := definedRefusal(text)
	errs := b.checkLiterals(name, text, def == cppRefusal)
	if def != "" {
		errs = append(errs, b.checkSet(name, text, def, ts))
	}
	return errors.Join(errs...)
}

// checkLiterals checks every string literal of a refusal call and of a k<Variant> constant.
func (b binTexts) checkLiterals(name, text string, bare bool) []error {
	var errs []error
	opens := callOpens(text, reBinCall)
	if bare {
		opens = append(opens, bareCallOpens(text)...)
	}
	for _, open := range opens {
		for _, at := range b.badLiterals(text, open) {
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

// callOpens lists the offsets of the parenthesis that opens each call re matches.
func callOpens(text string, re *regexp.Regexp) []int {
	var out []int
	for _, loc := range re.FindAllStringIndex(text, allMatches) {
		out = append(out, loc[locEnd]-1)
	}
	return out
}

// bareCallOpens lists the calls of an unqualified Fail: not a member call, a qualified name or part of a longer name.
func bareCallOpens(text string) []int {
	var out []int
	for _, loc := range reBareFail.FindAllStringIndex(text, allMatches) {
		before := text[:loc[0]]
		if strings.HasSuffix(before, ".") || strings.HasSuffix(before, "->") || strings.HasSuffix(before, "::") ||
			(before != "" && isIdentByte(before[len(before)-1])) {
			continue
		}
		out = append(out, loc[locEnd]-1)
	}
	return out
}

func isIdentByte(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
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
		if end := skipComment(text, i); end > i {
			i = end - 1
			continue
		}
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

// skipComment returns the offset after the comment that starts at text[i], or i when none does.
func skipComment(text string, i int) int {
	rest := text[i:]
	for _, c := range [...]struct{ open, close string }{{commentLine, lineBreak}, {commentOpen, commentClose}} {
		if !strings.HasPrefix(rest, c.open) {
			continue
		}
		if n := strings.Index(rest[len(c.open):], c.close); n >= 0 {
			return i + len(c.open) + n + len(c.close)
		}
		return len(text)
	}
	return i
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
	case reCppBinQual.MatchString(text) || reCppBinDef.MatchString(text) && reCppBinNS.MatchString(text):
		return cppRefusal, false
	}
	return "", false
}

// wantedSet is the variants ERRORS.md §1.6 gives a helper: ts for TypeScript's, cHelper for C's.
func (b binTexts) wantedSet(ts, cHelper bool) []string {
	var out []string
	for _, m := range b.variants {
		site := slices.ContainsFunc(m.Args, func(a Arg) bool { return a.Name == binSiteArg })
		five := slices.Contains(b.tsOnly, m.Variant)
		foreign := !cHelper && slices.Contains(b.cOnly, m.Variant)
		if !site && m.Variant != binNoValue && (ts || !five) && !foreign {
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
	want := b.wantedSet(ts, false)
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

// validateBinTSOnly requires §1.6's list of five variants of E8154, unless neither list is there (ERRORS.md §2.1).
func validateBinTSOnly(c *Catalog) error {
	return c.validateBinList(c.BinTSOnly, c.BinCOnly, binTSOnlyCount, binTSOnlyName, errBinTSOnly)
}

// validateBinCOnly requires §1.6's list of one variant of E8154, unless neither list is there (ERRORS.md §2.1).
func validateBinCOnly(c *Catalog) error {
	return c.validateBinList(c.BinCOnly, c.BinTSOnly, binCOnlyCount, binCOnlyName, errBinCOnly)
}

// validateBinList checks one of §1.6's two lists: count variants of E8154, and absent only when other is too.
func (c *Catalog) validateBinList(list, other []string, count int, name string, invalid error) error {
	if list == nil && other == nil {
		return nil
	}
	b, _ := c.binTextsOf()
	valid := len(list) == count
	for _, v := range list {
		valid = valid && slices.ContainsFunc(b.variants, func(m Message) bool { return m.Variant == v })
	}
	if !valid {
		return fmt.Errorf(fmtBinList, invalid, len(list), name, binCode, count, list)
	}
	return nil
}
