/* Float from file bytes without <string.h> (BINARY.md §6.6): compose the integer by shifts, then copy
 * its object representation byte by byte into the double. Valid C99 and C++17, freestanding. */
#include <stdint.h>
static inline uint64_t canon_bin_le64(const uint8_t *p) {
    uint64_t x = 0;
    for (unsigned i = 0; i < 8u; ++i) x |= (uint64_t)p[i] << (8u * i);
    return x;
}
static inline double canon_bin_f64(const uint8_t *p) {
    const uint64_t u = canon_bin_le64(p);
    double d;
    const unsigned char *s = (const unsigned char *)&u;
    unsigned char *t = (unsigned char *)&d;
    for (unsigned i = 0; i < sizeof d; ++i) t[i] = s[i];
    return d;
}
