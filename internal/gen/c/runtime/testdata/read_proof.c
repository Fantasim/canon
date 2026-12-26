/* A proof, made by the compiler, that each read of the binary runtime gives the file's little-endian value on any host
 * (CODEGEN.md 8a.12 CBR-10, ADR-0031 5.4). Each canon_proof_<read> reads constant bytes through canon_bin_<read> and
 * calls canon_wrong_<read>, which nothing defines, where a value is wrong: at -O2 the compiler works the reads out, and
 * the object names the function only where it could not show the value right. Nothing is run. */
void canon_read_trap(void);
#define CANON_C_TRAP() canon_read_trap() /* a read that traps must not take the checks after it away */

#include "canon_c_bin.c"

#define CHECK(c)                      \
    do {                              \
        if (!(c)) canon_wrong_here(); \
    } while (0)

/* Every byte differs from the others. */
static const uint8_t plain[16] = {0x01u, 0x23u, 0x45u, 0x67u, 0x09u, 0x2Bu, 0x4Du, 0x6Fu,
                                  0x10u, 0x32u, 0x54u, 0x76u, 0x18u, 0x3Au, 0x5Cu, 0x7Eu};
/* The sign bit of each width set. */
static const uint8_t high[8] = {0xF1u, 0xE2u, 0xD3u, 0xC4u, 0xB5u, 0xA6u, 0x97u, 0x88u};
/* A NaN of each width with a payload, which a read keeps bit for bit. */
static const uint8_t nan64[8] = {0x23u, 0x01u, 0u, 0u, 0u, 0u, 0xF8u, 0x7Fu};
static const uint8_t nan32[4] = {0x23u, 0x01u, 0xC0u, 0x7Fu};
/* 300, then five bytes: 1 + 2<<7 + 3<<14 + 4<<21 + 5<<28. */
static const uint8_t two[2] = {0xACu, 0x02u};
static const uint8_t five[5] = {0x81u, 0x82u, 0x83u, 0x84u, 0x05u};
#define FIVE UINT64_C(0x5080C101)
static const uint8_t text[4] = {0x03u, 'a', 'b', 'c'};
static const uint8_t letter[2] = {0x01u, 'a'};
/* 300, then one byte: a count is at most the bytes left times what each holds. */
static const uint8_t counted[3] = {0xACu, 0x02u, 0u};
/* Two row ends, 3 and 7, a byte apart from any other reading; then a directory and a key column. */
static const uint8_t ends[8] = {3u, 0u, 0u, 0u, 7u, 0u, 0u, 0u};
static const uint8_t keyed[20] = {2u, 0u, 0u, 0u, 4u, 0u, 0u, 0u, 'a', 'a', 'b', 'b', 0u, 0u, 0u, 0u, 1u, 0u, 0u, 0u};
/* A column of one string key, "a": its end, its letter, the order. */
static const uint8_t one[20] = {1u, 0u, 0u, 0u, 'a', [16] = 0u};
static const uint8_t ints[24] = {0xF1u, 0xE2u, 0xD3u, 0xC4u, 0xB5u, 0xA6u, 0x97u, 0x88u, 0x01u, 0x23u, 0x45u, 0x67u,
                                 0x09u, 0x2Bu, 0x4Du, 0x6Fu, 0u, 0u, 0u, 0u, 1u, 0u, 0u, 0u};
static const uint8_t head[32] = {[24] = 0x05u, [25] = 0x01u};

