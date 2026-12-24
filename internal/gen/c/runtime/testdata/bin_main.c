/* The driver of canon_c_bin.c's tests, the runtime compiled into it so that its static parts are reached too. stdin is a
 * series of cases, one line each, its fields separated by tabs; each prints one line. A file, an item or a scratch is a heap
 * block of its exact length, so that AddressSanitizer sees a read or a write past it.
 *   crc <hex>                                  the CRC-32C, in hexadecimal
 *   crcs <hex>                                 a hash of the CRCs of the bytes' first 0 to 4096, at offsets 0 to 7
 *   utf8 <hex>                                 1 or 0
 *   file <label> <reader> <claimed> <schema> <hex>   Open's verdict: "ok <rows> <chunks>", then a table's retired bits, or the
 *                                              refusal; claimed is the length given, 0 for the bytes'
 *   need <the same>                            the scratch that verdict needs, then the verdict
 *   null <the same>                            the refusal of a NULL file of claimed bytes, or "trap"
 *   item <op> <a> <b> <hex>                    one checked read: its value and the bytes left, or the refusal's text
 *   bound <op> <a> <hex>                       one decoder of a handle's bytes, which end at the hex's: its value and the bytes left,
 *                                              "no" where it gives false, "trap" where it traps
 *   place <size> <from> <at> <file or ->       canon_bin_place in a file of size bytes, or in none: the offset, or "no"
 *   judge <strs|ints> <scratch bytes> <hex>    a map's keys, one after another to the bytes' end
 *   tree <scratch bytes> <hex>                 a recursive map, by its levels in the scratch
 *   text <code> <template or -> <cap> <offset> <args>...   canon_bin_fail, then canon_bin_render into cap bytes
 * A refusal is printed as its offset, then its text, or its variant where the template holds a site. */
#include <inttypes.h>
#include <setjmp.h>
#include <stdio.h>
#include <stdlib.h>

/* A trap comes back to the case that meant one (bound_case, null_case). */
static jmp_buf trap_back;
static int trap_wanted;
static void trapped(void) {
    if (trap_wanted == 0) abort();
    longjmp(trap_back, 1);
}
#define CANON_C_TRAP() trapped()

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

/* Fills n bytes at p with a pattern the runtime writes nowhere; untouched tells whether they still hold it. */
static void dirty(void *p, size_t n) {
    unsigned char *to = (unsigned char *)p;
    while (n > 0u) to[--n] = 0xA5u;
}
static bool untouched(const void *p, size_t n) {
    const unsigned char *b = (const unsigned char *)p;
    while (n > 0u) {
        if (b[--n] != 0xA5u) return false;
    }
    return true;
}

static void clear(canon_bin_error *err) {
    err->code = CANON_BIN_OK;
    err->value = 0u;
    err->nargs = 0u;
}

/* A refusal's offset, then its variant where the runtime holds no text for it, else its text. */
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
            printf("%lu %s\n", (unsigned long)e->offset, sites[i].name);
            return;
        }
    }
    n = canon_bin_render(e, label, NULL, 0u);
    text = (char *)block(n + 1u);
    if (canon_bin_render(e, label, text, n + 1u) != n) exit(3);
    printf("%lu %s\n", (unsigned long)e->offset, text);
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
        dirty(&k, sizeof k);
        if (!canon_bin_read_chunk(h, c, &k, err)) {
            if (!untouched(&k, sizeof k)) exit(21); /* a chunk is written only when it holds */
            return false;
        }
        for (j = 0u; j < k.rows; ++j) {
            canon_bin_cursor cur;
            canon_bin_row(&k, j, &cur, err);
            if (!r->row(&cur, s, &h->k, k.first + j) || !canon_bin_end_row(&cur, k.first + j)) return false;
        }
    }
    return true;
}

/* read_file with its head and its error full of garbage: read_head clears both, an accepted file's error holds nothing, and
 * no refusal has a value of its own. */
