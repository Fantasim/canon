/* The driver of canon_c_bin.c's tests, the runtime compiled into it so that its static parts are reached too. stdin is a
 * series of cases, one line each, its fields separated by tabs; each prints one line. A file, an item or a scratch is a heap
 * block of its exact length, so that AddressSanitizer sees a read or a write past it.
 *   crc <hex>                                  the CRC-32C, in hexadecimal
 *   crcs <hex>                                 a hash of the CRCs of the bytes' first 0 to 4096, at offsets 0 to 7
 *   utf8 <hex>                                 1 or 0
 *   file <label> <reader> <claimed> <schema> <hex>   Open's verdict: "ok <rows> <chunks>", the refusal's text, or its variant
 *                                              and offset where the template holds a site; claimed is the length given, 0 for the bytes'
 *   need <the same>                            the scratch that verdict needs, then the verdict
 *   item <op> <a> <b> <hex>                    one checked read: its value and the bytes left, or the refusal's text
 *   judge <strs|ints> <scratch bytes> <hex>    a map's keys, one after another to the bytes' end
 *   tree <scratch bytes> <hex>                 a recursive map, by its levels in the scratch
 *   text <code> <template or -> <cap> <offset> <args>...   canon_bin_fail, then canon_bin_render into cap bytes */
#include <inttypes.h>
#include <stdio.h>
#include <stdlib.h>

#include "canon_c_bin.c"

#include "bin_rows.h"

#define MAX_FIELDS 16

/* A type's name, compiled out with the texts as a generated reader's is. */
#ifdef CANON_BIN_NO_TEXT
#define TYPE(s) NULL
#else
#define TYPE(s) (s)
#endif

static char *line;
static size_t line_cap;

static void *block(size_t n) {
    void *p = malloc(n == 0u ? 1u : n);
    if (p == NULL) exit(2);
    return p;
}

/* The next line, without its line break; false at the end. */
static bool next_line(void) {
    size_t n = 0u;
    int c;
    while ((c = getchar()) != EOF && c != '\n') {
        if (n + 1u >= line_cap) {
            line_cap = line_cap == 0u ? 4096u : 2u * line_cap;
            line = (char *)realloc(line, line_cap);
            if (line == NULL) exit(2);
        }
        line[n++] = (char)c;
    }
    if (line != NULL) line[n] = '\0';
    return c != EOF;
}

static int split(char *fields[MAX_FIELDS]) {
    int n = 1;
    char *p;
    fields[0] = line;
    for (p = line; *p != '\0'; ++p) {
        if (*p != '\t') continue;
        *p = '\0';
        if (n == MAX_FIELDS) exit(2);
        fields[n++] = p + 1;
    }
    return n;
}

static uint8_t nibble(char c) { return (uint8_t)(c <= '9' ? c - '0' : c - 'a' + 10); }

/* The bytes of a hexadecimal field in a block of exactly their count. */
static uint8_t *bytes_of(const char *hex, size_t *n) {
    size_t i;
    uint8_t *b;
    *n = canon_str_of(hex).len / 2u;
    b = (uint8_t *)block(*n);
    for (i = 0u; i < *n; ++i) b[i] = (uint8_t)(nibble(hex[2u * i]) << 4 | nibble(hex[2u * i + 1u]));
    return b;
}

/* The variant and the offset of a refusal the runtime holds no text for, else its text. */
static void print_refusal(const canon_bin_error *e, const char *label) {
#ifdef CANON_BIN_NO_TEXT
    int i;
    (void)label;
    printf("%d %lu %u %s", (int)e->code, (unsigned long)e->offset, (unsigned)e->nargs, e->tmpl == NULL ? "-" : "text");
    for (i = 0; i < e->nargs; ++i) {
        const canon_bin_arg *a = &e->args[i];
        if (a->form != CANON_BIN_TEXT_ARG) {
            printf(" %" PRIu64, a->num);
        } else {
            printf(" %s:%.*s", a->text == NULL ? "null" : "text", (int)a->len, a->text == NULL ? "" : a->text);
        }
    }
    printf("\n");
#else
    static const struct {
        canon_bin_code code;
        char name[14];
    } sites[] = {{CANON_BIN_VALUE, "value"},
                 {CANON_BIN_BYTE_LENGTH, "byteLength"},
                 {CANON_BIN_ELEMENT_COUNT, "elementCount"},
                 {CANON_BIN_NO_ENTRY, "noEntry"},
                 {CANON_BIN_UNKNOWN_VALUE, "unknownValue"}};
    char *text;
    size_t i, n;
    for (i = 0u; i < sizeof sites / sizeof sites[0]; ++i) {
        if (sites[i].code == e->code) {
            printf("%s %lu\n", sites[i].name, (unsigned long)e->offset);
            return;
        }
    }
    n = canon_bin_render(e, label, NULL, 0u);
    text = (char *)block(n + 1u);
    if (canon_bin_render(e, label, text, n + 1u) != n) exit(3);
    printf("%s\n", text);
    free(text);
#endif
}

