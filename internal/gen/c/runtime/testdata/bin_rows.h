/* Hand-written readers of BINARY.md §11's values, of binwire's two others (probe, awards) and of testdata/keys's four
 * (shades, slots, doors, steps), as the generator will write them: each row over a canon_bin_cursor, a collection's String
 * and integer keys in the caller's scratch. A refusal whose template holds a site is given no text here: the driver prints
 * its variant and offset. */

typedef struct reader {
    canon_bin_expect want;
    const canon_bin_id *id;
    bool (*row)(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row);
} reader;

static const char *const kElement = "vec.Element";

/* The largest Duration, in milliseconds (TYPES.md §7.2); the least is its negative. */
#define DURATION_MOST INT64_C(9223372036854)

/* A record's bit area of n bits. */
static bool area(canon_bin_cursor *c, uint32_t n, const uint8_t **bits, uint32_t *at) {
    *at = canon_bin_offset(c);
    return canon_bin_read_bits(c, n, bits);
}

static bool at_site(canon_bin_cursor *c, canon_bin_code code, uint32_t at) {
    return canon_bin_fail(c->err, code, at, NULL, NULL, 0u);
}

static bool read_i64(canon_bin_cursor *c, int64_t *v) { return canon_bin_read_int(c, INT64_MIN, INT64_MAX, "Int", v); }
static bool read_duration(canon_bin_cursor *c, int64_t *v) {
    return canon_bin_read_int(c, -DURATION_MOST, DURATION_MOST, "Duration", v);
}

/* n Strings that are the keys of a map or a table inside a value, none repeated. */
static bool read_keys(canon_bin_cursor *c, canon_bin_scratch *s, uint32_t n) {
    const uint64_t mark = s->held;
    uint32_t i;
    canon_str key;
    for (i = 0u; i < n; ++i) {
        const uint32_t at = canon_bin_offset(c);
        if (!canon_bin_read_str(c, &key) || !canon_bin_push(s, at, c->err)) break;
    }
    return canon_bin_judge(s, mark, i, canon_bin_compare_strs, c->file, c->err);
}

static bool row_scalars(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at, e;
    int64_t i;
    uint64_t u;
    double f;
    float g;
    canon_str t;
    (void)s, (void)k, (void)row;
    return area(c, 1u, &bits, &at) && read_i64(c, &i) && canon_bin_read_int(c, -128, 127, "Int8", &i) &&
           canon_bin_read_uint(c, 65535u, "UInt16", &u) && canon_bin_read_uint(c, INT64_MAX, "UInt64", &u) &&
           canon_bin_read_f64(c, &f) && canon_bin_read_f32(c, &g) && canon_bin_read_str(c, &t) &&
           read_duration(c, &i) && canon_bin_read_ordinal(c, 3u, CANON_BIN_MEMBER, kElement, &e);
}

static bool row_opts(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits, *has;
    uint32_t at, n, i;
    int64_t hp;
    uint64_t mask;
    canon_str t;
    (void)s, (void)k, (void)row;
    if (!area(c, 4u, &bits, &at)) return false;
    if (!canon_bin_bit(bits, 1u) && canon_bin_bit(bits, 2u)) return at_site(c, CANON_BIN_ABSENT_BIT, at);
    if (!canon_bin_read_str(c, &t) || (canon_bin_bit(bits, 0u) && !read_i64(c, &hp))) return false;
    if (!canon_bin_read_count(c, 8u, &n) || !canon_bin_read_bits(c, n, &has)) return false;
    for (i = 0u; i < n; ++i) {
        if (canon_bin_bit(has, i) && !canon_bin_read_str(c, &t)) return false;
    }
    at = canon_bin_offset(c);
    if (!canon_bin_read_uvarint(c, &mask)) return false;
    return (mask & ~(uint64_t)7u) == 0u || at_site(c, CANON_BIN_BITS_MASK, at);
}

static bool read_reward(canon_bin_cursor *c) {
    const uint8_t *bits;
    uint32_t kind, at;
    int64_t n;
    canon_str id;
    if (!canon_bin_read_ordinal(c, 3u, CANON_BIN_CASE, "vec.Reward", &kind) || !area(c, 0u, &bits, &at)) return false;
    if (kind == 0u) return canon_bin_read_str(c, &id) && read_i64(c, &n);
    return kind != 1u || read_i64(c, &n);
}

