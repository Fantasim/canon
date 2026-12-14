#include <stdint.h>
#include <stdio.h>
#include <time.h>
uint32_t pc_builtin(uint64_t x);
uint32_t pc_portable(uint64_t x);
uint32_t pc_builtin(uint64_t x) { return (uint32_t)__builtin_popcountll(x); }
uint32_t pc_portable(uint64_t x) {
    x = x - ((x >> 1) & UINT64_C(0x5555555555555555));
    x = (x & UINT64_C(0x3333333333333333)) + ((x >> 2) & UINT64_C(0x3333333333333333));
    x = (x + (x >> 4)) & UINT64_C(0x0f0f0f0f0f0f0f0f);
    return (uint32_t)((x * UINT64_C(0x0101010101010101)) >> 56);
}
#ifdef BENCH
static double now(void) { struct timespec t; clock_gettime(CLOCK_PROCESS_CPUTIME_ID, &t); return (double)t.tv_sec + (double)t.tv_nsec * 1e-9; }
int main(void) {
    enum { N = 1 << 26 };
    uint64_t x = 0x9e3779b97f4a7c15u, acc = 0; double best1 = 1e9, best2 = 1e9; int rep;
    for (rep = 0; rep < 7; ++rep) {
        double t0 = now(); uint32_t i;
        for (i = 0; i < N; ++i) { x ^= x << 13; x ^= x >> 7; x ^= x << 17; acc += pc_builtin(x); }
        double t1 = now();
        for (i = 0; i < N; ++i) { x ^= x << 13; x ^= x >> 7; x ^= x << 17; acc += pc_portable(x); }
        double t2 = now();
        if (t1 - t0 < best1) best1 = t1 - t0; if (t2 - t1 < best2) best2 = t2 - t1;
    }
    printf("builtin %.2f ns/op, portable %.2f ns/op (incl. xorshift) acc=%llu\n", best1 * 1e9 / N, best2 * 1e9 / N, (unsigned long long)acc);
    return 0;
}
#endif