/* ---- files ---- */

/* The head, then each chunk and its rows, as Open reads them. */
static bool read_file(const reader *r, const uint8_t *b, size_t len, const char *schema, canon_bin_scratch *s,
                      canon_bin_head *h, canon_bin_error *err) {
    canon_bin_expect want = r->want;
    canon_bin_chunk k;
    uint32_t c, j;
    want.schema_len = (uint16_t)canon_str_of(schema).len;
    if (!canon_bin_read_head(h, b, len, &want, schema, r->id, err)) return false;
    for (c = 0u; c < h->chunks; ++c) {
        if (!canon_bin_read_chunk(h, c, &k, err)) return false;
        for (j = 0u; j < k.rows; ++j) {
            canon_bin_cursor cur;
            canon_bin_row(&k, j, &cur, err);
            if (!r->row(&cur, s, &h->k, k.first + j) || !canon_bin_end_row(&cur, k.first + j)) return false;
        }
    }
    return true;
}

/* What the reads after Open give: the file's length, each row's bytes in file order, each key found at its row and, for a
 * String key, its prefix and its extension at none. */
static void check_open(const canon_bin_head *h, size_t len) {
    const uint8_t *b = h->k.b;
    const uint32_t rows = h->k.rows;
    uint32_t i, n, row = rows;
    if (canon_bin_file_end(b, h->head, h->dir, rows) != len || h->dir != canon_bin_directory(b)) exit(4);
    for (i = 0u; i < rows; ++i) {
        const uint8_t *p = canon_bin_row_at(b, h->head, h->dir, rows, i, &n);
        if (p < b + h->head || p + n > b + len) exit(5);
        if (i > 0u && i % 256u != 0u && p != canon_bin_row_at(b, h->head, h->dir, rows, i - 1u, &row) + row) exit(6);
        if (h->k.form == CANON_BIN_KEYS_NONE) continue;
        row = rows;
        if (h->k.form == CANON_BIN_KEYS_STRING) {
            canon_str key = canon_bin_key_str(&h->k, i);
            if (!canon_bin_find_str(&h->k, key, &row) || row != i) exit(7);
            if (key.len > 0u) {
                key.len -= 1u;
                if (canon_bin_find_str(&h->k, key, &row) && row == i) exit(8);
            }
        } else if (!canon_bin_find_int(&h->k, canon_bin_key_int(&h->k, i), &row) || row != i ||
                   canon_bin_find_int(&h->k, INT64_MAX, &row) || canon_bin_find_int(&h->k, INT64_MIN, &row)) {
            exit(9);
        }
    }
}

/* Open's verdict with the scratch ScratchSize gives; with four bytes less, a file that needs one is refused with `scratch`. */
static void file_case(char *f[MAX_FIELDS]) {
    const reader *r = &kReaders[strtoul(f[2], NULL, 10)];
    size_t own, need;
    uint8_t *b = bytes_of(f[5], &own);
    const uint64_t claimed = strtoull(f[3], NULL, 10);
    const size_t len = claimed == 0u ? own : (size_t)claimed;
    canon_bin_scratch s;
    canon_bin_head h;
    canon_bin_error err;
    uint32_t *words;
    canon_bin_scratch_measure(&s);
    (void)read_file(r, b, len, f[4], &s, &h, &err);
    need = canon_bin_need(&s);
    if (need > 4u * len) exit(10);
    if (f[0][0] == 'n') printf("need %lu: ", (unsigned long)need);
    if (need > 0u) {
        words = (uint32_t *)block(need - 4u);
        canon_bin_scratch_open(&s, words, need - 4u);
        if (read_file(r, b, len, f[4], &s, &h, &err)) exit(11);
        free(words);
    }
    words = (uint32_t *)block(need);
    canon_bin_scratch_open(&s, words, need);
    if (read_file(r, b, len, f[4], &s, &h, &err)) {
        if (err.code != CANON_BIN_OK || s.held != 0u) exit(12);
        check_open(&h, len);
        printf("ok %lu %lu\n", (unsigned long)h.k.rows, (unsigned long)h.chunks);
    } else {
        print_refusal(&err, f[1]);
    }
    free(words);
    free(b);
}

