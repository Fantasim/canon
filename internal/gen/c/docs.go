package cgen

import "strings"

// doc writes a doc comment at depth (CODEGEN.md §2.6, C as C++; CN-07): ??/ written ?\?/; /// lines, or, when a line ends in a backslash, a block whose / and * are split so its text holds no delimiter.
func (w *writer) doc(depth int, text string) {
	if text == "" {
		return
	}
	text = strings.ReplaceAll(text, trigraphSlash, trigraphSlashSafe)
	lineFormat, empty := docLineFormat, docEmpty
	if endsInSplice(text) {
		w.text(depth, docBlockOpen)
		text, lineFormat, empty = splitDelimiters(text), docBlockLineFormat, docBlockEmpty
		defer w.text(depth, docBlockClose)
	}
	for l := range strings.SplitSeq(text, newline) {
		if l == "" {
			w.text(depth, empty)
			continue
		}
		w.line(depth, lineFormat, l)
	}
}

// endsInSplice reports a line of text ending in a backslash, blanks after it included: C would join the next line.
func endsInSplice(text string) bool {
	for l := range strings.SplitSeq(text, newline) {
		if strings.HasSuffix(strings.TrimRight(l, spliceBlanks), lineSplice) {
			return true
		}
	}
	return false
}

// splitDelimiters puts a backslash between every adjacent / and *, in either order: */ is *\/, /* is /\*.
func splitDelimiters(text string) string {
	var b strings.Builder
	for i := range len(text) {
		if i > 0 && (text[i-1] == slashByte && text[i] == starByte || text[i-1] == starByte && text[i] == slashByte) {
			b.WriteString(lineSplice)
		}
		b.WriteByte(text[i])
	}
	return b.String()
}
