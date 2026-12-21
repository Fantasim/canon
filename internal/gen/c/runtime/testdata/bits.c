/* CL-11's bit readers against bits_test.go's reference. stdin is a series of commands:
 *   a <n> <byte>...          an array of exactly n bytes (malloc'd, so a sanitizer sees any read past it)
 *   q <reader> <w> <pos>     prints canon_c_bits32 (reader 32) or canon_c_bits64 (64) of the current array
 * The first line printed is "le <CANON_C_LE_LOAD>": which window path was compiled. */
#include <stdio.h>
#include <stdlib.h>

#include "canon_c.h"

static unsigned char *read_array(unsigned char *old) {
    unsigned long n, i;
    unsigned char *p;
    free(old);
    if (scanf("%lu", &n) != 1) exit(2);
    p = (unsigned char *)malloc(n);
    if (p == NULL) exit(2);
    for (i = 0; i < n; ++i) {
        unsigned b;
        if (scanf("%u", &b) != 1) exit(2);
        p[i] = (unsigned char)b;
    }
    return p;
}

int main(void) {
    unsigned char *p = NULL;
    char cmd;
    printf("le %d\n", CANON_C_LE_LOAD);
    while (scanf(" %c", &cmd) == 1) {
        unsigned reader, w;
        unsigned long long pos;
        if (cmd == 'a') {
            p = read_array(p);
            continue;
        }
        if (cmd != 'q' || p == NULL || scanf("%u %u %llu", &reader, &w, &pos) != 3) return 2;
        if (reader == 32u) {
            printf("%lu\n", (unsigned long)canon_c_bits32(p, (uint32_t)pos, w));
        } else {
            printf("%llu\n", (unsigned long long)canon_c_bits64(p, (uint64_t)pos, w));
        }
    }
    free(p);
    return 0;
}
