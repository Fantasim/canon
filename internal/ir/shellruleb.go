package ir

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// shellVerdict is stage E's judgement of one string (SHELL.md SH-25): why it is refused, shellOK when written; envChar's first refused character; envLine's line length.
type shellVerdict struct {
	why  shellRefusal
	char rune
	n    int
}

// envVerdict is rule B's judgement of the env line name=s (SHELL.md SH-23, SH-24), implemented here alone (SH-25), in SH-25's precedence: U+0000, a refused character, white space or U+FEFF at an end, a line past 65,535 bytes.
func envVerdict(name, s string) shellVerdict {
	switch i := strings.IndexFunc(s, envRefusedRune); {
	case strings.IndexByte(s, 0) >= 0:
		return shellVerdict{why: refuseNul}
	case i >= 0:
		r, _ := utf8.DecodeRuneInString(s[i:])
		return shellVerdict{why: refuseEnvChar, char: r}
	case envEnds(s):
		return shellVerdict{why: refuseEnvEnd}
	case len(name)+1+len(s) > envLineMax:
		return shellVerdict{why: refuseEnvLine, n: len(name) + 1 + len(s)}
	}
	return shellVerdict{}
}

// envRefusedRune reports a character rule B refuses anywhere: a C0 control, DEL or a C1 control (unicode.IsControl's exact set), or one of envRefusedAnywhere.
func envRefusedRune(r rune) bool { return unicode.IsControl(r) || envRefusedAnywhere[r] }

// envEnds reports a string that starts or ends with a character of Unicode's White_Space property or U+FEFF.
func envEnds(s string) bool {
	first, _ := utf8.DecodeRuneInString(s)
	last, _ := utf8.DecodeLastRuneInString(s)
	return s != "" && (envEndRune(first) || envEndRune(last))
}

func envEndRune(r rune) bool { return unicode.Is(unicode.White_Space, r) || envRefusedAtEnd[r] }

// bashVerdict is a bash file's judgement of a string (SH-19, SH-25): a shell variable cannot hold U+0000; a key is also refused empty, which bash refuses as a subscript.
func bashVerdict(s string, key bool) shellVerdict {
	switch {
	case strings.IndexByte(s, 0) >= 0:
		return shellVerdict{why: refuseNul}
	case key && s == "":
		return shellVerdict{why: refuseEmptyKey}
	}
	return shellVerdict{}
}

// ShellStringRefused reports a string s that stage E refuses in a bash or env file (SHELL.md SH-25): under env, rule B on the line name=s (SH-23, SH-24); under bash, U+0000, or an empty key. gen/sh's defect check; stage E's walk reports the finding.
func ShellStringRefused(env bool, name, s string, key bool) bool {
	if env {
		return envVerdict(name, s).why != shellOK
	}
	return bashVerdict(s, key).why != shellOK
}
