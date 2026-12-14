/* A second unit: it is handed a container and only reads (review S1). */
#include "shop.gen.h"
int read_first(const shop_Potions *v);
int read_first(const shop_Potions *v) {
    shop_PotionView p;
    if (shop_Potions_Len(v) == 0) return 0;
    shop_Potions_Read(v, shop_Potions_At(v, 0), &p);
    return (int)p.name.len;
}
