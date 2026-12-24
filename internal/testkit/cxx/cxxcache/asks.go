package cxxcache

import (
	"bytes"
	"slices"
	"strings"
)

// joined is text with its line splices removed: a backslash, the blanks after it and the end of the line.
func joined(text []byte) []byte {
	var out []byte
	for {
		at := bytes.IndexByte(text, splice)
		if at < 0 {
			return append(out, text...)
		}
		rest, ok := bytes.CutPrefix(bytes.TrimLeft(text[at+1:], blanks), []byte(lineSep))
		if !ok {
			out, text = append(out, text[:at+1]...), text[at+1:]
			continue
		}
		out, text = append(out, text[:at]...), rest
	}
}

// strange reports whether data holds what compilers read in ways of their own: a zero byte, or a carriage return alone, which
// ends a line.
func strange(data []byte) bool {
	return bytes.IndexByte(data, 0) >= 0 || bytes.Count(data, []byte(carriage)) != bytes.Count(data, []byte(carriage+lineSep))
}

// asksOf are the headers the __has_include of text, whose splices are gone, ask for. It reports false when text holds the
// word, or half of it, in a form that could ask for a header it does not see.
func asksOf(text []byte) ([]string, bool) {
	if !mentionsAsking(text) {
		return nil, true
	}
	if !bytes.Contains(text, []byte(rawString)) { // what starts like a comment in a raw string may end in code
		text = remarks.ReplaceAll(text, []byte(" "))
	}
	var asks []string
	for line := range bytes.SplitSeq(text, []byte(lineSep)) {
		if !mentionsAsking(line) {
			continue
		}
		asked, ok := asksIn(line)
		if !ok {
			return nil, false
		}
		asks = append(asks, asked...)
	}
	return asks, true
}

// asksIn is asksOf for one line. A call counts in a condition, or as the whole of a macro: elsewhere, or among the
// arguments of a macro, the name it asks for may be made of other macros.
func asksIn(line []byte) ([]string, bool) {
	start := condition.FindIndex(line)
	if start == nil && !constant.Match(line) {
		return nil, !mentionsAsking(tested.ReplaceAll(line, []byte(answered)))
	}
	if start != nil {
		line = defined.ReplaceAll(line[start[1]:], []byte(answered))
	}
	var asks []string
	for _, m := range call.FindAllSubmatch(line, -1) {
		asks = append(asks, string(bytes.Join(m[1:], nil))) // one of the two is empty
	}
	rest := call.ReplaceAll(line, []byte(answered))
	if start != nil && applied.Match(rest) {
		return nil, false
	}
	return asks, !mentionsAsking(rest)
}

// mentionsAsking reports whether text holds __has_include, __has_include_next or either half of one cut in two, as ##
// would join them: a name one of them starts or ends with.
func mentionsAsking(text []byte) bool {
	return slices.ContainsFunc(asksPieces, func(piece string) bool {
		for rest := text; ; {
			at := bytes.Index(rest, []byte(piece))
			if at < 0 {
				return false
			}
			end := at + len(piece)
			from := bytes.LastIndexFunc(rest[:at], notWord) + 1
			more := bytes.IndexFunc(rest[end:], notWord)
			if more < 0 {
				more = len(rest) - end
			}
			name := string(rest[from : end+more])
			if strings.HasPrefix(asksNext, name) || strings.HasSuffix(asksNext, name) || strings.HasSuffix(asksMark, name) {
				return true
			}
			rest = rest[end+more:]
		}
	})
}

// notWord reports whether r is no part of a name.
func notWord(r rune) bool {
	return r != '_' && (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z')
}
