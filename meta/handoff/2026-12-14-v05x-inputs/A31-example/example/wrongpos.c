/* Must not compile: a row of the root position of `elixirs` passed to the `Read` of `potions` (CS-06, J12). */
#include "shop.gen.h"
void wrong(const shop_Potions *p, const shop_Elixirs *e, shop_PotionView *out);
void wrong(const shop_Potions *p, const shop_Elixirs *e, shop_PotionView *out) {
    shop_Potions_Read(p, shop_Elixirs_At(e, 0), out);
}
