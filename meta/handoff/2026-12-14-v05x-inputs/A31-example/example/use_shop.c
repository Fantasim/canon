#include <stdio.h>
#include "shop.gen.h"

/* What a consumer writes: open once over bytes it keeps alive, then find, read, iterate. */
int main(void) {
    static const uint8_t bytes[32] = {0}; /* a program reads, maps or links potions.cbin itself */
    shop_Potions potions;
    canon_bin_error err;
    if (!shop_Potions_Open(&potions, bytes, sizeof bytes, &err)) {
        char text[256];
        (void)canon_bin_render(&err, "potions.cbin", text, sizeof text);
        printf("refused: variant %d at byte %u: %s\n", (int)err.code, (unsigned)err.offset, text);
        return 0;
    }
    canon_str key;
    key.ptr = "heal";
    key.len = 4;
    shop_PotionsRow row;
    if (shop_Potions_Find(&potions, key, &row)) {
        shop_PotionView p;
        int32_t price;
        canon_str tag;
        canon_cursor it;
        shop_Potions_Read(&potions, row, &p);
        canon_rec base;
        if (shop_PotionView_GetPrice(&p, &price)) printf("%.*s costs %d\n", (int)p.name.len, p.name.ptr, (int)price);
        if (shop_PotionView_GetBase(&p, &base)) {
            shop_PotionView b;
            shop_Potions_ReadRec(&potions, base, &b);   /* the recursive record, read through its handle */
        }
        shop_Potions_Tags_Begin(&potions, p.tags, &it);
        while (shop_Potions_Tags_Next(&potions, &it, &tag)) printf("tag %.*s\n", (int)tag.len, tag.ptr);
    }
    for (uint32_t i = 0; i < shop_Potions_Len(&potions); ++i) {
        shop_PotionView p;
        shop_Potions_Read(&potions, shop_Potions_At(&potions, i), &p);
    }
    return 0;
}