static bool open_file(const reader *r, const uint8_t *b, size_t len, const char *schema, canon_bin_scratch *s,
                      canon_bin_head *h, canon_bin_error *err) {
    bool ok;
    dirty(h, sizeof *h);
    dirty(err, sizeof *err);
    ok = read_file(r, b, len, schema, s, h, err);
    if (err->value != 0u || ok != (err->code == CANON_BIN_OK)) exit(16);
    if (ok && (err->offset != 0u || err->nargs != 0u || err->tmpl != NULL)) exit(17);
    return ok;
}

#define NO_ROW 0xFFFFFFFEu

/* Whether find gave a row, which then holds the key looked for, or left row as it was. */
static bool found_or_left(bool found, uint32_t row, bool same) { return found ? row != NO_ROW && same : row == NO_ROW; }

/* An integer, code or ordinal key found at its row, the next one where some row holds it, and none past both ends. */
static bool finds_int(const canon_bin_keys *k, uint32_t i) {
    const int64_t key = canon_bin_key_int(k, i);
    uint32_t row = NO_ROW, next = NO_ROW, none = NO_ROW;
    bool found;
    if (!canon_bin_find_int(k, key, &row) || row != i) return false;
    found = canon_bin_find_int(k, key + 1, &next);
    if (!found_or_left(found, next, !found || canon_bin_key_int(k, next) == key + 1)) return false;
    return !canon_bin_find_int(k, INT64_MAX, &none) && !canon_bin_find_int(k, INT64_MIN, &none) && none == NO_ROW;
}

/* A String key found at its row, and its prefix one byte shorter where some row holds it. */
static bool finds_str(const canon_bin_keys *k, uint32_t i) {
    canon_str key = canon_bin_key_str(k, i);
    uint32_t row = NO_ROW, prefix = NO_ROW;
    bool found;
    if (!canon_bin_find_str(k, key, &row) || row != i) return false;
    if (key.len == 0u) return true;
    key.len -= 1u;
    found = canon_bin_find_str(k, key, &prefix);
    return found_or_left(found, prefix, !found || canon_str_eq(canon_bin_key_str(k, prefix), key));
}

/* What the reads after Open give: the file's length, each row's bytes in file order, each key found at its row and a key no
 * row has at none; a place the kind has none of is 0. */
static void check_open(const reader *r, const canon_bin_head *h, size_t len) {
    const uint8_t *b = h->k.b;
    const uint32_t rows = h->k.rows;
    canon_bin_error err;
    canon_bin_chunk k;
    canon_bin_cursor row;
    uint32_t i, n;
    clear(&err);
    dirty(&k, sizeof k);
    if (canon_bin_file_end(b, h->head, h->dir, rows) != len || h->dir != canon_bin_directory(b)) exit(4);
    if (h->k.form == CANON_BIN_KEYS_NONE && (h->k.keys != 0u || h->k.order != 0u)) exit(18);
    if (h->k.form != CANON_BIN_KEYS_STRING && h->k.text != 0u) exit(18);
    if (r->want.kind != CANON_BIN_KIND_TABLE && h->retired != 0u) exit(18);
    for (i = 0u; i < rows; ++i) {
        const uint8_t *p = canon_bin_row_at(b, h->head, h->dir, rows, i, &n);
        if (i % 256u == 0u && !canon_bin_read_chunk(h, i / 256u, &k, &err)) exit(5);
        canon_bin_row(&k, i % 256u, &row, &err);
        if (p != row.p || p + n != row.end) exit(6); /* row_at trusts the bytes the chunk's reader checked */
        if (h->k.form == CANON_BIN_KEYS_NONE) continue;
        if (!(h->k.form == CANON_BIN_KEYS_STRING ? finds_str(&h->k, i) : finds_int(&h->k, i))) exit(7);
    }
}

/* Open's verdict with the scratch ScratchSize gives. A file that needs one is refused with four bytes less, and with
 * `scratch`, given 0 bytes, for none whatever its size is said to be. */
