/* The consumer of examples/features/c: a C program reading the baked features.c (prefix shop) and
 * features.c.zoo (stable header) through their public surface only. TestCExampleConsumer compiles and
 * runs it; its output is consumer.txt. Shaped as ADR-0030 4.9's use_shop.c. */
#include <stdio.h>
#include <string.h>

#include "shop/c.gen.h"
#include "zoo/zoo.gen.h"

static void pstr(const char *label, canon_str s) {
    printf("%s=%.*s\n", label, (int)s.len, s.ptr);
}

/* Depth-first through views only: the form both modes share (CS-23). */
static void node(const shop_Tree *v, const shop_NodeView *n, int depth) {
    canon_cursor c;
    shop_NodeView kid;
    canon_rec h;
    printf("%*snode %.*s\n", 2 * depth, "", (int)n->name.len, n->name.ptr);
    if (shop_NodeView_GetNext(n, &h)) {
        shop_NodeView nx;
        shop_Tree_ReadRec(v, h, &nx);
        printf("%*s next:\n", 2 * depth, "");
        node(v, &nx, depth + 1);
    }
    shop_Tree_Kids_Begin(v, n->kids, &c);
    while (shop_Tree_Kids_Next(v, &c, &kid)) node(v, &kid, depth + 1);
}

static void shape(const shop_Shapes *v, const shop_ShapeView *s, int depth) {
    uint32_t i;
    printf("%*s%.*s", 2 * depth, "", (int)shop_ShapeKind_ToName(s->kind).len, shop_ShapeKind_ToName(s->kind).ptr);
    if (s->kind == shop_ShapeKind_herb) printf(" size=%lld", (long long)s->as.herb.size);
    printf("\n");
    if (s->kind != shop_ShapeKind_forest) return;
    for (i = 0; i < shop_Shapes_Forest_Kids_Len(v, s->as.forest.kids); ++i) {
        shop_ShapeView kid;
        shop_Shapes_Forest_Kids_ReadAt(v, s->as.forest.kids, i, &kid);
        shape(v, &kid, depth + 1);
    }
}

static void shelf_node(const shop_Shelves *v, const shop_NodeView *n, int depth) {
    uint32_t i;
    printf("%*snode %.*s\n", 2 * depth, "", (int)n->name.len, n->name.ptr);
    for (i = 0; i < shop_Shelves_Node_Kids_Len(v, n->kids); ++i) {
        shop_NodeView kid;
        shop_Shelves_Node_Kids_ReadAt(v, n->kids, i, &kid);
        shelf_node(v, &kid, depth + 1);
    }
}

static void forest_node(const shop_Forests *v, const shop_NodeView *n, int depth) {
    uint32_t i;
    printf("%*snode %.*s\n", 2 * depth, "", (int)n->name.len, n->name.ptr);
    for (i = 0; i < shop_Forests_Node_Kids_Len(v, n->kids); ++i) {
        shop_NodeView kid;
        shop_Forests_Node_Kids_ReadAt(v, n->kids, i, &kid);
        forest_node(v, &kid, depth + 1);
    }
}