/* ---- items ---- */

static canon_bin_code ordinal_code(const char *name) {
    switch (name[0]) {
    case 'm': return CANON_BIN_MEMBER;
    case 'c': return CANON_BIN_CASE;
    case 's': return CANON_BIN_SELECTOR;
    default: return CANON_BIN_ARM;
    }
}

/* A float's bits, on the little-endian hosts these tests run on. */
static uint64_t bits_of(const void *v, size_t n) {
    const unsigned char *p = (const unsigned char *)v;
    uint64_t u = 0u;
    while (n > 0u) u = u << 8 | p[--n];
    return u;
}

/* One checked read of op from the item's first byte, printed, and the same read again by the decoders that check nothing. */
static bool read_item(canon_bin_cursor *c, const char *op, const char *a, const char *b) {
    const uint8_t *again = c->p, *bits = NULL;
    const canon_str name = canon_str_of(op);
    uint64_t u = 0u;
    int64_t i = 0;
    uint32_t n = 0u;
    bool yes = false;
    double d = 0.0, d2 = 0.0;
    float g = 0.0f, g2 = 0.0f;
    canon_str t;
    if (canon_str_eq(name, canon_str_of("uvarint"))) {
        if (!canon_bin_read_uvarint(c, &u) || canon_bin_get_uvarint(&again) != u) return false;
        printf("%" PRIu64, u);
    } else if (canon_str_eq(name, canon_str_of("int"))) {
        if (!canon_bin_read_int(c, strtoll(a, NULL, 10), strtoll(b, NULL, 10), TYPE("UInt16"), &i)) return false;
        if (canon_bin_get_svarint(&again) != i) return false;
        printf("%" PRId64, i);
    } else if (canon_str_eq(name, canon_str_of("uint"))) {
        if (!canon_bin_read_uint(c, strtoull(a, NULL, 10), TYPE("UInt16"), &u)) return false;
        canon_bin_skip_varint(&again);
        printf("%" PRIu64, u);
    } else if (canon_str_eq(name, canon_str_of("ordinal"))) {
        if (!canon_bin_read_ordinal(c, (uint32_t)strtoul(a, NULL, 10), ordinal_code(b), TYPE("UInt16"), &n)) return false;
        canon_bin_skip_varint(&again);
        printf("%lu", (unsigned long)n);
    } else if (canon_str_eq(name, canon_str_of("count"))) {
        if (!canon_bin_read_count(c, (uint32_t)strtoul(a, NULL, 10), &n)) return false;
        canon_bin_skip_varint(&again);
        printf("%lu", (unsigned long)n);
    } else if (canon_str_eq(name, canon_str_of("bits"))) {
        if (!canon_bin_read_bits(c, (uint32_t)strtoul(a, NULL, 10), &bits) || bits != again) return false;
        for (n = 0u; n < strtoul(a, NULL, 10); ++n) printf("%d", canon_bin_bit(bits, n) ? 1 : 0);
        again = c->p;
    } else if (canon_str_eq(name, canon_str_of("byte01"))) {
        if (!canon_bin_read_byte01(c, &yes)) return false;
        printf("%d", yes ? 1 : 0);
        again = c->p;
    } else if (canon_str_eq(name, canon_str_of("f64"))) {
        if (!canon_bin_read_f64(c, &d)) return false;
        canon_bin_get_f64(&again, &d2);
        if (d2 < d || d2 > d) return false;
        printf("%016" PRIx64, bits_of(&d, sizeof d));
    } else if (canon_str_eq(name, canon_str_of("f32"))) {
        if (!canon_bin_read_f32(c, &g)) return false;
        canon_bin_get_f32(&again, &g2);
        if (g2 < g || g2 > g) return false;
        printf("%08" PRIx64, bits_of(&g, sizeof g));
    } else if (canon_str_eq(name, canon_str_of("str"))) {
        if (!canon_bin_read_str(c, &t) || !canon_str_eq(canon_bin_get_str(&again), t)) return false;
        printf("%lu %.*s", (unsigned long)t.len, (int)t.len, t.ptr);
    } else if (canon_str_eq(name, canon_str_of("enter"))) {
        for (i = strtoll(a, NULL, 10); i > 0; --i) {
            if (!canon_bin_enter(c)) return false;
        }
        if (!canon_bin_leaf(c)) return false;
        printf("%lu", (unsigned long)c->level);
        if (c->level > 0u) {
            canon_bin_leave(c);
            if (!canon_bin_enter(c)) return false;
        }
    } else {
        exit(2);
    }
    if (again != c->p) exit(13);
    return true;
}

