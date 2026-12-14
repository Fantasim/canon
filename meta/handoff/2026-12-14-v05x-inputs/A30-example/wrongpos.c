/* Must not compile: a row handle of one position passed to another position's accessor (J12). */
#include "shop/shop.gen.h"

int64_t wrong(void);
int64_t wrong(void) {
    const shop_Items *items = shop_GetItems();
    shop_Items_PriceRow p = shop_Items_GetPrice(items, shop_Items_At(items, 0));
    return shop_Shop_Prices_GetGold(shop_GetShop(), p);
}
