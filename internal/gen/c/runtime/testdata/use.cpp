// canon_c.h from C++, inside the extern "C" block it opens (CODEGEN.md §8a.8 CS-30, §9): every function called.
#include "canon_c.h"

#include <cstdint>

static_assert(sizeof(canon_map) == sizeof(canon_list), "canon_map and canon_list share one shape");

std::uint64_t use_all(const unsigned char *p, const std::uint64_t *bm, const std::uint8_t *rk8, const std::uint16_t *rk16,
                      const std::uint32_t *rk32, canon_eval *ev, char *buf);

std::uint64_t use_all(const unsigned char *p, const std::uint64_t *bm, const std::uint8_t *rk8, const std::uint16_t *rk16,
                      const std::uint32_t *rk32, canon_eval *ev, char *buf) {
    canon_str a = canon_c_str(p, 1u, 2u);
    canon_str b = canon_str_of("key");
    std::uint64_t sum = canon_c_bits32(p, 3u, 7u) + canon_c_bits64(p, 5u, 40u) + canon_c_popcount64(bm[0]);
    sum += canon_c_rank8(bm, rk8, 70u) + canon_c_rank16(bm, rk16, 70u) + canon_c_rank32(bm, rk32, 70u);
    sum += canon_c_select64(bm[0] | 1u, 0u) + (canon_c_bit(bm, 3u) ? 1u : 0u) + (canon_str_eq(a, b) ? 1u : 0u);
    sum += static_cast<std::uint64_t>(canon_str_cmp(a, b) + 1) + canon_str_copy(b, buf, 8u);
    canon_c_width_fault(ev);
    canon_c_range_fault(ev);
    return sum;
}
