/* CL-11's measurement: one getter per window and width, reading a packed array at row i. The 32-bit window serves
 * widths up to 25, the 8-byte one up to 57. */
#include "canon_c.h"

extern const unsigned char canon_test_codes[];

uint32_t w32_7(uint32_t i);
uint32_t w32_25(uint32_t i);
uint64_t w64_7(uint32_t i);
uint64_t w64_25(uint32_t i);
uint64_t w64_33(uint32_t i);
uint64_t w64_57(uint32_t i);

uint32_t w32_7(uint32_t i) { return canon_c_bits32(canon_test_codes, i * 7u, 7u); }
uint32_t w32_25(uint32_t i) { return canon_c_bits32(canon_test_codes, i * 25u, 25u); }
uint64_t w64_7(uint32_t i) { return canon_c_bits64(canon_test_codes, i * 7u, 7u); }
uint64_t w64_25(uint32_t i) { return canon_c_bits64(canon_test_codes, i * 25u, 25u); }
uint64_t w64_33(uint32_t i) { return canon_c_bits64(canon_test_codes, i * 33u, 33u); }
uint64_t w64_57(uint32_t i) { return canon_c_bits64(canon_test_codes, i * 57u, 57u); }
