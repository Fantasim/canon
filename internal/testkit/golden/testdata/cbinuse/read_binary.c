/* A program that reads every value of examples/features/binary through the generated C API, data mode (ADR-0031).
 * It opens the .cbin files, prints every row, then looks rows up in both directions and shows two files refused.
 * Every byte of a file is checked by Open, so no read after it can fail (CBR-02, CBR-04). Nothing is allocated: the
 * containers, views, cursors and scratch buffers are the program's own variables (CBR-11). */
#include <inttypes.h>
#include <stdio.h>
#include <string.h> /* memcpy and memcmp only */

#include "binary.gen.h"
#include "load.h"
#include "staledep.gen.h"

/* The room for one refusal's text, and for the scratch of one Open. */
#define TEXT_BYTES 512
#define SCRATCH_WORDS 4096u

/* A failed check is printed and remembered: the program ends with status 1. */
static int failures;

/* False when the check failed: whatever depends on what it checked is then left out, never run. */
static bool expect(bool ok, const char *what) {
    if (!ok) {
        printf("FAILED: %s\n", what);
        ++failures;
    }
    return ok;
}

/* ---- how one value of each type is printed ---- */

static void put_int(int64_t v) { printf("%" PRId64, v); }
static void put_uint(uint64_t v) { printf("%" PRIu64, v); }
static void put_bool(bool v) { putchar(v ? 'T' : 'F'); }
static void put_duration(int64_t ms) { printf("%" PRId64 "ms", ms); }

/* A float as its IEEE bits, so no digit is rounded. */
static void put_double(double v) {
    uint64_t bits;
    memcpy(&bits, &v, sizeof bits);
    printf("f%016" PRIx64, bits);
}

static void put_float(float v) {
    uint32_t bits;
    memcpy(&bits, &v, sizeof bits);
    printf("f%08" PRIx32, bits);
}

/* A string of the file is a pointer and a length, with no terminator: it is never passed to printf as %s. */
static void put_str(canon_str s) {
    size_t i;
    putchar('s');
    for (i = 0u; i < s.len; ++i) printf("%02x", (unsigned)(unsigned char)s.ptr[i]);
}

static void put_ref(canon_str key) {
    putchar('@');
    put_str(key);
}

/* An enum is printed as its position among the members: Grade has codes, so its position is not its value. */
static void put_member(size_t position) { printf("#%zu", position); }

/* A literal union is one string. Open refused a free text equal to a literal (CBS-03), so the text says which it is. */
static void put_tag(canon_str tag) {
    if (canon_str_eq(tag, canon_str_of("any"))) {
        printf("L1");
    } else if (canon_str_eq(tag, canon_str_of("none"))) {
        printf("L2");
    } else {
        putchar('U');
        put_str(tag);
    }
}

/* ---- big, capped, levels: keyed lists, found by an Int key ---- */

static void print_big_row(const features_binary_RowView *r) {
    int64_t n;
    canon_str s;
    float half;

    putchar('{');
    put_int(r->n);
    putchar(' ');
    put_int(r->small);
    putchar(' ');
    put_int(r->wide);
    putchar(' ');
    put_str(r->label);
    putchar(' ');
    /* An optional field is read through its Get, which says whether the file holds a value. */
    if (features_binary_RowView_GetOpt(r, &n)) {
        put_int(n);
    } else {
        putchar('~');
    }
    putchar(' ');
    if (features_binary_RowView_GetText(r, &s)) {
        put_str(s);
    } else {
        putchar('~');
    }
    putchar(' ');
    if (features_binary_RowView_GetHalf(r, &half)) {
        put_float(half);
    } else {
        putchar('~');
    }
    putchar(' ');
    put_member(features_binary_Grade_ToPosition(r->grade));
    printf(" }");
}

static void print_big(const features_binary_Big *v) {
    uint32_t i;
    putchar('[');
    for (i = 0u; i < features_binary_Big_Len(v); ++i) {
        features_binary_RowView r;
        features_binary_Big_Read(v, features_binary_Big_At(v, i), &r);
        print_big_row(&r);
        putchar(' ');
    }
    puts("]");
}