static bool row_drop(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at;
    (void)s, (void)k, (void)row;
    return area(c, 1u, &bits, &at) && read_reward(c) && (!canon_bin_bit(bits, 0u) || read_reward(c));
}

/* flow.Status, which vec.Status begins as: a label and a list of refs, each a key of the file's own column. */
static bool row_status(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at, n, i, to;
    canon_str t;
    (void)s, (void)row;
    if (!area(c, 1u, &bits, &at) || !canon_bin_read_str(c, &t) || !canon_bin_read_count(c, 1u, &n)) return false;
    for (i = 0u; i < n; ++i) {
        at = canon_bin_offset(c);
        if (!canon_bin_read_str(c, &t)) return false;
        if (!canon_bin_find_str(k, t, &to)) return at_site(c, CANON_BIN_NO_ENTRY, at);
    }
    return true;
}

static bool row_vec_status(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    int64_t cell;
    return row_status(c, s, k, row) && read_i64(c, &cell) && read_i64(c, &cell) && read_i64(c, &cell);
}

static bool row_cell(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at;
    int64_t n;
    (void)s, (void)k, (void)row;
    return area(c, 1u, &bits, &at) && read_i64(c, &n) && (!canon_bin_bit(bits, 0u) || read_i64(c, &n));
}

static bool row_misc(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits, *retired;
    uint64_t mark = s->held;
    uint32_t at, n, i, x;
    int64_t span;
    float w;
    if (!area(c, 1u, &bits, &at) || !canon_bin_read_count(c, 1u, &n)) return false;
    for (i = 0u; i < n; ++i) {
        at = canon_bin_offset(c);
        if (!canon_bin_read_ordinal(c, 3u, CANON_BIN_MEMBER, kElement, &x) || !canon_bin_push(s, at, c->err)) break;
    }
    if (!canon_bin_judge(s, mark, i, canon_bin_compare_varints, c->file, c->err)) return false;
    for (i = 0u; i < n; ++i) {
        if (!canon_bin_read_f32(c, &w)) return false;
    }
    if (!canon_bin_read_ordinal(c, 2u, CANON_BIN_SELECTOR, "vec.Side | \"both\"", &x)) return false;
    if (x == 0u && !canon_bin_read_ordinal(c, 2u, CANON_BIN_MEMBER, "vec.Side", &x)) return false;
    if (!canon_bin_read_count(c, 1u, &n) || !canon_bin_read_bits(c, n, &retired) || !read_keys(c, s, n)) return false;
    for (i = 0u; i < n; ++i) {
        if (!row_cell(c, s, k, row)) return false;
    }
    return !canon_bin_bit(bits, 0u) || read_duration(c, &span);
}

/* A code's own field against the head's, at the row's first byte. */
static bool same_code(canon_bin_cursor *c, const canon_bin_keys *k, uint32_t row, int64_t code, uint32_t at) {
    canon_bin_arg args[1];
    if (canon_bin_key_int(k, row) == code) return true;
    canon_bin_set_unsigned(&args[0], row);
    return canon_bin_fail(c->err, k->form == CANON_BIN_KEYS_INTEGER ? CANON_BIN_CODE_FIELD : CANON_BIN_KEY_FIELD, at, NULL, args, 1u);
}

static bool row_badge(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at;
    uint64_t code;
    canon_str label;
    (void)s;
    return area(c, 0u, &bits, &at) && canon_bin_read_uint(c, 65535u, "UInt16", &code) && canon_bin_read_str(c, &label) &&
           canon_bin_end_row(c, row) && same_code(c, k, row, (int64_t)code, at);
}

static bool row_stream(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at;
    int64_t code;
    (void)s;
    if (!area(c, 0u, &bits, &at) || !canon_bin_read_int(c, INT32_MIN, INT32_MAX, "Int32", &code)) return false;
    if (code < 0) return at_site(c, CANON_BIN_VALUE, at);
    return canon_bin_end_row(c, row) && same_code(c, k, row, code, at);
}

static bool row_shade(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at, tone;
    int64_t n;
    (void)s;
    return area(c, 0u, &bits, &at) && canon_bin_read_ordinal(c, 3u, CANON_BIN_MEMBER, "keys.Tone", &tone) && read_i64(c, &n) &&
           canon_bin_end_row(c, row) && same_code(c, k, row, (int64_t)tone, at);
}

