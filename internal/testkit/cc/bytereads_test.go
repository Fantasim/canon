package cc_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// runtimeMembers is a runtime header's structure over a file.
const runtimeMembers = "typedef struct {\n    const uint8_t *p, *end;\n} canon_bin_cursor;\n"

// ADR-0031 §5.4: a generated file indexes and dereferences no pointer to bytes, whatever its name, and passes one on.
func TestByteReads(t *testing.T) {
	t.Parallel()
	head := "static uint32_t f(const uint8_t *q, const uint8_t **pp, canon_bin_cursor *c, void *v) {\n    "
	for _, body := range []string{
		"return q[0];", "return *q;", "return (uint32_t)*q;", "return *(q + 1);", "x = 1u + *q;", "return **pp;", "return (*pp)[1];",
		"return pp[0][1];", "return c->p[0];", "return *c->p;", "return *(c->end - 1);",
		"union { uint16_t half[2]; uint32_t word; } as;\n    as.half[0] = (uint16_t)(q[0] | q[1] << 8);\n    return as.word;",
		"union { struct four s; uint32_t word; } as;\n    as.s.a = q[0];\n    return as.word;",
		"double d;\n    unsigned char *to = (unsigned char *)v;\n    for (i = 0; i < 8; ++i) to[i] = q[i];",
		"const void *w = q;\n    const uint32_t *u = w;\n    return *u;",
		"const uint8_t *const a = q, *b = q;\n    return b[0];",
		"return ((const uint8_t *)v)[0];", "return *q == 1u;", "return *q++ != 1u;", "return *++q;", "return *--q;", "return (q + 4)[0];",
		"return 0[q];", "return q++[0];", "return q--[0];", "return (c->p + 4)[0];", "return 0[c->p];", "return *++c->p;",
		"const char *s = (const char *)q;\n    return s[0];", "char *s = (char *)c->p;\n    return *s;", "return *(const unsigned char *)v;", "return *((const uint8_t *)v + 1);",
	} {
		if len(cc.ByteReads(runtimeMembers, head+body+"\n}\n")) == 0 {
			t.Errorf("not found: %q", body)
		}
	}
	for _, text := range []string{
		"static void k(uint8_t *out, uint8_t *to, const uint8_t **pp) {\n    *out = 1u;\n    (*out) = 2u;\n    to[0] = 3u;\n    const uint8_t *p = *pp;\n    out->b = *p++ != 0u;\n}\n",
		head + "return canon_bin_le32(q) + canon_bin_le32(c->p + 4) + canon_bin_le32(*pp);\n}\n",
		head + "const uint8_t *p = q;\n    *pp = p + 4;\n    c->p = *pp;\n    return (uint32_t)(c->end - p) * 2u;\n}\n",
		"void g(const uint8_t *q);\n#ifdef __cplusplus\nextern \"C\" {\n#endif\nstatic void k(uint32_t *q) { *q = '{'; }\n",
		"static inline int a(const uint8_t *q) { return 0; }\nstatic inline void k(uint32_t *q) { *q = 1u; }\n",
		head + "const char *s = (const char *)text;\n    return s[0] + at(q + 4)[0] + at1[q0] + q0[0];\n}\n",
		head + "return canon_bin_bit(q, 1u);\n}\nstatic uint32_t g(const uint32_t *q) {\n    return q[0] + *q;\n}\n",
		"static inline void h(void) {\n    (void)*(const volatile unsigned char *)&a_d_B_L0123456789abcdef;\n}\n",
		"static void h(char *out) {\n    *out = 'a';\n    return ((const char *)out)[0];\n}\n",
	} {
		if found := cc.ByteReads(runtimeMembers, text); len(found) != 0 {
			t.Errorf("found %v in %q", found, text)
		}
	}
}
