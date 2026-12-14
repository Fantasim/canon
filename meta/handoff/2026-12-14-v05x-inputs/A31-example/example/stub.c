/* A stub standing in for shop.gen.c and canon_c_bin.c: syntax and linkage only, no reading. */
#include "shop.gen.h"
size_t canon_bin_render(const canon_bin_error *e, const char *file, char *buf, size_t cap) {
    (void)e; (void)file;
    if (cap > 0) buf[0] = '\0';
    return 0;
}
bool shop_d_Potions_Open_Laaaaaaaaaaaaaaaa(shop_Potions *v, const uint8_t *bytes, size_t len, canon_bin_error *err) {
    (void)bytes; (void)len;
    /* the empty container, member by member (CBR-13: no whole-struct assignment or zeroing) */
    v->b_ = 0; v->head_ = 0; v->rows_ = 0; v->dir_ = 0; v->key_ends_ = 0; v->key_bytes_ = 0; v->order_ = 0; v->retired_ = 0;
    err->code = CANON_BIN_NOT_DATA; err->offset = 0; err->value = 0; err->nargs = 0; err->tmpl = 0;
    return false;
}
bool shop_Potions_Find(const shop_Potions *v, canon_str key, shop_PotionsRow *out) { (void)v; (void)key; out->i_ = 0; return false; }
canon_str shop_Potions_Key(const shop_Potions *v, shop_PotionsRow row) {
    canon_str s;
    if (row.i_ >= v->rows_) CANON_C_TRAP();
    s.ptr = ""; s.len = 0;
    return s;
}
bool shop_Potions_Retired(const shop_Potions *v, shop_PotionsRow row) { if (row.i_ >= v->rows_) CANON_C_TRAP(); return false; }
void shop_d_Potions_Read_Laaaaaaaaaaaaaaaa(const shop_Potions *v, shop_PotionsRow row, shop_PotionView *out) {
    if (row.i_ >= v->rows_) CANON_C_TRAP();
    out->name.ptr = (const char *)v->b_; out->name.len = 0;   /* an absent or empty string: {v->b_, 0} (rulings L6) */
    out->tags.p_ = v->b_; out->tags.at_ = 0; out->tags.n_ = 0;
    out->base_.p_ = 0; out->base_.at_ = 0;
    out->kind = shop_Kind_heal; out->price_ = 0; out->has_[0] = 0;
}
/* A recursive step's fixed explicit stack (CBR-07: 512 levels of Lv = 8 bytes): a local array, which the stack
 * protector instruments when the toolchain enables it (rulings N2). */
static uint32_t walk(const unsigned char *p, uint32_t len) {
    uint32_t stack_[2u * 512u];
    uint32_t depth = 0, i;
    for (i = 0; i < len && depth < 512u; ++i) {
        stack_[2u * depth] = p[i];
        stack_[2u * depth + 1u] = i;
        ++depth;
    }
    return depth == 0 ? 0 : stack_[2u * (depth - 1u)] + stack_[2u * (depth - 1u) + 1u];
}
void shop_Potions_ReadRec(const shop_Potions *v, canon_rec h, shop_PotionView *out) {
    if (h.p_ == 0) CANON_C_TRAP();   /* the real check: p_ and p_ + at_ inside the container's file (CBR-04) */
    out->price_ = (int32_t)walk(h.p_, h.at_);
    out->name.ptr = (const char *)v->b_; out->name.len = 0;
}
uint32_t shop_Potions_Tags_Len(const shop_Potions *v, canon_list l) { (void)v; return l.n_; }
canon_str shop_Potions_Tags_At(const shop_Potions *v, canon_list l, uint32_t i) {
    canon_str s;
    (void)v;
    if (i >= l.n_) CANON_C_TRAP();
    s.ptr = ""; s.len = 0;
    return s;
}
void shop_Potions_Tags_Begin(const shop_Potions *v, canon_list l, canon_cursor *c) {
    (void)v; c->p_ = l.p_; c->q_ = 0; c->at_ = 0; c->i_ = 0; c->n_ = l.n_;
}
bool shop_Potions_Tags_Next(const shop_Potions *v, canon_cursor *c, canon_str *out) {
    (void)v;
    if (c->i_ == c->n_) return false;
    ++c->i_; out->ptr = ""; out->len = 0;
    return true;
}
shop_ElixirsRow shop_Elixirs_At(const shop_Elixirs *v, uint32_t i) {
    shop_ElixirsRow r;
    if (i >= v->rows_) CANON_C_TRAP();
    r.i_ = i;
    return r;
}
void shop_Elixirs_Read(const shop_Elixirs *v, shop_ElixirsRow row, shop_PotionView *out) {
    if (row.i_ >= v->rows_) CANON_C_TRAP();
    (void)out;
}
void shop_Elixirs_ReadRec(const shop_Elixirs *v, canon_rec h, shop_PotionView *out) {
    if (h.p_ == 0) CANON_C_TRAP();
    out->price_ = (int32_t)walk(h.p_, h.at_);
    out->name.ptr = (const char *)v->b_; out->name.len = 0;
}