static void print_capped(const features_binary_Capped *v) {
    uint32_t i;
    putchar('[');
    for (i = 0u; i < features_binary_Capped_Len(v); ++i) {
        features_binary_CapView r;
        features_binary_Capped_Read(v, features_binary_Capped_At(v, i), &r);
        putchar('{');
        put_int(r.k);
        putchar(' ');
        put_str(r.v);
        printf(" } ");
    }
    puts("]");
}

static void print_levels(const features_binary_Levels *v) {
    uint32_t i;
    putchar('[');
    for (i = 0u; i < features_binary_Levels_Len(v); ++i) {
        features_binary_LevelView r;
        features_binary_Levels_Read(v, features_binary_Levels_At(v, i), &r);
        putchar('{');
        put_int(r.n);
        putchar(' ');
        put_str(r.name);
        printf(" } ");
    }
    puts("]");
}

/* ---- tree: a recursive record, walked with a cursor over each node's children ---- */

static void print_node(const features_binary_Tree *v, const features_binary_NodeView *node) {
    canon_cursor kids;
    features_binary_NodeView kid;

    putchar('{');
    put_str(node->label);
    printf(" [");
    /* The cursor steps over each child once. ReadAt(i) would step over the ones before it every time. */
    features_binary_Tree_Kids_Begin(v, node->kids, &kids);
    while (features_binary_Tree_Kids_Next(v, &kids, &kid)) {
        print_node(v, &kid);
        putchar(' ');
    }
    printf("] }");
}

/* ---- scalars: every list of the record, each read with its own cursor ---- */

#define PRINT_LIST(field, list, type, put)                                                                  \
    do {                                                                                                    \
        canon_cursor cursor;                                                                                \
        type item;                                                                                          \
        putchar('[');                                                                                       \
        features_binary_Scalars_##field##_Begin(v, list, &cursor);                                          \
        while (features_binary_Scalars_##field##_Next(v, &cursor, &item)) {                                 \
            put(item);                                                                                      \
            putchar(' ');                                                                                   \
        }                                                                                                   \
        printf("] ");                                                                                       \
    } while (0)

static void put_wide(features_binary_Wide w) { put_member((size_t)w); }
static void put_i8(int8_t n) { put_int(n); }
static void put_u8(uint8_t n) { put_uint(n); }
static void put_i16(int16_t n) { put_int(n); }
static void put_u16(uint16_t n) { put_uint(n); }
static void put_i32(int32_t n) { put_int(n); }
static void put_u32(uint32_t n) { put_uint(n); }

static void print_scalars(const features_binary_Scalars *v) {
    features_binary_ScalarsView s;

    features_binary_Scalars_Read(v, &s); /* a record value has no rows: Read takes the container alone */
    putchar('{');
    PRINT_LIST(Bools, s.bools, bool, put_bool);
    PRINT_LIST(I8, s.i8, int8_t, put_i8);
    PRINT_LIST(U8, s.u8, uint8_t, put_u8);
    PRINT_LIST(I16, s.i16, int16_t, put_i16);
    PRINT_LIST(U16, s.u16, uint16_t, put_u16);
    PRINT_LIST(I32, s.i32, int32_t, put_i32);
    PRINT_LIST(U32, s.u32, uint32_t, put_u32);
    PRINT_LIST(Ints, s.ints, int64_t, put_int);
    PRINT_LIST(U64, s.u64, uint64_t, put_uint);
    PRINT_LIST(Floats, s.floats, double, put_double);
    PRINT_LIST(Floats32, s.floats32, float, put_float);
    PRINT_LIST(Durations, s.durations, int64_t, put_duration);
    PRINT_LIST(Strings, s.strings, canon_str, put_str);
    PRINT_LIST(Wide, s.wide, features_binary_Wide, put_wide);
    put_member((size_t)s.rarity);
    putchar(' ');
    put_str(s.rarityName);
    puts(" }");
}