static void clear(canon_bin_error *err) {
    err->code = CANON_BIN_OK;
    err->value = 0u;
    err->nargs = 0u;
}

/* A cursor over the n bytes at b as one row, at level 0. */
static canon_bin_cursor over(const uint8_t *b, size_t n, canon_bin_error *err) {
    canon_bin_cursor c;
    clear(err);
    c.file = b;
    c.p = b;
    c.end = b + n;
    c.err = err;
    c.level = 0u;
    return c;
}

static void item_case(char *f[MAX_FIELDS]) {
    size_t n;
    uint8_t *b = bytes_of(f[4], &n);
    canon_bin_error err;
    canon_bin_cursor c = over(b, n, &err);
    if (read_item(&c, f[1], f[2], f[3])) {
        printf(" left %lu\n", (unsigned long)canon_bin_left(&c));
    } else if (err.code == CANON_BIN_OK) {
        printf("the unchecked decoder differs\n");
    } else {
        print_refusal(&err, "item.cbin");
    }
    free(b);
}

/* ---- the scratch ---- */

/* A map's keys, one after another to the bytes' end, in size bytes of scratch. */
static void judge_case(char *f[MAX_FIELDS]) {
    const bool strs = f[1][0] == 's';
    const size_t size = (size_t)strtoull(f[2], NULL, 10);
    size_t len;
    uint8_t *b = bytes_of(f[3], &len);
    uint32_t *words = (uint32_t *)block(size);
    uint32_t n = 0u;
    canon_bin_error err;
    canon_bin_cursor c = over(b, len, &err);
    canon_bin_scratch s;
    canon_str t;
    uint64_t u;
    canon_bin_scratch_open(&s, words, size);
    while (c.p != c.end) {
        const uint32_t at = canon_bin_offset(&c);
        if (!(strs ? canon_bin_read_str(&c, &t) : canon_bin_read_uvarint(&c, &u)) || !canon_bin_push(&s, at, &err)) break;
        ++n;
    }
    if (canon_bin_judge(&s, 0u, n, strs ? canon_bin_compare_strs : canon_bin_compare_varints, b, &err)) {
        printf("ok %lu\n", (unsigned long)canon_bin_need(&s));
    } else {
        print_refusal(&err, "keys.cbin");
    }
    if (s.held != 0u) exit(14);
    free(words);
    free(b);
}

/* A level of a recursive map: its mark, its count and how many of its keys and of its values are read, four words. */
#define LEVEL 4u

/* {String: tree}: a count, its keys, then its values, each a tree; its levels and its keys share the scratch, no stack. */
static bool read_tree(canon_bin_cursor *c, canon_bin_scratch *s) {
    uint32_t top[512]; /* each open level's word in the scratch: what a generated reader keeps in the level itself */
    uint32_t keys[512], values[512], counts[512];
    canon_str key;
    uint32_t depth = 0u, i;
    bool down = true;
    for (;;) {
        if (down) {
            const uint32_t at = canon_bin_offset(c);
            const uint32_t mark = (uint32_t)(s->held / 4u);
            if (!canon_bin_enter(c) || !canon_bin_charge(s, 4u * LEVEL, at, c->err)) break;
            top[depth] = mark;
            keys[depth] = values[depth] = counts[depth] = 0u;
            ++depth;
            for (i = 0u; s->words != NULL && i < LEVEL; ++i) s->words[mark + i] = 0xFFFFFFFFu;
            if (!canon_bin_read_count(c, 1u, &counts[depth - 1u])) break;
            for (i = 0u; i < counts[depth - 1u]; ++i) {
                const uint32_t to = canon_bin_offset(c);
                if (!canon_bin_read_str(c, &key) || !canon_bin_push(s, to, c->err)) break;
                ++keys[depth - 1u];
            }
            if (!canon_bin_judge(s, (uint64_t)(top[depth - 1u] + LEVEL) * 4u, keys[depth - 1u], canon_bin_compare_strs, c->file,
                                 c->err)) {
                break;
            }
        }
        down = values[depth - 1u] < counts[depth - 1u];
        if (down) {
            ++values[depth - 1u];
            continue;
        }
        --depth;
        canon_bin_leave(c);
        s->held = (uint64_t)top[depth] * 4u;
        if (depth == 0u) return true;
    }
    return false;
}