static void file_case(char *f[MAX_FIELDS]) {
    const reader *r = &kReaders[strtoul(f[2], NULL, 10)];
    size_t own, need;
    uint8_t *b = bytes_of(f[5], &own);
    const uint64_t claimed = strtoull(f[3], NULL, 10);
    const size_t len = claimed == 0u ? own : (size_t)claimed;
    canon_bin_scratch s;
    canon_bin_head h;
    canon_bin_error err;
    uint32_t *words, i;
    canon_bin_scratch_measure(&s);
    (void)open_file(r, b, len, f[4], &s, &h, &err);
    need = canon_bin_need(&s);
    if (need / 4u > len) exit(10);
    if (f[0][0] == 'n') printf("need %lu: ", (unsigned long)need);
    if (need > 0u) {
        for (i = 1u; i <= 4u; ++i) { /* one byte short is short: the last position would end past the block */
            words = (uint32_t *)block(need - i);
            canon_bin_scratch_open(&s, words, need - i);
            if (open_file(r, b, len, f[4], &s, &h, &err)) exit(11);
            free(words);
        }
        canon_bin_scratch_open(&s, NULL, need);
        if (open_file(r, b, len, f[4], &s, &h, &err) || err.code != CANON_BIN_SCRATCH || err.args[0].num != 0u) exit(8);
    }
    words = (uint32_t *)block(need);
    canon_bin_scratch_open(&s, words, need);
    if (open_file(r, b, len, f[4], &s, &h, &err)) {
        if (s.held != 0u) exit(12);
        check_open(r, &h, len);
        printf("ok %lu %lu", (unsigned long)h.k.rows, (unsigned long)h.chunks);
        if (r->want.kind == CANON_BIN_KIND_TABLE) printf(" ");
        for (i = 0u; r->want.kind == CANON_BIN_KIND_TABLE && i < h.k.rows; ++i) printf("%d", canon_bin_bit(b + h.retired, i) ? 1 : 0);
        printf("\n");
    } else {
        print_refusal(&err, f[1]);
    }
    free(words);
    free(b);
}

