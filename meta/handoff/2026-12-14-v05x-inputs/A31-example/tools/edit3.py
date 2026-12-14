import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""- `canon_c.h`: a stub of 0.5.2's runtime header with CS-32's types (`canon_str {ptr; size_t len}`, `canon_list`,
  `canon_map`, `canon_cursor`) and `CANON_C_TRAP()`;""",
"""- `canon_c.h`: a stub of 0.5.2's runtime header with CS-32's types (`canon_str {ptr; size_t len}`, `canon_list`,
  `canon_map`, `canon_rec`, `canon_cursor`) and `CANON_C_TRAP()`;""")
r("""- `shop.gen.h`: the header a `data` emit would write for a package `shop` holding `potions: table Potion` with
  `name: String`, `tags: [String]`, `kind: Kind` and `price: Int32?`: the enum `shop_Kind`; the row handle
  `shop_PotionRow {uint32_t i_;}`; the view `shop_PotionView` (`name`, `tags` as a `canon_list`, `kind`, `price_`,
  `has_[1]`) and the inline `bool shop_PotionView_GetPrice(const shop_PotionView *, int32_t *)`; the container
  `shop_Potions` (a table with `String` keys: one pointer and seven offsets, CBR-03); `shop_Potions_Open`, `_Len`, `_At`,
  `_Find`, `_Key`, `_Retired`, `_FindByCode`, `_Read`, and at the position `Potions_Tags` `_Len`, `_At` (returning a
  `canon_str`), `_Begin` and `_Next` over a `canon_cursor`, each taking `const shop_Potions *` first;""",
"""- `shop.gen.h` (guard `CANON_C_GEN_shop_H`, CN-08): the header a `data` emit would write for a package `shop` holding
  `potions: table Potion` with `name: String`, `tags: [String]`, `base: Potion?` (a recursive optional) , `kind: Kind`
  and `price: Int32?`: the enum `shop_Kind`; the root position's row type `shop_PotionsRow {uint32_t i_;}` (CS-06, per
  position); the view `shop_PotionView` (`name`, `tags` as a `canon_list`, `base_` as a `canon_rec`, `kind`, `price_`,
  `has_[1]`) with the inline `bool shop_PotionView_GetPrice(const shop_PotionView *, int32_t *)` and `bool
  shop_PotionView_GetBase(const shop_PotionView *, canon_rec *)`; the container `shop_Potions` (a table with `String`
  keys: one pointer and seven offsets, CBR-03); `shop_Potions_Open`, `_Len`, `_At`, `_Find`, `_Key`, `_Retired`,
  `_FindByCode`, `_Read(v, shop_PotionsRow, …)`, `_ReadRec(v, canon_rec, …)` (`Potions` is `Potion`'s home position,
  CL-02), and at the position `Potions_Tags` `_Len`, `_At` (returning a `canon_str`), `_Begin` and `_Next` over a
  `canon_cursor`, each taking `const shop_Potions *` first;""")
r("""- `sz.c`: a negative-array-size assertion that `sizeof(shop_Potions)`, `sizeof(canon_list)` and `sizeof(canon_cursor)`
  are 40, 16 and 32 B on LP64 and 32, 12 and 20 B on ILP32; `shapes.c` asserts CBR-03's five context shapes on both;""",
"""- `sz.c`: a negative-array-size assertion that `sizeof(shop_Potions)`, `sizeof(canon_list)`, `sizeof(canon_cursor)` and
  `sizeof(canon_rec)` are 40, 16, 32 and 16 B on LP64 and 32, 12, 20 and 8 B on ILP32; `shapes.c` asserts CBR-03's five
  context shapes on both; `wrongpos.c` passes a row of another position to `shop_Potions_Read` and must not compile;""")