static void tree_case(char *f[MAX_FIELDS]) {
    const size_t size = (size_t)strtoull(f[1], NULL, 10);
    size_t len;
    uint8_t *b = bytes_of(f[2], &len);
    uint32_t *words = (uint32_t *)block(size);
    canon_bin_error err;
    canon_bin_cursor c = over(b, len, &err);
    canon_bin_scratch s;
    size_t need;
    canon_bin_scratch_measure(&s);
    (void)read_tree(&c, &s);
    need = canon_bin_need(&s);
    c = over(b, len, &err);
    canon_bin_scratch_open(&s, words, size);
    printf("need %lu: ", (unsigned long)need);
    if (read_tree(&c, &s) && canon_bin_end_row(&c, 0u)) {
        printf("ok\n");
    } else {
        print_refusal(&err, "tree.cbin");
    }
    free(words);
    free(b);
}

/* ---- texts ---- */

#ifndef CANON_BIN_NO_TEXT
/* An argument: u<number>, i<signed number>, or t<text>. */
static void argument(canon_bin_arg *a, const char *s) {
    if (s[0] == 'u') {
        canon_bin_set_unsigned(a, strtoull(s + 1, NULL, 10));
    } else if (s[0] == 'i') {
        canon_bin_set_signed(a, strtoll(s + 1, NULL, 10));
    } else {
        canon_bin_set_static(a, s + 1);
    }
}

static void text_case(char *f[MAX_FIELDS], int n) {
    const size_t cap = (size_t)strtoull(f[3], NULL, 10);
    char *buf = (char *)block(cap);
    canon_bin_arg args[3];
    canon_bin_error err;
    size_t whole;
    int i;
    clear(&err);
    for (i = 5; i < n; ++i) argument(&args[i - 5], f[i]);
    if (canon_bin_fail(&err, (canon_bin_code)atoi(f[1]), (uint32_t)strtoul(f[4], NULL, 10), f[2][0] == '-' ? NULL : f[2], args,
                       (uint8_t)(n - 5)) ||
        canon_bin_fail(&err, CANON_BIN_NOT_DATA, 1u, NULL, NULL, 0u)) {
        exit(15);
    }
    whole = canon_bin_render(&err, "the/data.cbin", buf, cap);
    printf("%lu %s\n", (unsigned long)whole, cap == 0u ? "" : buf);
    free(buf);
}
#endif

/* A hash (FNV-1a over 32-bit words) of the CRCs of every length from 0 to 4096 at every offset from 0 to 7. */
static uint32_t crcs(const uint8_t *b) {
    uint32_t h = 2166136261u, at, n;
    for (at = 0u; at < 8u; ++at) {
        for (n = 0u; n <= 4096u; ++n) h = (h ^ canon_bin_crc32c(b + at, n)) * 16777619u;
    }
    return h;
}

int main(void) {
    while (next_line()) {
        char *f[MAX_FIELDS] = {NULL};
        const int n = split(f);
        const canon_str op = canon_str_of(f[0]);
        size_t len;
        uint8_t *b;
        if ((canon_str_eq(op, canon_str_of("file")) || canon_str_eq(op, canon_str_of("need"))) && n == 6) {
            file_case(f);
        } else if (canon_str_eq(op, canon_str_of("item")) && n == 5) {
            item_case(f);
        } else if (canon_str_eq(op, canon_str_of("judge")) && n == 4) {
            judge_case(f);
        } else if (canon_str_eq(op, canon_str_of("tree")) && n == 3) {
            tree_case(f);
#ifndef CANON_BIN_NO_TEXT
        } else if (canon_str_eq(op, canon_str_of("text")) && n >= 5 && n <= 8) {
            text_case(f, n);
#endif
        } else if (n == 2) {
            b = bytes_of(f[1], &len);
            if (canon_str_eq(op, canon_str_of("crc"))) {
                printf("%08lx\n", (unsigned long)canon_bin_crc32c(b, (uint32_t)len));
            } else if (canon_str_eq(op, canon_str_of("crcs")) && len == 4103u) {
                printf("%08lx\n", (unsigned long)crcs(b));
            } else if (canon_str_eq(op, canon_str_of("utf8"))) {
                printf("%d\n", canon_bin_utf8(b, (uint32_t)len) ? 1 : 0);
            } else {
                return 2;
            }
            free(b);
        } else {
            return 2;
        }
    }
    free(line);
    return 0;
}