/* ---- items: a table of every construct ---- */

static void print_effect(const features_binary_EffectView *e) {
    putchar('<');
    put_int((int64_t)e->kind);
    printf(">{");
    switch (e->kind) {
    case features_binary_EffectKind_heal:
        put_int(e->as.heal.amount);
        putchar(' ');
        put_duration(e->as.heal.over);
        putchar(' ');
        break;
    case features_binary_EffectKind_buff:
        put_member((size_t)e->as.buff.stat);
        putchar(' ');
        put_float(e->as.buff.factor);
        putchar(' ');
        break;
    case features_binary_EffectKind_cleanse: break; /* a case with no field */
    }
    putchar('}');
}

/* The lists of one item: a list of records fills a view. A list of optional elements has no cursor, so it is walked
 * by index. */
static void print_item_lists(const features_binary_Items *v, const features_binary_ItemView *it) {
    canon_cursor cursor;
    features_binary_PartView part;
    features_binary_Perm perm;
    int64_t n;
    uint32_t i;

    putchar('[');
    for (i = 0u; i < features_binary_Items_Flags_Len(v, it->flags); ++i) {
        bool flag;
        if (features_binary_Items_Flags_At(v, it->flags, i, &flag)) {
            putchar('?');
            put_bool(flag);
        } else {
            putchar('~');
        }
        putchar(' ');
    }
    printf("] [");
    for (i = 0u; i < features_binary_Items_Slots_Len(v, it->slots); ++i) {
        features_binary_ProbeView probe;
        if (features_binary_Items_Slots_ReadAt(v, it->slots, i, &probe)) {
            printf("?{");
            put_int(probe.n);
            printf(" }");
        } else {
            putchar('~');
        }
        putchar(' ');
    }
    printf("] [");
    features_binary_Items_Counts_Begin(v, it->counts, &cursor);
    while (features_binary_Items_Counts_Next(v, &cursor, &n)) {
        put_int(n);
        putchar(' ');
    }
    printf("] [");
    features_binary_Items_Scores_Begin(v, it->scores, &cursor);
    while (features_binary_Items_Scores_Next(v, &cursor, &n)) {
        put_int(n);
        putchar(' ');
    }
    printf("] [");
    for (i = 0u; i < features_binary_Items_Tags_Len(v, it->tags); ++i) {
        canon_str tag;
        if (features_binary_Items_Tags_At(v, it->tags, i, &tag)) {
            putchar('?');
            put_str(tag);
        } else {
            putchar('~');
        }
        putchar(' ');
    }
    printf("] [");
    features_binary_Items_Parts_Begin(v, it->parts, &cursor);
    while (features_binary_Items_Parts_Next(v, &cursor, &part)) {
        putchar('{');
        put_str(part.name);
        putchar(' ');
        put_uint(part.count);
        printf(" } ");
    }
    printf("] B");
    features_binary_Items_Perms_Begin(v, it->perms, &cursor);
    while (features_binary_Items_Perms_Next(v, &cursor, &perm)) {
        put_member(features_binary_Perm_ToPosition(perm));
        putchar(',');
    }
    putchar(' ');
}

/* The maps of one item, in the order the file holds their pairs. */
static void print_item_maps(const features_binary_Items *v, const features_binary_ItemView *it) {
    canon_cursor cursor;
    canon_str name, item;
    int64_t delta, value;
    features_binary_Rarity rarity;

    printf("M[");
    features_binary_Items_ByName_Begin(v, it->byName, &cursor);
    while (features_binary_Items_ByName_Next(v, &cursor, &name, &value)) {
        put_str(name);
        putchar('=');
        put_int(value);
        putchar(' ');
    }
    printf("] M[");
    features_binary_Items_ByDelta_Begin(v, it->byDelta, &cursor);
    while (features_binary_Items_ByDelta_Next(v, &cursor, &delta, &name)) {
        put_int(delta);
        putchar('=');
        put_str(name);
        putchar(' ');
    }
    printf("] M[");
    features_binary_Items_ByRarity_Begin(v, it->byRarity, &cursor);
    while (features_binary_Items_ByRarity_Next(v, &cursor, &rarity, &value)) {
        put_member((size_t)rarity);
        putchar('=');
        put_int(value);
        putchar(' ');
    }
    printf("] M[");
    features_binary_Items_ByItem_Begin(v, it->byItem, &cursor);
    while (features_binary_Items_ByItem_Next(v, &cursor, &item, &value)) {
        put_ref(item);
        putchar('=');
        put_int(value);
        putchar(' ');
    }
    printf("] ");
}