r("""shop_PotionRow row;
if (shop_Potions_Find(&potions, key, &row)) {
    shop_PotionView p; int32_t price; canon_str tag; canon_cursor it;
    shop_Potions_Read(&potions, row, &p);                      /* cannot fail; shared with baked mode */
    if (shop_PotionView_GetPrice(&p, &price)) { /* present */ }""",
"""shop_PotionsRow row;
if (shop_Potions_Find(&potions, key, &row)) {
    shop_PotionView p; int32_t price; canon_str tag; canon_cursor it; canon_rec base;
    shop_Potions_Read(&potions, row, &p);                      /* cannot fail; shared with baked mode */
    if (shop_PotionView_GetPrice(&p, &price)) { /* present */ }
    if (shop_PotionView_GetBase(&p, &base)) {                  /* a recursive record: a handle, never by value */
        shop_PotionView b;
        shop_Potions_ReadRec(&potions, base, &b);
    }""")
r("""-Werror -pedantic` compiles `stub.c` and `sz.c` (the ILP32 sizes hold); `nm -u` of `stub.o` at gcc `-O2` is empty
(CBR-13's check, on a stub).""",
"""-Werror -pedantic` compiles `stub.c` and `sz.c` (the ILP32 sizes hold); gcc refuses `wrongpos.c` (a row of another
position is an incompatible type, CS-06); `nm -u` of `stub.o` at gcc `-O2` and `-Os` is empty (CBR-13's check, on a
stub).""")
r("""value's validator and `Read` are dropped. `bench-c-mem` records these figures on the bench table (§5.5).""",
"""value's validator and `Read` are dropped. `bench-c-mem` records these figures on the bench table (§5.5).

**Stack on small targets (the embedded rows).** `Open` of a value that is not recursive uses its type's measured figure
(CBR-07; P5's `Item`: 2.4 KB at gcc `-O2` before the two reductions, below 1 KB the target). An accessor of a recursive
position (CBR-07: `Read`, `ReadRec`, `ReadAt` or `Next` over a recursive collection, and `ScratchSize`) adds a fixed
explicit stack of 512 levels, about 4,096 B, the same for every file; no other accessor carries it, and a value with no
recursive type never pays it. A target that cannot spare 4 KB of stack for such a value emits it `baked`. The trigger to
revisit the figure is §11's.""")
# §5.1 held set
r("""  (adjudication R23 of ADR-0028; BINARY.md §6.3). `HeldOf` adds each `load.defines` table for Go and C++ only
  (`run.go:116`, `e.Target == ir.TargetGo || e.Target == ir.TargetCpp`); whether C joins follows ADR-0030 (rulings F6;
  "Open for the orchestrator" item 2). BIN-HELDCHAIN's rule (689) applies as landed (§0 item 2).""",
"""  (adjudication R23 of ADR-0028; BINARY.md §6.3). `HeldOf` adds each `load.defines` table for Go and C++ only today
  (`run.go:116`, `e.Target == ir.TargetGo || e.Target == ir.TargetCpp`); C joins that predicate, since a C `data` emit
  carries the define tables its refs use and its view holds their values (CBS-07, ADR-0030 CS-20). BIN-HELDCHAIN's rule
  (689) applies as landed (§0 item 2).""")
r("""- **§6.3, the ref bullet.** "(every Go and C++ reader; no TypeScript one)" follows ADR-0030 for C ("Open for the
  orchestrator" item 2): if 0.5.2's C emits carry define values, it reads "(every Go and C++ reader, and a C reader,
  CODEGEN.md §5.8; no TypeScript one)"; else it is unchanged.""",
"""- **§6.3, the ref bullet. Replace** "(every Go and C++ reader; no TypeScript one)" with "(every Go, C++ and C reader;
  no TypeScript one)": a C `data` emit carries the define values its view holds (CODEGEN.md §5.8, §8a; CBS-07).""")
r("""  and, only if the orchestrator rules D7 as "Open for the orchestrator" item 3 recommends, D7's clause after "accepts""",
"""  and, only if the orchestrator rules D7 as "Open for the orchestrator" item 1 recommends, D7's clause after "accepts""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
