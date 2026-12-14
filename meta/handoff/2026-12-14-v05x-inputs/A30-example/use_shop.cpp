// ADR-0030 worked example: the same headers from C++17 (they open extern "C" themselves).
#include <cstdio>

#include "shop/shop.gen.h"

int main() {
    const shop_Items *items = shop_GetItems();
    shop_ItemView view;
    canon_eval ev = {nullptr, nullptr, 0};
    shop_Items_Read(items, shop_Items_Get(items, shop_ItemId_sword), &view);
    std::printf("C++: sword gold=%lld flags=%u target=%d bulk(4)=%lld\n", static_cast<long long>(view.price.gold),
                static_cast<unsigned>(shop_Items_Flags_Len(items, view.flags)), static_cast<int>(view.target.as.rare),
                static_cast<long long>(shop_Bulk(&ev, 4)));
#ifdef WRONGPOS
    shop_Shop_Prices_GetGold(shop_GetShop(), shop_Items_GetPrice(items, shop_Items_At(items, 0)));  // another position's row
#endif
#ifdef MIX
    shop_ItemId bad = 10;                     // an int is no id in C++
    shop_Items_Get(items, zoo_MonsterId_bear); // another domain
#endif
    return 0;
}