static bool row_slot(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at;
    int64_t code;
    (void)s;
    return area(c, 0u, &bits, &at) && canon_bin_read_int(c, INT32_MIN, INT32_MAX, "Int32", &code) &&
           canon_bin_end_row(c, row) && same_code(c, k, row, code, at);
}

static bool held_badge(int64_t code) { return (code >= 1 && code <= 3) || code == 7; }
static bool held_stream(int64_t code) { return code == 0 || code == 5; }
static int64_t badge_at(uint32_t i, canon_str *key) {
    static const char names[4][9] = {"founder", "veteran", "legacy", "champion"};
    key->ptr = names[i];
    key->len = i == 2u ? 6u : i == 3u ? 8u : 7u;
    return i < 3u ? (int64_t)i + 1 : 7;
}
static int64_t stream_at(uint32_t i, canon_str *key) {
    key->ptr = i == 0u ? "main" : "side";
    key->len = 4u;
    return i == 0u ? 0 : 5;
}

static bool held_slot(int64_t code) { return code == -5 || code == 3; }
static int64_t slot_at(uint32_t i, canon_str *key) {
    key->ptr = i == 0u ? "early" : "late";
    key->len = i == 0u ? 5u : 4u;
    return i == 0u ? -5 : 3;
}

static bool held_door(int64_t code) { return code >= 1 && code <= 8; }
static int64_t door_at(uint32_t i, canon_str *key) {
    static const char names[8][6] = {"north", "east", "south", "west", "up", "down", "inner", "outer"};
    *key = canon_str_of(names[i]);
    return (int64_t)i + 1;
}

static bool read_badge(canon_bin_cursor *c, uint64_t *code) {
    const uint32_t at = canon_bin_offset(c);
    if (!canon_bin_read_uint(c, 65535u, "UInt16", code)) return false;
    return held_badge((int64_t)*code) || at_site(c, CANON_BIN_UNKNOWN_VALUE, at);
}

static bool row_reward(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at, n, i;
    uint64_t badge;
    int64_t stream;
    (void)s, (void)k, (void)row;
    if (!area(c, 1u, &bits, &at) || !read_badge(c, &badge) || !canon_bin_read_count(c, 1u, &n)) return false;
    for (i = 0u; i < n; ++i) {
        if (!read_badge(c, &badge)) return false;
    }
    if (!canon_bin_bit(bits, 0u)) return true;
    at = canon_bin_offset(c);
    if (!canon_bin_read_int(c, INT32_MIN, INT32_MAX, "Int32", &stream)) return false;
    return held_stream(stream) || at_site(c, CANON_BIN_UNKNOWN_VALUE, at);
}

static bool row_award(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint8_t *bits;
    uint32_t at;
    uint64_t badge;
    int64_t n;
    canon_bin_arg args[1];
    (void)s;
    if (!area(c, 0u, &bits, &at) || !read_badge(c, &badge) || !read_i64(c, &n) || !canon_bin_end_row(c, row)) return false;
    if (canon_bin_key_int(k, row) == (int64_t)badge) return true;
    canon_bin_set_unsigned(&args[0], row);
    return canon_bin_fail(c->err, CANON_BIN_KEY_FIELD, at, NULL, args, 1u);
}

/* A String of at most most bytes. */
static bool read_short(canon_bin_cursor *c, size_t most) {
    const uint32_t at = canon_bin_offset(c);
    canon_str t;
    return canon_bin_read_str(c, &t) && (t.len <= most || at_site(c, CANON_BIN_BYTE_LENGTH, at));
}

/* probe's map with String keys of at most most bytes, 0 for any. */
static bool read_ints(canon_bin_cursor *c, canon_bin_scratch *s, size_t most) {
    const uint64_t mark = s->held;
    uint32_t n, i;
    int64_t v;
    if (!canon_bin_read_count(c, 1u, &n)) return false;
    for (i = 0u; i < n; ++i) {
        const uint32_t at = canon_bin_offset(c);
        if (!read_short(c, most == 0u ? SIZE_MAX : most) || !canon_bin_push(s, at, c->err)) break;
    }
    if (!canon_bin_judge(s, mark, i, canon_bin_compare_strs, c->file, c->err)) return false;
    for (i = 0u; i < n; ++i) {
        if (!read_i64(c, &v)) return false;
    }
    return true;
}

