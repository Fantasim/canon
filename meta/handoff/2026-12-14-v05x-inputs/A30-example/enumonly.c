/* A consumer that names only an enum: no value, no container (M2). */
#include <stdio.h>

#include "shop/shop.gen.h"

int main(void) {
    canon_str s = shop_Rarity_ToName(shop_Rarity_rare);
    printf("%.*s\n", (int)s.len, s.ptr);
    return 0;
}