static void null_case(char *f[MAX_FIELDS]) {
    const reader *r = &kReaders[strtoul(f[2], NULL, 10)];
    canon_bin_scratch s;
    canon_bin_head h;
    canon_bin_error err;
    canon_bin_scratch_measure(&s);
    trap_wanted = 1;
    if (setjmp(trap_back) != 0) {
        printf("trap\n");
    } else if (open_file(r, NULL, (size_t)strtoull(f[3], NULL, 10), f[4], &s, &h, &err)) {
        exit(22);
    } else {
        print_refusal(&err, f[1]);
    }
    trap_wanted = 0;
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

/* What a checked read writes. */
typedef struct item_out {
    const uint8_t *bits;
    canon_str t;
    uint64_t u;
    int64_t i;
    double d;
    float g;
    uint32_t n;
    bool yes;
} item_out;

/* One checked read of op from the item's first byte into o, printed, and the same read again by the decoders that check
 * nothing. */
static bool read_item(canon_bin_cursor *c, const char *op, const char *a, const char *b, item_out *o) {
    const uint8_t *again = c->p;
    const canon_str name = canon_str_of(op);
    int64_t deep;
    uint32_t j;
    double d2 = 0.0;
    float g2 = 0.0f;
    if (canon_str_eq(name, canon_str_of("uvarint"))) {
        if (!canon_bin_read_uvarint(c, &o->u) || canon_bin_get_uvarint(&again) != o->u) return false;
        printf("%" PRIu64, o->u);
    } else if (canon_str_eq(name, canon_str_of("int"))) {
        if (!canon_bin_read_int(c, strtoll(a, NULL, 10), strtoll(b, NULL, 10), TYPE("UInt16"), &o->i)) return false;
        if (canon_bin_get_svarint(&again) != o->i) return false;
        printf("%" PRId64, o->i);
    } else if (canon_str_eq(name, canon_str_of("uint"))) {
        if (!canon_bin_read_uint(c, strtoull(a, NULL, 10), TYPE("UInt16"), &o->u)) return false;
        (void)canon_bin_get_uvarint(&again);
        printf("%" PRIu64, o->u);
    } else if (canon_str_eq(name, canon_str_of("ordinal"))) {
        if (!canon_bin_read_ordinal(c, (uint32_t)strtoul(a, NULL, 10), ordinal_code(b), TYPE("UInt16"), &o->n)) return false;
        (void)canon_bin_get_uvarint(&again);
        printf("%lu", (unsigned long)o->n);
    } else if (canon_str_eq(name, canon_str_of("count"))) {
        if (!canon_bin_read_count(c, (uint32_t)strtoul(a, NULL, 10), &o->n)) return false;
        (void)canon_bin_get_uvarint(&again);
        printf("%lu", (unsigned long)o->n);
    } else if (canon_str_eq(name, canon_str_of("bits"))) {
        if (!canon_bin_read_bits(c, (uint32_t)strtoul(a, NULL, 10), &o->bits) || o->bits != again) return false;
        for (j = 0u; j < strtoul(a, NULL, 10); ++j) printf("%d", canon_bin_bit(o->bits, j) ? 1 : 0);
        again = c->p;
    } else if (canon_str_eq(name, canon_str_of("byte01"))) {
        if (!canon_bin_read_byte01(c, &o->yes)) return false;
        printf("%d", o->yes ? 1 : 0);
        again = c->p;
    } else if (canon_str_eq(name, canon_str_of("f64"))) {
        if (!canon_bin_read_f64(c, &o->d)) return false;
        canon_bin_get_f64(&again, &d2);
        if (d2 < o->d || d2 > o->d) return false;
        printf("%016" PRIx64, bits_of(&o->d, sizeof o->d));
    } else if (canon_str_eq(name, canon_str_of("f32"))) {
        if (!canon_bin_read_f32(c, &o->g)) return false;
        canon_bin_get_f32(&again, &g2);
        if (g2 < o->g || g2 > o->g) return false;
        printf("%08" PRIx64, bits_of(&o->g, sizeof o->g));
    } else if (canon_str_eq(name, canon_str_of("str"))) {
        if (!canon_bin_read_str(c, &o->t) || !canon_str_eq(canon_bin_get_str(&again), o->t)) return false;
        printf("%lu %.*s", (unsigned long)o->t.len, (int)o->t.len, o->t.ptr);
    } else if (canon_str_eq(name, canon_str_of("enter"))) {
        for (deep = strtoll(a, NULL, 10); deep > 0; --deep) {
            if (!canon_bin_enter(c)) return false;
        }
        if (!canon_bin_leaf(c)) return false;
        printf("%lu", (unsigned long)c->level);
        j = c->level;
        if (j > 0u) {
            canon_bin_leave(c);
            if (c->level != j - 1u || !canon_bin_enter(c) || c->level != j) exit(19);
        }
    } else {
        exit(2);
    }
    if (again != c->p) exit(13);
    return true;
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
    item_out o;
    dirty(&o, sizeof o);
    if (read_item(&c, f[1], f[2], f[3], &o)) {
        printf(" left %lu\n", (unsigned long)canon_bin_left(&c));
    } else if (err.code == CANON_BIN_OK) {
        printf("the unchecked decoder differs\n");
    } else { /* whichever check failed, the cursor stands at the item and nothing is written */
        if (c.p != b || !untouched(&o, sizeof o)) exit(9);
        print_refusal(&err, "item.cbin");
    }
    free(b);
}

/* ---- the decoders of the bytes a handle names ---- */

/* The block that ends with the case's bytes, one more before them, so that none of no bytes is read either; where they start and end, and where the decoder is in them. */
static struct {
    uint8_t *block;
    const uint8_t *b;
    const uint8_t *p;
    const uint8_t *end;
} bound;

/* The decoder op, given a, prints what it read; false where it gives false. */
static bool bounded(canon_str op, uint64_t a) {
    const uint8_t **const pp = &bound.p;
    const uint8_t *const end = bound.end;
    canon_str t;
    uint64_t u;
    int64_t i;
    double d;
    float g;
    uint32_t n;
    if (canon_str_eq(op, canon_str_of("next uvarint"))) {
        if (!canon_bin_next_uvarint(pp, end, &u)) return false;
        printf("%" PRIu64, u);
    } else if (canon_str_eq(op, canon_str_of("take uvarint"))) {
        u = canon_bin_take_uvarint(pp, end);
        printf("%" PRIu64, u);
    } else if (canon_str_eq(op, canon_str_of("next svarint"))) {
        if (!canon_bin_next_svarint(pp, end, &i)) return false;
        printf("%" PRId64, i);
    } else if (canon_str_eq(op, canon_str_of("take svarint"))) {
        i = canon_bin_take_svarint(pp, end);
        printf("%" PRId64, i);
    } else if (canon_str_eq(op, canon_str_of("next ordinal"))) {
        if (!canon_bin_next_ordinal(pp, end, (uint32_t)a, &n)) return false;
        printf("%lu", (unsigned long)n);
    } else if (canon_str_eq(op, canon_str_of("take ordinal"))) {
        n = canon_bin_take_ordinal(pp, end, (uint32_t)a);
        printf("%lu", (unsigned long)n);
    } else if (canon_str_eq(op, canon_str_of("next count"))) {
        if (!canon_bin_next_count(pp, end, &n)) return false;
        printf("%lu", (unsigned long)n);
    } else if (canon_str_eq(op, canon_str_of("next str"))) {
        if (!canon_bin_next_str(pp, end, &t)) return false;
        printf("%.*s", (int)t.len, t.ptr);
    } else if (canon_str_eq(op, canon_str_of("take str"))) {
        t = canon_bin_take_str(pp, end);
        printf("%.*s", (int)t.len, t.ptr);
    } else if (canon_str_eq(op, canon_str_of("take f64"))) {
        canon_bin_take_f64(pp, end, &d);
        printf("%016" PRIx64, bits_of(&d, sizeof d));
    } else if (canon_str_eq(op, canon_str_of("take f32"))) {
        canon_bin_take_f32(pp, end, &g);
        printf("%08" PRIx64, bits_of(&g, sizeof g));
    } else if (canon_str_eq(op, canon_str_of("take bit"))) {
        printf("%d", canon_bin_take_bit(bound.p, end, (uint32_t)a) ? 1 : 0);
    } else if (canon_str_eq(op, canon_str_of("pass"))) {
        return canon_bin_pass(pp, end, a);
    } else if (canon_str_eq(op, canon_str_of("pass varint"))) {
        return canon_bin_pass_varint(pp, end);
    } else if (canon_str_eq(op, canon_str_of("pass str"))) {
        return canon_bin_pass_str(pp, end);
    } else {
        exit(2);
    }
    return true;
}

static void bound_case(char *f[MAX_FIELDS]) {
    size_t n, i;
    uint8_t *own = bytes_of(f[3], &n);
    bound.block = (uint8_t *)block(n + 1u);
    for (i = 0u; i < n; ++i) bound.block[i + 1u] = own[i];
    free(own);
    bound.b = bound.p = bound.block + 1;
    bound.end = bound.b + n;
    trap_wanted = 1;
    if (setjmp(trap_back) != 0) {
        printf("trap\n");
    } else if (bounded(canon_str_of(f[1]), strtoull(f[2], NULL, 10))) {
        printf(" left %lu\n", (unsigned long)(bound.end - bound.p));
    } else {
        if (bound.p != bound.b) exit(20); /* what is refused is not stepped over */
        printf("no\n");
    }
    trap_wanted = 0;
    free(bound.block);
}

/* The place at offset from of a file of size bytes and at bytes after it: its offset, or "no"; from has a sign. */
static void place_case(char *f[MAX_FIELDS]) {
    const size_t size = (size_t)strtoull(f[1], NULL, 10);
    uint8_t *b = (uint8_t *)block(size);
    const uint8_t *const file = f[4][0] == '-' ? NULL : b;
    const uintptr_t base = (uintptr_t)file, by = (uintptr_t)strtoull(f[2] + 1, NULL, 10); /* never an address that wraps */
    const uintptr_t to = f[2][0] == '-' ? (by > base ? 0u : base - by) : (by > UINTPTR_MAX - base ? UINTPTR_MAX : base + by);
    const unsigned char *const from = (const unsigned char *)to;
    const uint8_t *const p = canon_bin_place(file, file == NULL ? NULL : b + size, from, strtoull(f[3], NULL, 10));
    if (p == NULL) {
        printf("no\n");
    } else {
        printf("%lu\n", (unsigned long)(p - b));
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
    if (s.held != (uint64_t)n * 4u) exit(20); /* a refused charge holds nothing more */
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

/* The n bytes at p, padding and all: kept, then held against what they were. */
static void copy(unsigned char *to, const void *p, size_t n) {
    const unsigned char *from = (const unsigned char *)p;
    size_t i;
    for (i = 0u; i < n; ++i) to[i] = from[i];
}
static bool same(const unsigned char *a, const void *p, size_t n) {
    const unsigned char *b = (const unsigned char *)p;
    size_t i;
    for (i = 0u; i < n; ++i) {
        if (a[i] != b[i]) return false;
    }
    return true;
}

static void text_case(char *f[MAX_FIELDS], int n) {
    const size_t cap = (size_t)strtoull(f[3], NULL, 10);
    char *buf = (char *)block(cap);
    canon_bin_arg args[3], later[3];
    canon_bin_error err;
    unsigned char first[sizeof err];
    size_t whole;
    int i;
    argument(&later[0], "i-1");
    argument(&later[1], "tlater");
    argument(&later[2], "u7");
    dirty(&err, sizeof err);
    clear(&err);
    for (i = 5; i < n; ++i) argument(&args[i - 5], f[i]);
    if (canon_bin_fail(&err, (canon_bin_code)atoi(f[1]), (uint32_t)strtoul(f[4], NULL, 10), f[2][0] == '-' ? NULL : f[2], args,
                       (uint8_t)(n - 5))) {
        exit(15);
    }
    copy(first, &err, sizeof err);
    if (canon_bin_fail(&err, CANON_BIN_NOT_DATA, 1u, "{a} {b} {c}", later, 3u)) exit(15);
    if (!same(first, &err, sizeof err)) exit(22); /* the first failure is kept whole */
    whole = canon_bin_render(&err, "the/data.cbin", buf, cap);
    printf("%lu %s\n", (unsigned long)whole, cap == 0u ? "" : buf);
    free(buf);
}
#endif

/* A hash (FNV-1a over 32-bit words) of the CRCs of every length from 0 to 4096 at every offset from 0 to 7. */
static uint32_t crcs(const uint8_t *b) {
    uint64_t h = 2166136261u; /* 64 bits, so that no product wraps */
    uint32_t at, n;
    for (at = 0u; at < 8u; ++at) {
        for (n = 0u; n <= 4096u; ++n) h = ((h ^ canon_bin_crc32c(b + at, n)) * 16777619u) & 0xFFFFFFFFu;
    }
    return (uint32_t)h;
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
        } else if (canon_str_eq(op, canon_str_of("null")) && n == 6) {
            null_case(f);
        } else if (canon_str_eq(op, canon_str_of("item")) && n == 5) {
            item_case(f);
        } else if (canon_str_eq(op, canon_str_of("bound")) && n == 4) {
            bound_case(f);
        } else if (canon_str_eq(op, canon_str_of("place")) && n == 5) {
            place_case(f);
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