/* A NaN only where the bytes are read the other way: 64 and 32 bits. */
static const uint8_t turned64[8] = {0x01u, 0u, 0u, 0u, 0x7Fu, 0xF0u, 0u, 0x01u};
static const uint8_t turned32[4] = {0x7Fu, 0xC0u, 0u, 0x01u};
/* A file of one record: its head of 64 bytes, then one chunk. */
static const uint8_t record_file[80] = {
    0x89u, 0x43u, 0x4Eu, 0x42u, 0x0Du, 0x0Au, 0x1Au, 0x0Au, 0x01u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u,
    0x40u, 0x00u, 0x00u, 0x00u, 0x01u, 0x00u, 0x00u, 0x00u, 0x11u, 0x00u, 0x76u, 0x65u, 0x63u, 0x2Eu, 0x44u, 0x72u,
    0x6Fu, 0x70u, 0x40u, 0x36u, 0x31u, 0x31u, 0x37u, 0x64u, 0x62u, 0x36u, 0x30u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u,
    0x50u, 0x00u, 0x00u, 0x00u, 0x18u, 0xACu, 0xA1u, 0xA3u, 0xFEu, 0x84u, 0x82u, 0x3Du, 0x00u, 0x00u, 0x00u, 0x00u,
    0x0Bu, 0x00u, 0x00u, 0x00u, 0x01u, 0x00u, 0x05u, 0x73u, 0x77u, 0x6Fu, 0x72u, 0x64u, 0x02u, 0x01u, 0x64u, 0x00u};
/* A file of one row under a String key, "a", and the same under the Int key 0x8897A6B5C4D3E2F1. */
static const uint8_t keyed_file[80] = {
    0x89u, 0x43u, 0x4Eu, 0x42u, 0x0Du, 0x0Au, 0x1Au, 0x0Au, 0x01u, 0x00u, 0x00u, 0x00u, 0x02u, 0x00u, 0x00u, 0x00u,
    0x48u, 0x00u, 0x00u, 0x00u, 0x01u, 0x00u, 0x00u, 0x00u, 0x0Cu, 0x00u, 0x6Bu, 0x2Eu, 0x52u, 0x40u, 0x30u, 0x30u,
    0x30u, 0x30u, 0x30u, 0x30u, 0x30u, 0x30u, 0x00u, 0x00u, 0x50u, 0x00u, 0x00u, 0x00u, 0xCFu, 0x65u, 0xA1u, 0xF1u,
    0x01u, 0x00u, 0x00u, 0x00u, 0x61u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u,
    0x5Fu, 0x05u, 0xF8u, 0x19u, 0x00u, 0x00u, 0x00u, 0x00u, 0x03u, 0x00u, 0x00u, 0x00u, 0x01u, 0x02u, 0x03u, 0x00u};
static const uint8_t integer_file[80] = {
    0x89u, 0x43u, 0x4Eu, 0x42u, 0x0Du, 0x0Au, 0x1Au, 0x0Au, 0x01u, 0x00u, 0x00u, 0x00u, 0x02u, 0x00u, 0x00u, 0x00u,
    0x48u, 0x00u, 0x00u, 0x00u, 0x01u, 0x00u, 0x00u, 0x00u, 0x0Cu, 0x00u, 0x6Bu, 0x2Eu, 0x52u, 0x40u, 0x30u, 0x30u,
    0x30u, 0x30u, 0x30u, 0x30u, 0x30u, 0x30u, 0x00u, 0x00u, 0x50u, 0x00u, 0x00u, 0x00u, 0xCFu, 0x65u, 0xA1u, 0xF1u,
    0xF1u, 0xE2u, 0xD3u, 0xC4u, 0xB5u, 0xA6u, 0x97u, 0x88u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u, 0x00u,
    0xB9u, 0x1Fu, 0x23u, 0x1Du, 0x00u, 0x00u, 0x00u, 0x00u, 0x03u, 0x00u, 0x00u, 0x00u, 0x01u, 0x02u, 0x03u, 0x00u};

static uint64_t bits64(const double *d) {
    uint64_t u;
    __builtin_memcpy(&u, d, sizeof u);
    return u;
}
static uint32_t bits32(const float *f) {
    uint32_t u;
    __builtin_memcpy(&u, f, sizeof u);
    return u;
}
static canon_bin_cursor cursor(const uint8_t *p, uint32_t n, canon_bin_error *err) {
    canon_bin_cursor c;
    err->code = CANON_BIN_OK;
    c.file = p;
    c.p = p;
    c.end = p + n;
    c.err = err;
    c.level = 0u;
    return c;
}
static canon_bin_keys column(const uint8_t *b, uint32_t rows, uint8_t form) {
    canon_bin_keys k;
    k.b = b;
    k.rows = rows;
    k.form = form;
    k.keys = 0u;
    k.text = 8u;
    k.order = 16u;
    return k;
}

