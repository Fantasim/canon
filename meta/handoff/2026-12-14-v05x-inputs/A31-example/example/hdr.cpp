#include "shop.gen.h"
int main() { shop_PotionView p = shop_PotionView(); int32_t x; canon_rec r; return (shop_PotionView_GetPrice(&p, &x) || shop_PotionView_GetBase(&p, &r)) ? 1 : 0; }
