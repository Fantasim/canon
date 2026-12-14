#!/bin/bash
# S1: are unreferenced type stamp objects dropped by --gc-sections under -fdata-sections?
cd "$(dirname "$0")"
mkdir -p gcs
for f in shop/shop.gen.c zoo/zoo.gen.c; do nice -n 19 gcc -std=c99 -O2 -fdata-sections -ffunction-sections -c $f -o gcs/$(basename $f .c).o || exit 1; done
total=$(nm gcs/shop.gen.o gcs/zoo.gen.o | grep -c ' R [a-z]*_d_[A-Za-z]*_L[0-9a-f]\{16\}$')
echo "type and value stamp objects defined in the two data objects: $total"
for prog in use_shop enumonly favonly; do
  nice -n 19 gcc -std=c99 -O2 -c $prog.c -o gcs/$prog.o || exit 1
  nice -n 19 gcc -Wl,--gc-sections gcs/$prog.o gcs/shop.gen.o gcs/zoo.gen.o -o gcs/$prog || exit 1
  kept=$(nm gcs/$prog | grep ' [Rr] [a-z]*_d_[A-Za-z]*_L[0-9a-f]\{16\}$' | awk '{print $3}' | tr '\n' ' ')
  echo "$prog linked with --gc-sections keeps these stamp objects: [$kept]"
done
nice -n 19 gcc gcs/enumonly.o gcs/shop.gen.o gcs/zoo.gen.o -o gcs/enumonly.nogc && echo "enumonly without --gc-sections keeps $(nm gcs/enumonly.nogc | grep -c ' [Rr] [a-z]*_d_[A-Za-z]*_L[0-9a-f]\{16\}$') stamp objects"
