#include "shop.gen.h"
#if UINTPTR_MAX > 0xFFFFFFFFu
int a[(sizeof(shop_Potions)==40 && sizeof(canon_list)==16 && sizeof(canon_cursor)==32 && sizeof(canon_rec)==16)?1:-1];
#else
int a[(sizeof(shop_Potions)==32 && sizeof(canon_list)==12 && sizeof(canon_cursor)==20 && sizeof(canon_rec)==8)?1:-1];
#endif
