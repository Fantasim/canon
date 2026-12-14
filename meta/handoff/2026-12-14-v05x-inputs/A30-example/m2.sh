#!/bin/bash
# M2 proofs: a reordered enum and reordered table entries change the stamps of the types and of every block that
# names them; a consumer compiled against the old header, linked with the rebuilt .gen.c, must fail to link.
cd "$(dirname "$0")"
rm -rf m2 && mkdir -p m2/a/shop m2/b/shop m2/a/zoo m2/b/zoo
for d in a b; do cp shop/canon_c.h shop/shop.gen.c shop/shop.gen.h m2/$d/shop/; cp zoo/canon_c.h zoo/zoo.gen.h m2/$d/zoo/; done
# (a) Rarity: fine and rare swap positions. New stamps for Rarity's block and for every block naming Rarity (items, priceOf).
sed -i -e 's/shop_Rarity_fine = 1,/shop_Rarity_fine = 2,/' -e 's/shop_Rarity_rare = 2/shop_Rarity_rare = 1/' \
    -e 's/L71a0b2c3d4e5f607/L71a0b2c3d4e5f6ff/g' -e 's/L03513a92ba55efb0/L03513a92ba55efff/g' -e 's/Ld2ec4946f493e259/Ld2ec4946f493e2ff/g' \
    m2/a/shop/shop.gen.h m2/a/shop/shop.gen.c
# (b) items: sword and shield swap entry positions. New stamps for ItemId's block and every block naming ItemId (items, shop).
sed -i -e 's/L75e12a753b204407/L75e12a753b2044ff/g' -e 's/L03513a92ba55efb0/L03513a92ba55efff/g' -e 's/Lbbe6d5d06c7273e4/Lbbe6d5d06c7273ff/g' \
    m2/b/shop/shop.gen.h m2/b/shop/shop.gen.c
for d in a b; do
  cp use_shop.c m2/$d/; nice -n 19 gcc -std=c99 -O2 -c m2/$d/shop/shop.gen.c -o m2/$d/shop.new.o || exit 1
  nice -n 19 gcc -std=c99 -O2 -c m2/$d/use_shop.c -o m2/$d/use.new.o || exit 1
  nice -n 19 gcc m2/$d/use.new.o bin/zoo.gen.gcc.c99.o m2/$d/shop.new.o -o m2/$d/use.new && echo "($d) the new header with the new object links (control)"
  n=$(nice -n 19 gcc bin/use_shop.gcc.c99.o bin/zoo.gen.gcc.c99.o m2/$d/shop.new.o -o m2/$d/stale 2>&1 | grep -c 'undefined reference')
  echo "($d) use_shop.c compiled against the old header, linked with the rebuilt .gen.c: $n undefined references"
  nice -n 19 gcc -std=c99 -O2 -c enumonly.c -o m2/$d/enumonly.o
  m=$(nice -n 19 gcc m2/$d/enumonly.o m2/$d/shop.new.o -o m2/$d/enumonly 2>&1 | grep -c 'undefined reference')
  echo "($d) enumonly.c (names only shop_Rarity) against the old header, linked with the rebuilt .gen.c: $m undefined references (expected: 1 in (a), Rarity reordered; 0 in (b), Rarity unchanged)"
done
