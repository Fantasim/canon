/* The helpers of canon_c.h (CS-32) against helpers_test.go's reference. stdin is a series of commands, one line each,
 * every number in decimal; each prints one line:
 *   p <x>                         canon_c_popcount64
 *   s <m> <i>                     canon_c_select64
 *   r <row> <k> <w>... <d>...     canon_c_bit, then canon_c_rank8, rank16, rank32 of a k-word bitmap and directory
 *   e <la> <a>... <lb> <b>...     canon_str_eq and the sign of canon_str_cmp, of two byte strings
 *   c <cap> <l> <s>...            canon_str_copy into a cap-byte buffer: its result, then the cap bytes written
 *   o <l> <s>...                  canon_str_of of l non-NUL bytes: its length and whether ptr is the argument
 *   f <n>                         n calls alternating canon_c_width_fault and canon_c_range_fault on a zeroed
 *                                 canon_eval: the code, the text and the count kept
 * The first line printed is "le <CANON_C_LE_LOAD>". */
#include <stdio.h>
#include <stdlib.h>

#include "canon_c.h"

#define MAX_WORDS 4
#define MAX_BYTES 64

static unsigned long long number(void) {
    unsigned long long v;
    if (scanf("%llu", &v) != 1) exit(2);
    return v;
}

static size_t bytes(char *buf) {
    size_t n = (size_t)number(), i;
    if (n > MAX_BYTES) exit(2);
    for (i = 0; i < n; ++i) buf[i] = (char)(unsigned char)number();
    return n;
}

static void rank(void) {
    uint64_t bm[MAX_WORDS];
    uint8_t rk8[MAX_WORDS];
    uint16_t rk16[MAX_WORDS];
    uint32_t rk32[MAX_WORDS];
    uint32_t r = (uint32_t)number();
    size_t k = (size_t)number(), i;
    if (k > MAX_WORDS) exit(2);
    for (i = 0; i < k; ++i) bm[i] = (uint64_t)number();
    for (i = 0; i < k; ++i) {
        rk32[i] = (uint32_t)number();
        rk16[i] = (uint16_t)rk32[i];
        rk8[i] = (uint8_t)rk32[i];
    }
    printf("%d %lu %lu %lu\n", canon_c_bit(bm, r) ? 1 : 0, (unsigned long)canon_c_rank8(bm, rk8, r),
           (unsigned long)canon_c_rank16(bm, rk16, r), (unsigned long)canon_c_rank32(bm, rk32, r));
}

static void strings(void) {
    char a[MAX_BYTES], b[MAX_BYTES];
    canon_str x, y;
    int c;
    x.ptr = a;
    x.len = bytes(a);
    y.ptr = b;
    y.len = bytes(b);
    c = canon_str_cmp(x, y);
    printf("%d %d\n", canon_str_eq(x, y) ? 1 : 0, c < 0 ? -1 : (c > 0 ? 1 : 0));
}

static void copy(void) {
    char src[MAX_BYTES], buf[MAX_BYTES + 1];
    size_t cap = (size_t)number(), i, got;
    canon_str s;
    if (cap > MAX_BYTES + 1) exit(2);
    for (i = 0; i < sizeof buf; ++i) buf[i] = 'x';
    s.ptr = src;
    s.len = bytes(src);
    got = canon_str_copy(s, buf, cap);
    printf("%lu", (unsigned long)got);
    for (i = 0; i < cap; ++i) printf(" %u", (unsigned)(unsigned char)buf[i]);
    printf("\n");
}

static void of(void) {
    char s[MAX_BYTES + 1];
    size_t n = bytes(s);
    canon_str r;
    s[n] = '\0';
    r = canon_str_of(s);
    printf("%lu %d\n", (unsigned long)r.len, r.ptr == s ? 1 : 0);
}

static void faults(void) {
    canon_eval ev = {NULL, NULL, 0};
    unsigned long long n = number(), i;
    for (i = 0; i < n; ++i) {
        if (i % 2u == 0u) {
            canon_c_width_fault(&ev);
        } else {
            canon_c_range_fault(&ev);
        }
    }
    printf("%s|%s|%llu\n", ev.code == NULL ? "-" : ev.code, ev.text == NULL ? "-" : ev.text, (unsigned long long)ev.signals);
}

int main(void) {
    char cmd;
    printf("le %d\n", CANON_C_LE_LOAD);
    while (scanf(" %c", &cmd) == 1) {
        switch (cmd) {
        case 'p': printf("%lu\n", (unsigned long)canon_c_popcount64((uint64_t)number())); break;
        case 's': {
            uint64_t m = (uint64_t)number();
            printf("%lu\n", (unsigned long)canon_c_select64(m, (uint32_t)number()));
            break;
        }
        case 'r': rank(); break;
        case 'e': strings(); break;
        case 'c': copy(); break;
        case 'o': of(); break;
        case 'f': faults(); break;
        default: return 2;
        }
    }
    return 0;
}
