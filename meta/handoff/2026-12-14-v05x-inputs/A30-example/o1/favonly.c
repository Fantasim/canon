/* A consumer that calls only shop's precomputed result of zoo's id type (S2). */
#include <stdio.h>

#include "shop/shop.gen.h"

int main(void) {
    zoo_MonsterId m = shop_Favourite();
    canon_str s = zoo_MonsterId_ToWire(m);
    printf("%.*s\n", (int)s.len, s.ptr);
    return 0;
}