/* The fields after the maps: variants, dependent values, refs and the stored result. */
static void print_item_rest(const features_binary_ItemView *it) {
    features_binary_EffectView alt;
    features_binary_ParamView param;
    canon_str next;
    int64_t stage;

    print_effect(&it->effect);
    putchar(' ');
    if (features_binary_ItemView_GetAlt(it, &alt)) {
        print_effect(&alt);
    } else {
        putchar('~');
    }
    putchar(' ');
    put_member((size_t)it->shape);
    putchar(' ');
    /* A dependent value's branch says which member of its union is filled. */
    if (features_binary_ItemView_GetParam(it, &param)) {
        printf("D%d", (int)param.branch);
        if (param.branch == features_binary_ParamBranch_count) {
            put_int(param.as.count);
        } else {
            put_str(param.as.name);
        }
    } else {
        putchar('~');
    }
    putchar(' ');
    /* A ref into a table whose C emit is baked is that table's id. */
    put_ref(features_binary_ids_BadgeId_ToWire(it->badge));
    printf(" D%d", (int)it->lesson.branch);
    if (it->lesson.branch == features_binary_LessonBranch_text) {
        put_str(it->lesson.as.text);
    } else {
        put_int(it->lesson.as.sound);
    }
    putchar(' ');
    if (features_binary_ItemView_GetNext(it, &next)) {
        put_ref(next);
    } else {
        putchar('~');
    }
    putchar(' ');
    if (features_binary_ItemView_GetStage(it, &stage)) {
        putchar('@');
        put_int(stage);
    } else {
        putchar('~');
    }
    printf(" |");
    put_bool(it->isRare);
    printf(" }");
}

static void print_item(const features_binary_Items *v, const features_binary_ItemView *it) {
    canon_str s;
    double weight;

    putchar('{');
    put_str(it->title);
    putchar(' ');
    put_member((size_t)it->rarity);
    putchar(' ');
    put_member(features_binary_Grade_ToPosition(it->grade));
    putchar(' ');
    put_int(it->level);
    putchar(' ');
    if (features_binary_ItemView_GetNote(it, &s)) {
        put_str(s);
    } else {
        putchar('~');
    }
    putchar(' ');
    if (features_binary_ItemView_GetWeight(it, &weight)) {
        put_double(weight);
    } else {
        putchar('~');
    }
    putchar(' ');
    if (features_binary_ItemView_GetAlias(it, &s)) {
        put_str(s);
    } else {
        putchar('~');
    }
    putchar(' ');
    if (features_binary_ItemView_GetIcon(it, &s)) {
        put_str(s);
    } else {
        putchar('~');
    }
    putchar(' ');
    put_tag(it->tag);
    putchar(' ');
    put_str(it->code);
    putchar(' ');
    print_item_lists(v, it);
    print_item_maps(v, it);
    print_item_rest(it);
}

static void print_items(const features_binary_Items *v) {
    uint32_t i;
    printf("T[");
    for (i = 0u; i < features_binary_Items_Len(v); ++i) {
        features_binary_ItemsRow row = features_binary_Items_At(v, i);
        features_binary_ItemView it;
        features_binary_Items_Read(v, row, &it);
        put_str(features_binary_Items_Key(v, row));
        if (features_binary_Items_Retired(v, row)) putchar('!');
        putchar(':');
        print_item(v, &it);
        putchar(' ');
    }
    puts("]");
}