static bool row_probe(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    const uint64_t mark = s->held;
    const uint8_t *bits;
    uint32_t at, n, i;
    int64_t v;
    uint64_t u;
    canon_str id;
    (void)k, (void)row;
    if (!area(c, 0u, &bits, &at) || !read_i64(c, &v)) return false;
    if (v < 1 || v > 120) return at_site(c, CANON_BIN_VALUE, at);
    if (!read_short(c, 8u)) return false;
    at = canon_bin_offset(c);
    if (!canon_bin_read_count(c, 1u, &n)) return false;
    for (i = 0u; i < n; ++i) {
        if (!read_i64(c, &v)) return false;
    }
    if (n > 3u) return at_site(c, CANON_BIN_ELEMENT_COUNT, at);
    if (!canon_bin_read_uint(c, 255u, "UInt8", &u) || !read_ints(c, s, 0u) || !read_ints(c, s, 1u)) return false;
    if (!canon_bin_read_count(c, 1u, &n)) return false;
    for (i = 0u; i < n; ++i) { /* a record with no bit area starts at its key, id */
        at = canon_bin_offset(c);
        if (!canon_bin_read_str(c, &id) || !read_i64(c, &v) || !canon_bin_push(s, at, c->err)) break;
    }
    return canon_bin_judge(s, mark, i, canon_bin_compare_strs, c->file, c->err);
}

static const canon_bin_id kBadges = {held_badge, badge_at, 4u};
static const canon_bin_id kStreams = {held_stream, stream_at, 2u};
static const canon_bin_id kSlots = {held_slot, slot_at, 2u};
static const canon_bin_id kDoors = {held_door, door_at, 8u};

static bool row_step(canon_bin_cursor *c, canon_bin_scratch *s, const canon_bin_keys *k, uint32_t row) {
    int64_t n;
    (void)s, (void)k, (void)row;
    return read_i64(c, &n);
}

/* The readers, BINARY.md §11's vector n at n - 1, then awards, probe, shades, slots, doors and steps. Vector 7's is the
 * reader of its data without the package functions, which no C reader reads (CBR-02: flags 0). */
static const reader kReaders[] = {
    {{0, 0, 0, CANON_BIN_KIND_VALUE, CANON_BIN_KEYS_NONE}, NULL, row_scalars},
    {{0, 0, 0, CANON_BIN_KIND_VALUE, CANON_BIN_KEYS_NONE}, NULL, row_opts},
    {{0, 0, 0, CANON_BIN_KIND_VALUE, CANON_BIN_KEYS_NONE}, NULL, row_drop},
    {{0, 0, 0, CANON_BIN_KIND_TABLE, CANON_BIN_KEYS_STRING}, NULL, row_vec_status},
    {{0, 0, 0, CANON_BIN_KIND_TABLE, CANON_BIN_KEYS_STRING}, NULL, row_cell},
    {{0, 0, 0, CANON_BIN_KIND_VALUE, CANON_BIN_KEYS_NONE}, NULL, row_misc},
    {{0, 0, 0, CANON_BIN_KIND_TABLE, CANON_BIN_KEYS_STRING}, NULL, row_status},
    {{0, 65535, 0, CANON_BIN_KIND_TABLE, CANON_BIN_KEYS_INTEGER}, &kBadges, row_badge},
    {{INT32_MIN, INT32_MAX, 0, CANON_BIN_KIND_TABLE, CANON_BIN_KEYS_INTEGER}, &kStreams, row_stream},
    {{0, 0, 0, CANON_BIN_KIND_LIST, CANON_BIN_KEYS_NONE}, NULL, row_reward},
    {{0, 65535, 0, CANON_BIN_KIND_KEYED, CANON_BIN_KEYS_INTEGER}, &kBadges, row_award},
    {{0, 0, 0, CANON_BIN_KIND_VALUE, CANON_BIN_KEYS_NONE}, NULL, row_probe},
    {{0, 2, 0, CANON_BIN_KIND_KEYED, CANON_BIN_KEYS_ORDINAL}, NULL, row_shade},
    {{INT32_MIN, INT32_MAX, 0, CANON_BIN_KIND_TABLE, CANON_BIN_KEYS_INTEGER}, &kSlots, row_slot},
    {{INT32_MIN, INT32_MAX, 0, CANON_BIN_KIND_TABLE, CANON_BIN_KEYS_INTEGER}, &kDoors, row_slot},
    {{0, 0, 0, CANON_BIN_KIND_LIST, CANON_BIN_KEYS_NONE}, NULL, row_step},
};
