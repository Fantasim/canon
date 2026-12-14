#!/bin/bash
# O1 proof: zoo (the owner) is rebuilt with its MonsterId entries reordered, so MonsterId's type block and stamp
# change; shop's header and object stay old. A consumer compiled against zoo's new header and shop's old header
# must fail to link: the old shop header reads zoo's old type stamp object.
cd "$(dirname "$0")"
rm -rf o1 && mkdir -p o1/zoo o1/shop
cp zoo/canon_c.h o1/zoo/ && cp shop/canon_c.h shop/shop.gen.h o1/shop/ && cp use_shop.c o1/
sed -e 's/zoo_MonsterId_wolf = 0,/zoo_MonsterId_wolf = 1,/' -e 's/zoo_MonsterId_bear = 1/zoo_MonsterId_bear = 0/' \
    -e 's/La89ed86f4427a725/La89ed86f4427a7ff/g' zoo/zoo.gen.h > o1/zoo/zoo.gen.h
sed -e 's/La89ed86f4427a725/La89ed86f4427a7ff/g' zoo/zoo.gen.c > o1/zoo/zoo.gen.c
nice -n 19 gcc -std=c99 -O2 -c o1/zoo/zoo.gen.c -o o1/zoo.new.o || exit 1
nice -n 19 gcc -std=c99 -O2 -c o1/use_shop.c -o o1/use.o || exit 1
n=$(nice -n 19 gcc o1/use.o o1/zoo.new.o bin/shop.gen.gcc.c99.o -o o1/use 2>&1 | grep -c 'undefined reference')
echo "(o1) consumer against zoo's new header and shop's old header, linked with zoo's rebuilt object and shop's old object: $n undefined references"
nice -n 19 gcc o1/use.o o1/zoo.new.o bin/shop.gen.gcc.c99.o -o o1/use 2>&1 | grep -o "undefined reference to \`[a-zA-Z0-9_]*'" | sort -u
nice -n 19 gcc bin/use_shop.gcc.c99.o bin/zoo.gen.gcc.c99.o bin/shop.gen.gcc.c99.o -o o1/control && echo "(o1) control: the old consumer with both old objects links"
# S2: a container-less accessor of shop returning a zoo type (a precomputed result): its header wrapper reads zoo's type stamp.
cp favonly.c o1/
nice -n 19 gcc -std=c99 -O2 -c o1/favonly.c -o o1/fav.o || exit 1
k=$(nice -n 19 gcc o1/fav.o o1/zoo.new.o bin/shop.gen.gcc.c99.o -o o1/fav 2>&1 | grep -c 'undefined reference')
echo "(o1) favonly.c (calls only shop_Favourite) against zoo's new header and shop's old header, linked with zoo's rebuilt object and shop's old object: $k undefined references"
nice -n 19 gcc o1/fav.o o1/zoo.new.o bin/shop.gen.gcc.c99.o -o o1/fav 2>&1 | grep -o "undefined reference to \`[a-zA-Z0-9_]*'" | sort -u
nice -n 19 gcc -std=c99 -O2 -c favonly.c -o o1/fav.old.o && nice -n 19 gcc o1/fav.old.o bin/zoo.gen.gcc.c99.o bin/shop.gen.gcc.c99.o -o o1/favctl && echo "(o1) control: favonly.c with both old objects links and prints $(./o1/favctl)"
