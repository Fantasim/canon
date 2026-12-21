/* Every function of canon_c.h, each behind a wrapper of external linkage so that every row emits its code
 * (CODEGEN.md §8a.8 CS-30, CS-32, CS-34; §9's warning promise), and the struct sizes CS-32 states. */
#include "canon_c.h"

#if UINTPTR_MAX > 0xFFFFFFFFu
typedef char canon_test_list_size[sizeof(canon_list) == 16u ? 1 : -1];
typedef char canon_test_rec_size[sizeof(canon_rec) == 16u ? 1 : -1];
typedef char canon_test_cursor_size[sizeof(canon_cursor) == 32u ? 1 : -1];
#else
typedef char canon_test_list_size[sizeof(canon_list) == 12u ? 1 : -1];
typedef char canon_test_rec_size[sizeof(canon_rec) == 8u ? 1 : -1];
typedef char canon_test_cursor_size[sizeof(canon_cursor) == 20u ? 1 : -1];
#endif
typedef char canon_test_map_size[sizeof(canon_map) == sizeof(canon_list) ? 1 : -1];

uint32_t u_bits32(const unsigned char *p, uint32_t pos, unsigned w);
uint64_t u_bits64(const unsigned char *p, uint64_t pos, unsigned w);
uint32_t u_pop(uint64_t x);
bool u_bit(const uint64_t *bm, uint32_t r);
uint32_t u_rank8(const uint64_t *bm, const uint8_t *rk, uint32_t r);
uint32_t u_rank16(const uint64_t *bm, const uint16_t *rk, uint32_t r);
uint32_t u_rank32(const uint64_t *bm, const uint32_t *rk, uint32_t r);
uint32_t u_select(uint64_t m, uint32_t i);
canon_str u_str(const unsigned char *pool, uint32_t off, uint32_t len);
bool u_eq(canon_str a, canon_str b);
int u_cmp(canon_str a, canon_str b);
canon_str u_of(const char *s);
size_t u_copy(canon_str s, char *buf, size_t cap);
void u_width(canon_eval *ev);
void u_range(canon_eval *ev);

uint32_t u_bits32(const unsigned char *p, uint32_t pos, unsigned w) { return canon_c_bits32(p, pos, w); }
uint64_t u_bits64(const unsigned char *p, uint64_t pos, unsigned w) { return canon_c_bits64(p, pos, w); }
uint32_t u_pop(uint64_t x) { return canon_c_popcount64(x); }
bool u_bit(const uint64_t *bm, uint32_t r) { return canon_c_bit(bm, r); }
uint32_t u_rank8(const uint64_t *bm, const uint8_t *rk, uint32_t r) { return canon_c_rank8(bm, rk, r); }
uint32_t u_rank16(const uint64_t *bm, const uint16_t *rk, uint32_t r) { return canon_c_rank16(bm, rk, r); }
uint32_t u_rank32(const uint64_t *bm, const uint32_t *rk, uint32_t r) { return canon_c_rank32(bm, rk, r); }
uint32_t u_select(uint64_t m, uint32_t i) { return canon_c_select64(m, i); }
canon_str u_str(const unsigned char *pool, uint32_t off, uint32_t len) { return canon_c_str(pool, off, len); }
bool u_eq(canon_str a, canon_str b) { return canon_str_eq(a, b); }
int u_cmp(canon_str a, canon_str b) { return canon_str_cmp(a, b); }
canon_str u_of(const char *s) { return canon_str_of(s); }
size_t u_copy(canon_str s, char *buf, size_t cap) { return canon_str_copy(s, buf, cap); }
void u_width(canon_eval *ev) { canon_c_width_fault(ev); }
void u_range(canon_eval *ev) { canon_c_range_fault(ev); }
