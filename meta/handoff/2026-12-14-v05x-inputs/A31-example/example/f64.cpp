#include "f64.h"
#include <stdio.h>
int main(void) { static const uint8_t one[8] = {0,0,0,0,0,0,0xF0,0x3F}; double d = canon_bin_f64(one); printf("%g\n", d); return d == 1.0 ? 0 : 1; }