static void item(const shop_Items *v, shop_ItemsRow r) {
    shop_Items_PriceRow p = shop_Items_GetPrice(v, r);
    canon_list tags = shop_Items_GetTags(v, r), w = shop_Items_GetWeights(v, r);
    canon_list effects = shop_Items_GetEffects(v, r), flags = shop_Items_GetFlags(v, r);
    canon_map stock = shop_Items_GetStock(v, r);
    uint32_t i, j;
    float disc;
    zoo_MonsterId mon;
    shop_ItemId up;
    canon_str note, s;
    int64_t n;

    printf("item id=%d code=%u cheap=%d retired=%d\n", (int)shop_Items_GetId(v, r), (unsigned)shop_Items_GetCode(v, r),
           (int)shop_Items_IsCheap(v, r), (int)shop_Items_Retired(v, r));
    pstr("  key", shop_Items_Key(v, r));
    pstr("  name", shop_Items_GetName(v, r));
    pstr("  rarity", shop_Rarity_ToName(shop_Items_GetRarity(v, r)));
    printf("  weight=%lld serial=%lld\n", (long long)shop_Items_GetWeight(v, r), (long long)shop_Items_GetSerial(v, r));
    printf("  gold=%lld", (long long)shop_Items_Price_GetGold(v, p));
    if (shop_Items_Price_GetDiscount(v, p, &disc)) printf(" discount=%a", (double)disc);
    printf("\n");
    {
        canon_cursor c;
        shop_Items_Tags_Begin(v, tags, &c);
        while (shop_Items_Tags_Next(v, &c, &s)) pstr("  tag", s);
    }
    for (i = 0; i < shop_Items_Weights_Len(v, w); ++i) {
        canon_list row = shop_Items_Weights_At(v, w, i);
        printf("  weights[%u]=", (unsigned)i);
        for (j = 0; j < shop_Items_Weights_Elem_Len(v, row); ++j)
            printf("%lld ", (long long)shop_Items_Weights_Elem_At(v, row, j));
        printf("\n");
    }
    for (i = 0; i < shop_Items_Effects_Len(v, effects); ++i) {
        shop_EffectView ev;
        shop_Items_Effects_ReadAt(v, effects, i, &ev);
        pstr("  effect", shop_EffectKind_ToName(ev.kind));
        if (ev.kind == shop_EffectKind_heal) printf("    hp=%lld\n", (long long)ev.as.heal.hp);
        if (ev.kind == shop_EffectKind_buff) {
            pstr("    element", shop_Element_ToName(ev.as.buff.element));
            printf("    length_ms=%lld\n", (long long)ev.as.buff.length);
        }
    }
    for (i = 0; i < shop_Items_Stock_Len(v, stock); ++i) {
        pstr("  stock", shop_Element_ToWire(shop_Items_Stock_KeyAt(v, stock, i)));
        printf("    value=%lld\n", (long long)shop_Items_Stock_ValueAt(v, stock, i));
    }
    {
        uint32_t at;
        if (shop_Items_Stock_Find(v, stock, shop_Element_WATER, &at))
            printf("  stock[WATER] found v=%lld\n", (long long)shop_Items_Stock_ValueAt(v, stock, at));
        else
            printf("  stock[WATER] absent at=%u\n", (unsigned)at);
    }
    for (i = 0; i < shop_Items_Flags_Len(v, flags); ++i) pstr("  flag", shop_Flag_ToWire(shop_Items_Flags_At(v, flags, i)));
    if (shop_Items_GetSellTo(v, r, &mon)) {
        const zoo_Monsters *zm = zoo_GetMonsters();
        pstr("  sellTo", zoo_Monsters_GetName(zm, zoo_Monsters_Get(zm, mon)));
    }
    if (shop_Items_GetUpgrade(v, r, &up)) pstr("  upgrade", shop_Items_GetName(v, shop_Items_Get(v, up)));
    if (shop_Items_GetNote(v, r, &note)) pstr("  note", note);
    switch (shop_Items_GetTargetBranch(v, r)) {
    case shop_TargetBranch_common:
        if (shop_Items_GetTargetAsCommon(v, r, &n)) printf("  target int=%lld\n", (long long)n);
        break;
    case shop_TargetBranch_fine:
        if (shop_Items_GetTargetAsFine(v, r, &s)) pstr("  target string", s);
        break;
    case shop_TargetBranch_rare:
        if (shop_Items_GetTargetAsRare(v, r, &mon)) pstr("  target monster", zoo_MonsterId_ToWire(mon));
        break;
    }
}