/* flatten: every call is compiled in place, so that the constant bytes reach the loops that read them. */
#define PROOF(read)                                  \
    void canon_wrong_##read(void);                    \
    void canon_proof_##read(void);                    \
    __attribute__((flatten)) void canon_proof_##read(void)

#define canon_wrong_here canon_wrong_le16
PROOF(le16) {
    CHECK(canon_bin_le16(plain) == 0x2301u);
    CHECK(canon_bin_le16(high) == 0xE2F1u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_le32
PROOF(le32) {
    CHECK(canon_bin_le32(plain) == 0x67452301u);
    CHECK(canon_bin_le32(high) == 0xC4D3E2F1u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_le64
PROOF(le64) {
    CHECK(canon_bin_le64(plain) == UINT64_C(0x6F4D2B0967452301));
    CHECK(canon_bin_le64(high) == UINT64_C(0x8897A6B5C4D3E2F1));
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_set_f64
PROOF(set_f64) {
    double d;
    canon_bin_set_f64(&d, UINT64_C(0x8897A6B5C4D3E2F1));
    CHECK(bits64(&d) == UINT64_C(0x8897A6B5C4D3E2F1));
    canon_bin_set_f64(&d, UINT64_C(0x7FF8000000000123));
    CHECK(bits64(&d) == UINT64_C(0x7FF8000000000123));
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_set_f32
PROOF(set_f32) {
    float f;
    canon_bin_set_f32(&f, 0xC4D3E2F1u);
    CHECK(bits32(&f) == 0xC4D3E2F1u);
    canon_bin_set_f32(&f, 0x7FC00123u);
    CHECK(bits32(&f) == 0x7FC00123u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_get_f64
PROOF(get_f64) {
    const uint8_t *p = plain;
    double d;
    canon_bin_get_f64(&p, &d);
    CHECK(bits64(&d) == UINT64_C(0x6F4D2B0967452301) && p == plain + 8);
    p = high;
    canon_bin_get_f64(&p, &d);
    CHECK(bits64(&d) == UINT64_C(0x8897A6B5C4D3E2F1));
    p = nan64;
    canon_bin_get_f64(&p, &d);
    CHECK(bits64(&d) == UINT64_C(0x7FF8000000000123));
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_get_f32
PROOF(get_f32) {
    const uint8_t *p = plain;
    float f;
    canon_bin_get_f32(&p, &f);
    CHECK(bits32(&f) == 0x67452301u && p == plain + 4);
    p = high;
    canon_bin_get_f32(&p, &f);
    CHECK(bits32(&f) == 0xC4D3E2F1u);
    p = nan32;
    canon_bin_get_f32(&p, &f);
    CHECK(bits32(&f) == 0x7FC00123u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_take_f64
PROOF(take_f64) {
    const uint8_t *p = high;
    double d;
    canon_bin_take_f64(&p, high + 8, &d);
    CHECK(bits64(&d) == UINT64_C(0x8897A6B5C4D3E2F1) && p == high + 8);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_take_f32
PROOF(take_f32) {
    const uint8_t *p = high;
    float f;
    canon_bin_take_f32(&p, high + 4, &f);
    CHECK(bits32(&f) == 0xC4D3E2F1u && p == high + 4);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_f64
PROOF(read_f64) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(high, 8u, &err);
    double d;
    CHECK(canon_bin_read_f64(&c, &d));
    CHECK(bits64(&d) == UINT64_C(0x8897A6B5C4D3E2F1));
    c = cursor(nan64, 8u, &err);
    CHECK(!canon_bin_read_f64(&c, &d));
    c = cursor(turned64, 8u, &err);
    CHECK(canon_bin_read_f64(&c, &d));
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_f32
PROOF(read_f32) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(high, 4u, &err);
    float f;
    CHECK(canon_bin_read_f32(&c, &f));
    CHECK(bits32(&f) == 0xC4D3E2F1u);
    c = cursor(nan32, 4u, &err);
    CHECK(!canon_bin_read_f32(&c, &f));
    c = cursor(turned32, 4u, &err);
    CHECK(canon_bin_read_f32(&c, &f));
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_bit
PROOF(bit) {
    CHECK(canon_bin_bit(plain, 0u) && !canon_bin_bit(plain, 1u));
    CHECK(canon_bin_bit(plain, 9u) && !canon_bin_bit(plain, 10u));
    CHECK(canon_bin_bit(high, 7u) && canon_bin_bit(high, 31u));
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_bits
PROOF(bits) {
    CHECK(canon_bin_bits(plain, 1u, 0x02u) == 0x02u && canon_bin_bits(plain, 1u, 0x04u) == 0u);
    CHECK(canon_bin_bits(high, 0u, 0x80u) == 0x80u && canon_bin_bits(high, 3u, 0x80u) == 0x80u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_take_bit
PROOF(take_bit) {
    CHECK(canon_bin_take_bit(plain, plain + 16, 9u) && !canon_bin_take_bit(plain, plain + 16, 10u));
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_get_uvarint
PROOF(get_uvarint) {
    const uint8_t *p = two;
    CHECK(canon_bin_get_uvarint(&p) == 300u && p == two + 2);
    p = five;
    CHECK(canon_bin_get_uvarint(&p) == FIVE && p == five + 5);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_get_svarint
PROOF(get_svarint) {
    const uint8_t *p = two;
    CHECK(canon_bin_get_svarint(&p) == 150);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_get_str
PROOF(get_str) {
    const uint8_t *p = text;
    const canon_str s = canon_bin_get_str(&p);
    CHECK(s.len == 3u && s.ptr == (const char *)text + 1 && p == text + 4);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_next_varint
PROOF(next_varint) {
    const canon_bin_varint r = canon_bin_next_varint(five, five + 5);
    CHECK(r.v == FIVE && r.p == five + 5);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_next_uvarint
PROOF(next_uvarint) {
    const uint8_t *p = two;
    uint64_t v = 0u;
    CHECK(canon_bin_next_uvarint(&p, two + 2, &v) && v == 300u && p == two + 2);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_next_svarint
PROOF(next_svarint) {
    const uint8_t *p = two;
    int64_t v = 0;
    CHECK(canon_bin_next_svarint(&p, two + 2, &v) && v == 150);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_next_ordinal
PROOF(next_ordinal) {
    const uint8_t *p = two;
    uint32_t v = 0u;
    CHECK(canon_bin_next_ordinal(&p, two + 2, 301u, &v) && v == 300u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_next_count
PROOF(next_count) {
    const uint8_t *p = two;
    uint32_t v = 0u;
    CHECK(canon_bin_next_count(&p, two + 2, &v) && v == 300u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_next_str
PROOF(next_str) {
    const uint8_t *p = text;
    canon_str s;
    CHECK(canon_bin_next_str(&p, text + 4, &s) && s.len == 3u && s.ptr == (const char *)text + 1);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_pass
PROOF(pass) {
    const uint8_t *p = plain;
    CHECK(canon_bin_pass(&p, plain + 16, 9u) && p == plain + 9);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_pass_varint
PROOF(pass_varint) {
    const uint8_t *p = five;
    CHECK(canon_bin_pass_varint(&p, five + 5) && p == five + 5);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_pass_str
PROOF(pass_str) {
    const uint8_t *p = text;
    CHECK(canon_bin_pass_str(&p, text + 4) && p == text + 4);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_take_uvarint
PROOF(take_uvarint) {
    const uint8_t *p = five;
    CHECK(canon_bin_take_uvarint(&p, five + 5) == FIVE);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_take_svarint
PROOF(take_svarint) {
    const uint8_t *p = two;
    CHECK(canon_bin_take_svarint(&p, two + 2) == 150);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_take_ordinal
PROOF(take_ordinal) {
    const uint8_t *p = two;
    CHECK(canon_bin_take_ordinal(&p, two + 2, 301u) == 300u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_take_str
PROOF(take_str) {
    const uint8_t *p = text;
    const canon_str s = canon_bin_take_str(&p, text + 4);
    CHECK(s.len == 3u && s.ptr == (const char *)text + 1);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_place
PROOF(place) {
    CHECK(canon_bin_place(plain, plain + 16, plain + 4, 3u) == plain + 7);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_directory
PROOF(directory) {
    CHECK(canon_bin_directory(head) == ((26u + 0x105u + 7u) & ~7u));
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_key_str
PROOF(key_str) {
    const canon_bin_keys k = column(keyed, 2u, (uint8_t)CANON_BIN_KEYS_STRING);
    const canon_str s = canon_bin_key_str(&k, 1u);
    CHECK(s.len == 2u && s.ptr == (const char *)keyed + 10);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_key_int
PROOF(key_int) {
    const canon_bin_keys wide = column(ints, 2u, (uint8_t)CANON_BIN_KEYS_INTEGER);
    const canon_bin_keys narrow = column(ints, 2u, (uint8_t)CANON_BIN_KEYS_ORDINAL);
    CHECK((uint64_t)canon_bin_key_int(&wide, 0u) == UINT64_C(0x8897A6B5C4D3E2F1));
    CHECK((uint64_t)canon_bin_key_int(&wide, 1u) == UINT64_C(0x6F4D2B0967452301));
    CHECK(canon_bin_key_int(&narrow, 0u) == (int64_t)0xC4D3E2F1u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_order_at
PROOF(order_at) {
    const canon_bin_keys k = column(ints, 2u, (uint8_t)CANON_BIN_KEYS_INTEGER);
    CHECK(canon_bin_order_at(&k, 0u) == 0u && canon_bin_order_at(&k, 1u) == 1u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_row
PROOF(row) {
    canon_bin_chunk k;
    canon_bin_cursor c;
    k.file = plain;
    k.ends = ends;
    k.data = plain;
    canon_bin_row(&k, 1u, &c, NULL);
    CHECK(c.p == plain + 3 && c.end == plain + 7);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_row_at
PROOF(row_at) {
    uint32_t len = 0u;
    /* a chunk of two rows from the head's end, 0: its ends, then its data */
    CHECK(canon_bin_row_at(ends, 0u, 0u, 2u, 1u, &len) == ends + 8 + 3 && len == 4u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_chunk_start
PROOF(chunk_start) {
    CHECK(canon_bin_chunk_start(plain, 5u, 0u, 1u) == 0x67452301u && canon_bin_chunk_start(plain, 5u, 0u, 0u) == 5u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_file_end
PROOF(file_end) {
    CHECK(canon_bin_file_end(plain, 5u, 0u, 300u) == 0x76543210u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_offset
PROOF(offset) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(plain, 16u, &err);
    c.p += 5;
    CHECK(canon_bin_offset(&c) == 5u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_left
PROOF(left) {
    canon_bin_error err;
    const canon_bin_cursor c = cursor(plain, 16u, &err);
    CHECK(canon_bin_left(&c) == 16u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_varint
PROOF(read_varint) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(five, 5u, &err);
    uint64_t v = 0u;
    CHECK(canon_bin_read_varint(&c, &v) && v == FIVE);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_uvarint
PROOF(read_uvarint) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(two, 2u, &err);
    uint64_t v = 0u;
    CHECK(canon_bin_read_uvarint(&c, &v) && v == 300u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_int
PROOF(read_int) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(two, 2u, &err);
    int64_t v = 0;
    CHECK(canon_bin_read_int(&c, 0, 1000, "Int", &v) && v == 150);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_uint
PROOF(read_uint) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(two, 2u, &err);
    uint64_t v = 0u;
    CHECK(canon_bin_read_uint(&c, 1000u, "UInt", &v) && v == 300u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_ordinal
PROOF(read_ordinal) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(two, 2u, &err);
    uint32_t v = 0u;
    CHECK(canon_bin_read_ordinal(&c, 1000u, CANON_BIN_MEMBER, "E", &v) && v == 300u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_count
PROOF(read_count) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(counted, 3u, &err);
    uint32_t v = 0u;
    CHECK(canon_bin_read_count(&c, 1000u, &v) && v == 300u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_bits
PROOF(read_bits) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(plain, 2u, &err);
    const uint8_t *bits = NULL;
    CHECK(canon_bin_read_bits(&c, 16u, &bits) && bits == plain && c.p == plain + 2);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_byte01
PROOF(read_byte01) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(plain, 1u, &err);
    bool v = false;
    CHECK(canon_bin_read_byte01(&c, &v) && v);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_str
PROOF(read_str) {
    canon_bin_error err;
    canon_bin_cursor c = cursor(letter, 2u, &err);
    canon_str s;
    CHECK(canon_bin_read_str(&c, &s) && s.len == 1u && s.ptr == (const char *)letter + 1);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_compare_strs
PROOF(compare_strs) {
    CHECK(canon_bin_compare_strs(text, 0u, 0u) == 0);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_compare_varints
PROOF(compare_varints) {
    CHECK(canon_bin_compare_varints(two, 0u, 0u) == 0 && canon_bin_compare_varints(five, 1u, 0u) < 0);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_find_str
PROOF(find_str) {
    canon_bin_keys k = column(one, 1u, (uint8_t)CANON_BIN_KEYS_STRING);
    uint32_t row = 9u;
    k.text = 4u;
    k.order = 16u;
    CHECK(canon_bin_find_str(&k, canon_str_of("a"), &row) && row == 0u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_find_int
PROOF(find_int) {
    canon_bin_keys k = column(ints, 1u, (uint8_t)CANON_BIN_KEYS_INTEGER);
    uint32_t row = 9u;
    k.order = 16u;
    CHECK(canon_bin_find_int(&k, (int64_t)UINT64_C(0x8897A6B5C4D3E2F1), &row) && row == 0u);
}
#undef canon_wrong_here
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_crc32c
PROOF(crc32c) {
    CHECK(canon_bin_crc32c(plain, 16u) == 0x4B28B334u);
}
/* The head and the chunk of each file: a value's, a String key's and an Int key's. */
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_head
PROOF(read_head) {
    static const canon_bin_expect want = {0, 0, 17u, 0u, (uint8_t)CANON_BIN_KEYS_NONE};
    canon_bin_error err;
    canon_bin_head h;
    CHECK(canon_bin_read_head(&h, record_file, sizeof record_file, &want, "vec.Drop@6117db60", NULL, &err));
    CHECK(h.k.rows == 1u && h.head == 64u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_string_keys
PROOF(string_keys) {
    static const canon_bin_expect want = {0, 0, 12u, 2u, (uint8_t)CANON_BIN_KEYS_STRING};
    canon_bin_error err;
    canon_bin_head h;
    CHECK(canon_bin_read_head(&h, keyed_file, sizeof keyed_file, &want, "k.R@00000000", NULL, &err));
    CHECK(h.k.rows == 1u && h.head == 72u && canon_bin_key_str(&h.k, 0u).len == 1u);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_integer_keys
PROOF(integer_keys) {
    static const int64_t key = (int64_t)UINT64_C(0x8897A6B5C4D3E2F1);
    const canon_bin_expect want = {key, key, 12u, 2u, (uint8_t)CANON_BIN_KEYS_INTEGER};
    canon_bin_error err;
    canon_bin_head h;
    CHECK(canon_bin_read_head(&h, integer_file, sizeof integer_file, &want, "k.R@00000000", NULL, &err));
    CHECK(h.k.rows == 1u && canon_bin_key_int(&h.k, 0u) == key);
}
#undef canon_wrong_here
#define canon_wrong_here canon_wrong_read_chunk
PROOF(read_chunk) {
    static const canon_bin_expect want = {0, 0, 17u, 0u, (uint8_t)CANON_BIN_KEYS_NONE};
    canon_bin_error err;
    canon_bin_head h;
    canon_bin_chunk k;
    CHECK(canon_bin_read_head(&h, record_file, sizeof record_file, &want, "vec.Drop@6117db60", NULL, &err));
    CHECK(canon_bin_read_chunk(&h, 0u, &k, &err) && k.rows == 1u && k.data == record_file + 68);
}
