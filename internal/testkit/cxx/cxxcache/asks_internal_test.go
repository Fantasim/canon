package cxxcache

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Every form of __has_include is either one whose header the key looks for, or makes the file one no key covers.
func TestAskedHeaders(t *testing.T) {
	keyed := map[string][]string{
		"int include;\n#include <a.h>\n#if __has_builtin(x) && __has_attribute(y)\n#endif\n":   nil,
		"#if __has_include(<a.h>) || defined(X) && __has_include_next ( \"b/c.h\" )\n#endif\n": {"a.h", "b/c.h"},
		"# \telif (defined X || Y) && \\\n  !__has_include(<a.h>) // of X\n":                   {"a.h"},
		"#ifdef __has_include\n#endif // __has_include\n":                                      nil,
		"#ifndef __has_include_next\n#endif /* __has_include_next */\n":                        nil,
		"#if defined(__has_include) && 1\n#elif !defined __has_include\n#endif\n":              nil,
		"#  define HAS_A __has_include(<a.h>)\n":                                               {"a.h"},
		"/* the\n   __has_include argument (GCC).  */\n// __has_include\n":                     nil,
		"#error \"the __has_include check\"\n":                                                 nil,
		"#define HAS_TYPE(NAME) template<class> \\\n struct __has_##NAME : false_type { };\n":  nil,
		"#define HAS_TYPE(NAME) template<class T> struct __has_##NAME<T> : true_type { };\n":   nil,
		"/**/ #ifdef __has_include\n#endif /***/\n/** the\n * __has_include **/\n":             nil,
		"#define HAS __has_include(<a/b-c++.h>)\n":                                             {"a/b-c++.h"},
		"int x; /* a\n*/\n#if __has_include(<a.h>)\n#endif\n":                                  {"a.h"},
	}
	for text, want := range keyed {
		if c := asked(t, text); c.unstable || !slices.Equal(c.asks, want) {
			t.Errorf("%q: asks %q, unstable %t, want %q", text, c.asks, c.unstable, want)
		}
	}
	for _, text := range []string{
		"#if __has_include(NAME)\n",
		"#if __has_include(\"/usr/a.h\")\n",
		"#if __has_include(</usr/a.h>)\n",
		"#define HAS __has_include\n#if HAS(<a.h>)\n",
		"#define HAS(x) __has_include(x)\n",
		"#define HAS(x) __has_include x\n#if HAS((<a.h>))\n",
		"#define HAS(x) __has_include(<x>)\n#if HAS(a.h)\n",
		"#if ID(__has_include(<a.h>))\n",
		"#if __has_include \\\n (NAME)\n",
		"#if __has_\\\ninclude(NAME)\n",
		"#define HAS __has_\\ \t\ninclude\n",
		"#define HAS __has_??/\ninclude\n",
		"// a trigraph??/\n#define HAS __has_include\n",
		"#if __has_include /* a\n b */ (<a.h>)\n",
		"#if __has_include /* a */ (<a.h>)\n",
		"#define HAS /* a\n b */ __has_include\n",
		"/*\n#if */ __has_include(<a.h>)\n",
		"int x; /*\n#if */ #define HAS(x) __has_include(<x>)\n",
		"int x; /*\n// */ #define HAS __has_include\n",
		"int x; /*\n#error */ #define HAS __has_include\n",
		"%:define HAS __has_include\n",
		"#define CAT(a, b) a##b\n#if CAT(__has_, include)(<a.h>)\n",
		"#define CAT(a, b) a##b\n#if CAT(__, has_include)(<a.h>)\n",
		"#if CAT(__has_include, _next)(<a.h>)\n",
		"#if CAT(__h, as_include_next)(<a.h>)\n",
		"const char* s = R\"(\n/*)\";\n#define HAS __has_include\n/**/\n",
		"#define HAS_IT(NAME) __has_##NAME\n",
		"int x; /* a\n/*/\n#define HAS __has_include\n/**/\n",
		"int x; /* a\n#endif /*/\n#define HAS __has_include\n/**/\n",
		"int x; /* a\n/**/\n#define HAS __has_include\n/**/\n",
		"int x; /* a\n/* b */\n#define HAS __has_include\n/* c */\n",
		"#define HAS __has_include(<a.h/**/>)\n",
		"#define HAS __has_include(<a.h\f>)\n",
		"#define HAS __has_include(<a.h\v>)\n",
		"#if ID/**/(__has_include(<a.h>))\n",
		"#define HAS(defined) defined __has_include\n#if HAS()(<a.h>)\n",
		"#define struct\n#define HAS(NAME) struct __has_##NAME\n#if HAS(include)(<a.h>)\n",
		"#define HAS(NAME) struct __has_##NAME:__has_include\n",
		"#if __has_include(<a.h>)__has_include\n",
		"#if defined(X)__has_include\n",
		"#if defined(X)__has_include(<a.h>)\n",
		"#define HAS __has_include(<a//b.h>)\n#if HAS.h>)\n",
		"#if ID$(__has_include(<a.h>))\n",
		"#if É(__has_include(<a.h>))\n",
		"#if \\u{c9}(__has_include(<a.h>))\n",
	} {
		if c := asked(t, text); !c.unstable {
			t.Errorf("%q: asks %q, and is keyed", text, c.asks)
		}
	}
}

// asked is the content of a file of text.
func asked(t *testing.T, text string) content {
	t.Helper()
	path := filepath.Join(t.TempDir(), beside)
	if err := os.WriteFile(path, []byte(text), readOnly); err != nil {
		t.Fatal(err)
	}
	c, _, err := readContent(path)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The clock is seen through a splice, blanks after the backslash or not, an #embed however its # is written, and no text is
// read that holds a zero byte or a carriage return alone, which ends a line. What a program or an archive holds is no source
// text: the bytes of a trigraph in one say nothing.
func TestUnstableText(t *testing.T) {
	for text, want := range map[string]bool{
		"__TI\\\nME__": true, "__TI\\ \t\nME__": true, "TI\\ ME": false, "??/": true, "!<arch>\n??/": false, "!<thin>\n": true,
		"a\r\nb\r\n": false, "// a\rb\n": true, "a\r": true, "// a\\\r\r\nb": true, "a\x00b": true, "!<arch>\n\r\x00": false,
		"#embed <a>": true, "# /* a\n b */ embed <a>": true, "%:embed <a>": true, "??=embed <a>": true, "#define embed": false,
	} {
		if c := asked(t, text); c.unstable != want {
			t.Errorf("%q: unstable %t, want %t", text, c.unstable, want)
		}
	}
}
