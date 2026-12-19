package shell

import (
	"strings"
)

// parseSet reads the output of a POSIX shell's set: one name='value' per variable, the value in
// single quotes (dash and busybox write a quote as '"'"', others as '\”'), a line break in it
// kept. Every variable is a scalar.
func parseSet(out []byte) (map[string]Var, error) {
	vars := map[string]Var{}
	for pos := 0; pos < len(out); {
		name, next, err := scanName(out, pos)
		if err != nil {
			return nil, err
		}
		value, next, err := scanValue(out, next)
		if err != nil {
			return nil, err
		}
		vars[name] = Var{Kind: KindScalar, Value: value}
		pos = next
	}
	return vars, nil
}

// isNameByte reports whether c can be in a variable name; digit says whether a digit may be.
func isNameByte(c byte, digit bool) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || digit && c >= '0' && c <= '9'
}

// scanName reads name= at pos and returns the name and the position after the =.
func scanName(out []byte, pos int) (string, int, error) {
	end := pos
	for end < len(out) && isNameByte(out[end], end > pos) {
		end++
	}
	if end == pos || end >= len(out) || out[end] != nameEnd {
		return "", 0, errSetOutput
	}
	return string(out[pos:end]), end + 1, nil
}

// scanValue reads a shell word up to its newline outside quotes: single quotes keep every byte,
// double quotes and the unquoted text take a backslash as an escape. It returns the value and the
// position after the newline.
func scanValue(out []byte, pos int) (string, int, error) {
	var sb strings.Builder
	var quote byte
	for i := pos; i < len(out); i++ {
		c := out[i]
		switch {
		case quote == 0 && c == lineEnd:
			return sb.String(), i + 1, nil
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote != 0 && quote == c:
			quote = 0
		case c == '\\' && quote != '\'' && i+1 < len(out):
			i++
			sb.WriteByte(out[i])
		default:
			sb.WriteByte(c)
		}
	}
	if quote != 0 {
		return "", 0, errSetOutput
	}
	return sb.String(), len(out), nil
}