int main(void) {
    const shop_Items *items = shop_GetItems();
    const shop_Shop *sh = shop_GetShop();
    const shop_Wildlife *wl = shop_GetWildlife();
    shop_ItemsRow found;
    shop_ItemView view;
    shop_ShopView sv;
    zoo_MonsterView mv;
    shop_NodeView root;
    canon_eval ev = {NULL, NULL, 0};
    shop_ItemId id;
    uint32_t i;
    char buf[8];
    int64_t b;

    printf("MAX_STACK=%lld TAX_RATE=%a RESTOCK=%lld SHOP_NAME=%s len=%u\n", (long long)shop_MAX_STACK, shop_TAX_RATE,
           (long long)shop_RESTOCK, shop_SHOP_NAME, (unsigned)(sizeof(shop_SHOP_NAME) - 1u));
    for (i = 0; i < shop_Items_Len(items); ++i) item(items, shop_Items_At(items, i));

    shop_Items_Read(items, shop_Items_At(items, 1), &view);
    {
        float d;
        canon_str nt;
        shop_ItemId upg;
        bool hd = shop_PriceView_GetDiscount(&view.price, &d), hn = shop_ItemView_GetNote(&view, &nt);
        bool hu = shop_ItemView_GetUpgrade(&view, &upg);
        printf("view code=%u gold=%lld discount? %d note? %d upgrade? %d %d tags=%u effects=%u target=%.*s\n",
               (unsigned)view.code, (long long)view.price.gold, (int)hd, (int)hn, (int)hu, (int)upg,
               (unsigned)shop_Items_Tags_Len(items, view.tags), (unsigned)shop_Items_Effects_Len(items, view.effects),
               (int)view.target.as.fine.len, view.target.as.fine.ptr);
    }

    printf("find herb: %d\n", shop_Items_Find(items, canon_str_of("herb"), &found) && shop_Items_GetCode(items, found) == 20);
    {
        bool hit;
        found.i_ = 7u;
        hit = shop_Items_Find(items, canon_str_of("nope"), &found); /* a call first: argument order is unspecified */
        printf("find nope: %d out=%u\n", (int)hit, (unsigned)found.i_);
        found.i_ = 7u;
        hit = shop_ItemId_FromCode(12, &id);
        printf("by code 12: %d\n", (int)hit);
    }
    /* C writes no shop_Items_FindByCode for a coded table's code field (CODEGEN.md CS-10): FromCode then Get. */
    printf("by code 11: %d\n", shop_ItemId_FromCode(11, &id) && shop_Items_GetId(items, shop_Items_Get(items, id)) == shop_ItemId_shield);

    {
        shop_Flag f;
        printf("flag members: %d %d %d; from wire magic: %d; from code 3: %d\n", (int)shop_Flag_Member(0),
               (int)shop_Flag_Member(1), (int)shop_Flag_Member(2), shop_Flag_FromWire(canon_str_of("magic"), &f) && f == shop_Flag_magic,
               (int)shop_Flag_FromCode(3, &f));
    }
    printf("id from code 20: %d\n", shop_ItemId_FromCode(20, &id) && id == shop_ItemId_herb);
    {
        shop_Element el;
        printf("element from wire WIND: %d\n", shop_Element_FromWire(canon_str_of("WIND"), &el) && el == shop_Element_WIND);
    }

    shop_Shop_Read(sh, &sv);
    printf("shop open=%d featured=%d prices=%u ", (int)sv.open, (int)sv.featured, (unsigned)shop_Shop_Prices_Len(sh, sv.prices));
    (void)canon_str_copy(sv.name, buf, sizeof buf);
    printf("name(copied, 8)=%s\n", buf);
    for (i = 0; i < shop_Shop_Prices_Len(sh, sv.prices); ++i) {
        shop_PriceView pv;
        shop_Shop_Prices_Read(sh, shop_Shop_Prices_At(sh, sv.prices, i), &pv);
        float d;
        bool hd = shop_PriceView_GetDiscount(&pv, &d);
        printf("  price %lld discount? %d %a\n", (long long)pv.gold, (int)hd, (double)d);
    }
    shop_Tree_Read(shop_GetTree(), shop_Tree_At(shop_GetTree(), 0), &root);
    node(shop_GetTree(), &root, 0);
    {
        const shop_Shapes *shp = shop_GetShapes();
        shop_ShapeView sv0;
        shop_Shapes_Read(shp, shop_Shapes_At(shp, 0), &sv0);
        shape(shp, &sv0, 0);
    }
    {
        const shop_Shelves *sl = shop_GetShelves();
        for (i = 0; i < shop_Shelves_Len(sl); ++i) {
            shop_ShelfView shv;
            shop_NodeView rn;
            shop_Shelves_Read(sl, shop_Shelves_At(sl, i), &shv);
            printf("shelf %.*s root? ", (int)shv.label.len, shv.label.ptr);
            if (shop_ShelfView_GetRoot(&shv, &rn)) {
                printf("yes\n");
                shelf_node(sl, &rn, 1);
            } else {
                printf("no\n");
            }
        }
    }
    {
        const shop_Forests *fo = shop_GetForests();
        const shop_Pairs *pa = shop_GetPairs();
        for (i = 0; i < shop_Forests_Len(fo); ++i) {
            shop_ForestView fv;
            uint32_t k;
            shop_Forests_Read(fo, shop_Forests_At(fo, i), &fv);
            printf("forest %u trees=%u\n", (unsigned)i, (unsigned)shop_Forests_Trees_Len(fo, fv.trees));
            for (k = 0; k < shop_Forests_Trees_Len(fo, fv.trees); ++k) {
                shop_NodeView t;
                shop_Forests_Trees_ReadAt(fo, fv.trees, k, &t);
                forest_node(fo, &t, 1);
            }
        }
        for (i = 0; i < shop_Pairs_Len(pa); ++i) {
            shop_PairView pv;
            shop_NodeView l, r;
            bool hl, hr;
            shop_Pairs_Read(pa, shop_Pairs_At(pa, i), &pv);
            hl = shop_PairView_GetLeft(&pv, &l);
            hr = shop_PairView_GetRight(&pv, &r);
            printf("pair %u left=%.*s(%d) right=%.*s(%d)\n", (unsigned)i, (int)l.name.len, l.name.ptr, (int)hl,
                   (int)r.name.len, r.name.ptr, (int)hr);
        }
    }
    {
        const shop_Chain *ch = shop_GetChain();
        shop_AView a;
        shop_BView bv;
        canon_rec h;
        shop_Chain_Read(ch, shop_Chain_At(ch, 0), &a);
        for (;;) {
            printf("chain A %.*s", (int)a.name.len, a.name.ptr);
            shop_Chain_B_ReadRec(ch, a.b, &bv);
            printf(" -> B %lld\n", (long long)bv.n);
            if (!shop_BView_GetA(&bv, &h)) break;
            shop_Chain_ReadRec(ch, h, &a);
        }
    }
    {
        canon_str m = shop_GetMotto();
        printf("motto=%.*s\n", (int)m.len, m.ptr);
    }
    shop_Wildlife_Read(wl, shop_Wildlife_At(wl, 0), &mv);
    printf("wildlife ");
    pstr("name", mv.name);

    printf("priceOf(rare, WIND)=%lld\n", (long long)shop_PriceOf(shop_Rarity_rare, shop_Element_WIND));
    b = shop_Bulk(&ev, 3);
    printf("bulk(3)=%lld code=%s\n", (long long)b, ev.code ? ev.code : "-");
    b = shop_Bulk(&ev, 9);
    printf("bulk(9)=%lld code=%s signals=%llu\n", (long long)b, ev.code ? ev.code : "-", (unsigned long long)ev.signals);
    {
        canon_eval ue = {NULL, NULL, 0};
        for (i = 0; i <= 20u; i += 5u) printf("upgradeBonus(%u)=%lld\n", (unsigned)i, (long long)shop_UpgradeBonus(&ue, (int64_t)i));
        b = shop_UpgradeBonus(&ue, 21);
        printf("upgradeBonus(21)=%lld code=%s signals=%llu\n", (long long)b, ue.code ? ue.code : "-", (unsigned long long)ue.signals);
    }
    return 0;
}