/* ---- the second package: specs, and rows decided by a ref into them ---- */

static void print_specs(const features_binary_staledep_Specs *v) {
    uint32_t i;
    printf("T[");
    for (i = 0u; i < features_binary_staledep_Specs_Len(v); ++i) {
        features_binary_staledep_SpecsRow row = features_binary_staledep_Specs_At(v, i);
        features_binary_staledep_SpecView spec;
        features_binary_staledep_Specs_Read(v, row, &spec);
        put_str(features_binary_staledep_Specs_Key(v, row));
        if (features_binary_staledep_Specs_Retired(v, row)) putchar('!');
        printf(":{");
        put_member((size_t)spec.kind);
        printf(" } ");
    }
    puts("]");
}

static void print_rows(const features_binary_staledep_Rows *v) {
    uint32_t i;
    printf("T[");
    for (i = 0u; i < features_binary_staledep_Rows_Len(v); ++i) {
        features_binary_staledep_RowsRow row = features_binary_staledep_Rows_At(v, i);
        features_binary_staledep_RowView r;
        features_binary_staledep_Rows_Read(v, row, &r);
        put_str(features_binary_staledep_Rows_Key(v, row));
        if (features_binary_staledep_Rows_Retired(v, row)) putchar('!');
        printf(":{");
        put_ref(r.spec);
        printf(" D%d", (int)r.p.branch); /* the branch comes from the file's tag */
        put_str(r.p.branch == features_binary_staledep_PayloadBranch_text ? r.p.as.text : r.p.as.sound);
        printf(" } ");
    }
    puts("]");
}

/* ---- lookups ---- */

/* A row handle is an opaque 4-byte struct (CS-06): two name the same row when their bytes do. */
#define SAME_ROW(a, b) (memcmp(&(a), &(b), sizeof(a)) == 0)

/* Find(key) is At(i) for every row of a keyed list, and a key no row has is a miss. */
#define CHECK_LIST_KEYS(List, Row, View, field, v, miss)                                                        \
    do {                                                                                                    \
        uint32_t i, found = 0u;                                                                             \
        features_binary_##Row absent;                                                                       \
        for (i = 0u; i < features_binary_##List##_Len(v); ++i) {                                             \
            features_binary_##Row at = features_binary_##List##_At(v, i), by_key;                            \
            features_binary_##View view;                                                                    \
            features_binary_##List##_Read(v, at, &view);                                                    \
            if (features_binary_##List##_Find(v, view.field, &by_key) && SAME_ROW(by_key, at)) ++found;     \
        }                                                                                                   \
        expect(found == features_binary_##List##_Len(v), #List ": Find gives the row At gives");            \
        expect(!features_binary_##List##_Find(v, miss, &absent), #List ": a key no row has is a miss");     \
        printf(#List ": Find is At for %" PRIu32 " of %" PRIu32 " keys\n", found,                          \
               features_binary_##List##_Len(v));                                                            \
    } while (0)

/* The same for a table, whose key is its own column. */
#define CHECK_TABLE_KEYS(Prefix, Table, v)                                                                  \
    do {                                                                                                    \
        uint32_t i, found = 0u;                                                                             \
        Prefix##_##Table##Row absent;                                                                       \
        for (i = 0u; i < Prefix##_##Table##_Len(v); ++i) {                                                  \
            Prefix##_##Table##Row at = Prefix##_##Table##_At(v, i), by_key;                                 \
            if (Prefix##_##Table##_Find(v, Prefix##_##Table##_Key(v, at), &by_key) && SAME_ROW(by_key, at)) \
                ++found;                                                                                    \
        }                                                                                                   \
        expect(found == Prefix##_##Table##_Len(v), #Table ": Find gives the row At gives");                 \
        expect(!Prefix##_##Table##_Find(v, canon_str_of("no such key"), &absent), #Table ": a miss");       \
        printf(#Table ": Find is At for %" PRIu32 " of %" PRIu32 " keys\n", found, Prefix##_##Table##_Len(v)); \
    } while (0)

/* Badges is a coded table, baked into the program: Get turns an id into a row and Key turns a row back into the id's
 * key. Every ref of an item into it is followed. */
static void check_badges(const features_binary_Items *items) {
    const features_binary_ids_Badges *badges = features_binary_ids_GetBadges();
    uint32_t i, both = 0u;

    for (i = 0u; i < features_binary_ids_Badges_Len(badges); ++i) {
        features_binary_ids_BadgesRow at = features_binary_ids_Badges_At(badges, i);
        features_binary_ids_BadgeId id = features_binary_ids_Badges_GetId(badges, at);
        features_binary_ids_BadgesRow by_id = features_binary_ids_Badges_Get(badges, id), by_key;
        canon_str key = features_binary_ids_Badges_Key(badges, at);
        if (SAME_ROW(by_id, at) && features_binary_ids_Badges_Find(badges, key, &by_key) && SAME_ROW(by_key, at) &&
            canon_str_eq(features_binary_ids_BadgeId_ToWire(id), key)) {
            ++both;
        }
    }
    expect(both == features_binary_ids_Badges_Len(badges), "Badges: Get and Key agree both ways");
    printf("Badges: Get and Key agree for %" PRIu32 " of %" PRIu32 " ids\n", both,
           features_binary_ids_Badges_Len(badges));

    for (i = 0u; i < features_binary_Items_Len(items); ++i) {
        features_binary_ItemView it;
        canon_str key, label;
        features_binary_Items_Read(items, features_binary_Items_At(items, i), &it);
        key = features_binary_Items_Key(items, features_binary_Items_At(items, i));
        label = features_binary_ids_Badges_GetLabel(badges, features_binary_ids_Badges_Get(badges, it.badge));
        printf("%.*s wears the badge %.*s\n", (int)key.len, key.ptr, (int)label.len, label.ptr);
    }
}

/* A ref is a key; the program resolves it with the target's Find (CBS-07, CBS-08). Open checked that each ref into a
 * value's own keys names one, but a ref into another file (stage, into levels) may name no row. */
static void check_refs(const features_binary_Items *items, const features_binary_Levels *levels) {
    uint32_t i;
    for (i = 0u; i < features_binary_Items_Len(items); ++i) {
        features_binary_ItemView it;
        canon_str key = features_binary_Items_Key(items, features_binary_Items_At(items, i)), next;
        int64_t stage;
        features_binary_Items_Read(items, features_binary_Items_At(items, i), &it);
        if (features_binary_ItemView_GetNext(&it, &next)) {
            features_binary_ItemsRow row;
            features_binary_ItemView target;
            if (expect(features_binary_Items_Find(items, next, &row), "next names an item")) {
                features_binary_Items_Read(items, row, &target);
                printf("%.*s is followed by %.*s\n", (int)key.len, key.ptr, (int)target.title.len, target.title.ptr);
            }
        }
        if (features_binary_ItemView_GetStage(&it, &stage)) {
            features_binary_LevelsRow row;
            features_binary_LevelView level;
            if (expect(features_binary_Levels_Find(levels, stage, &row), "stage names a level")) {
                features_binary_Levels_Read(levels, row, &level);
                printf("%.*s is at stage %.*s\n", (int)key.len, key.ptr, (int)level.name.len, level.name.ptr);
            }
        }
    }
}

/* A map is searched by its key: true and the pair's index, or false and the number of pairs. */
static void check_maps(const features_binary_Items *v) {
    features_binary_ItemsRow row;
    features_binary_ItemView it;
    uint32_t at = 0u;

    if (!expect(features_binary_Items_Find(v, canon_str_of("sword"), &row), "sword is in items")) return;
    features_binary_Items_Read(v, row, &it);

    /* A miss leaves the index at the number of pairs, where ValueAt would trap: a value is read after a hit alone. */
    if (expect(features_binary_Items_ByName_Find(v, it.byName, canon_str_of("y"), &at), "byName has y")) {
        printf("byName[y] is pair %" PRIu32 ", value %" PRId64 "\n", at,
               features_binary_Items_ByName_ValueAt(v, it.byName, at));
    }
    expect(!features_binary_Items_ByName_Find(v, it.byName, canon_str_of("z"), &at) &&
               at == features_binary_Items_ByName_Len(v, it.byName),
           "byName has no z");

    if (expect(features_binary_Items_ByDelta_Find(v, it.byDelta, -2, &at), "byDelta has -2")) {
        printf("byDelta[-2] is pair %" PRIu32 "\n", at);
    }
    expect(!features_binary_Items_ByDelta_Find(v, it.byDelta, 0, &at), "byDelta has no 0");

    if (expect(features_binary_Items_ByRarity_Find(v, it.byRarity, features_binary_Rarity_epic, &at),
               "byRarity has epic")) {
        printf("byRarity[epic] is pair %" PRIu32 ", value %" PRId64 "\n", at,
               features_binary_Items_ByRarity_ValueAt(v, it.byRarity, at));
    }
    expect(!features_binary_Items_ByRarity_Find(v, it.byRarity, features_binary_Rarity_rare, &at), "byRarity has no rare");

    if (expect(features_binary_Items_ByItem_Find(v, it.byItem, canon_str_of("shield"), &at), "byItem has shield")) {
        printf("byItem[shield] is pair %" PRIu32 ", value %" PRId64 "\n", at,
               features_binary_Items_ByItem_ValueAt(v, it.byItem, at));
    }
    expect(!features_binary_Items_ByItem_Find(v, it.byItem, canon_str_of("potion"), &at), "byItem has no potion");
}

/* ---- refusals ---- */

/* The refusal as text, the label being the caller's name of the bytes (CBR-09). */
static void print_refusal(const canon_bin_error *err, const char *label) {
    char text[TEXT_BYTES];
    size_t full = canon_bin_render(err, label, text, sizeof text);
    expect(full < sizeof text, "the refusal's text fits");
    printf("refused: %s\n", text);
}

/* A changed byte and a file of another shape are refused whole: the container is left empty, never partly filled. */
static void check_refusals(uint32_t *scratch) {
    features_binary_Items items;
    features_binary_Levels levels;
    canon_bin_error err;
    const uint8_t *bytes;
    size_t len = 0u;

    bytes = load("damaged", &len);
    expect(bytes != NULL, "damaged.cbin loads");
    if (expect(!features_binary_Items_Open(&items, bytes, len, scratch, SCRATCH_WORDS * sizeof *scratch, &err),
               "a file with a changed byte is refused")) {
        expect(err.code == CANON_BIN_CHUNK_CHECKSUM && features_binary_Items_Len(&items) == 0u,
               "the refusal is a chunk checksum, and the container is empty");
        print_refusal(&err, "items.cbin"); /* err is set by a refusal alone */
    }

    bytes = load("stale", &len);
    expect(bytes != NULL, "stale.cbin loads");
    if (expect(!features_binary_Levels_Open(&levels, bytes, len, &err), "a file of another shape is refused")) {
        expect(err.code == CANON_BIN_SCHEMA && features_binary_Levels_Len(&levels) == 0u,
               "the refusal is the schema, and the container is empty");
        print_refusal(&err, "levels.cbin");
    }
}

/* ---- the program ---- */

/* A value that cannot be opened ends the program. A file load() cannot give is NULL with length 0, which Open refuses
 * as too short (CBR-01), so no case of its own is needed. */
#define OPEN(Type, v, name)                                                                                 \
    do {                                                                                                    \
        size_t len = 0u;                                                                                    \
        const uint8_t *bytes = load(name, &len);                                                            \
        canon_bin_error err;                                                                                \
        if (!Type##_Open(v, bytes, len, &err)) {                                                            \
            print_refusal(&err, name ".cbin");                                                              \
            return 1;                                                                                       \
        }                                                                                                   \
    } while (0)

/* A value whose maps or keys need room to be checked takes a scratch: ScratchSize says how many bytes, and Open with
 * four fewer refuses (CBR-08). The buffer is the program's, and free again once Open returns. */
#define OPEN_WITH_SCRATCH(Value, v, name, scratch)                                                          \
    do {                                                                                                    \
        size_t len = 0u, need = 0u;                                                                         \
        const uint8_t *bytes = load(name, &len);                                                            \
        canon_bin_error err;                                                                                \
        if (!features_binary_##Value##_ScratchSize(bytes, len, &need, &err)) {                              \
            print_refusal(&err, name ".cbin");                                                              \
            return 1;                                                                                       \
        }                                                                                                   \
        /* Open writes as many bytes as it is told it has: a need the array cannot hold ends here. */      \
        if (!expect(need > 0u && need <= SCRATCH_WORDS * sizeof *(scratch), name ": the scratch fits")) {   \
            return 1;                                                                                       \
        }                                                                                                   \
        expect(!features_binary_##Value##_Open(v, bytes, len, scratch, need - sizeof *(scratch), &err) &&   \
                   err.code == CANON_BIN_SCRATCH,                                                           \
               name ": four bytes fewer are refused");                                                      \
        if (!features_binary_##Value##_Open(v, bytes, len, scratch, need, &err)) {                          \
            print_refusal(&err, name ".cbin");                                                              \
            return 1;                                                                                       \
        }                                                                                                   \
        printf(name ": opens with %zu bytes of scratch\n", need);                                          \
    } while (0)

int main(void) {
    static uint32_t scratch[SCRATCH_WORDS];
    features_binary_Big big;
    features_binary_Capped capped;
    features_binary_Levels levels;
    features_binary_Items items;
    features_binary_Scalars scalars;
    features_binary_Tree tree;
    features_binary_staledep_Specs specs;
    features_binary_staledep_Rows rows;
    features_binary_NodeView root;

    printf("== checks\n");
    OPEN(features_binary_Big, &big, "big");
    OPEN(features_binary_Capped, &capped, "capped");
    OPEN(features_binary_Levels, &levels, "levels");
    OPEN_WITH_SCRATCH(Items, &items, "items", scratch);
    OPEN(features_binary_Scalars, &scalars, "scalars");
    OPEN_WITH_SCRATCH(Tree, &tree, "tree", scratch);
    OPEN(features_binary_staledep_Specs, &specs, "specs");
    OPEN(features_binary_staledep_Rows, &rows, "rows");

    CHECK_LIST_KEYS(Big, BigRow, RowView, n, &big, 1000000);
    CHECK_LIST_KEYS(Capped, CappedRow, CapView, k, &capped, 0);
    CHECK_LIST_KEYS(Levels, LevelsRow, LevelView, n, &levels, 1);
    CHECK_TABLE_KEYS(features_binary, Items, &items);
    CHECK_TABLE_KEYS(features_binary_staledep, Specs, &specs);
    CHECK_TABLE_KEYS(features_binary_staledep, Rows, &rows);
    check_badges(&items);
    check_refs(&items, &levels);
    check_maps(&items);
    check_refusals(scratch);

    printf("== features.binary.big\n");
    print_big(&big);
    printf("== features.binary.capped\n");
    print_capped(&capped);
    printf("== features.binary.levels\n");
    print_levels(&levels);
    printf("== features.binary.items\n");
    print_items(&items);
    printf("== features.binary.scalars\n");
    print_scalars(&scalars);
    printf("== features.binary.tree\n");
    features_binary_Tree_Read(&tree, &root);
    print_node(&tree, &root);
    putchar('\n');
    printf("== features.binary.staledep.specs\n");
    print_specs(&specs);
    printf("== features.binary.staledep.rows\n");
    print_rows(&rows);
    return failures == 0 ? 0 : 1;
}
