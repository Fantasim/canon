#!/bin/bash
# ADR-0030 worked example (round 2): compile matrix and checks. Every compile under nice -n 19, one at a time.
cd "$(dirname "$0")"
W="-Wall -Wextra -Werror -pedantic"
X="-Wconversion -Wshadow -Wstrict-prototypes -Wmissing-prototypes -Wcast-qual -Wundef -Wsign-conversion -Wdouble-promotion -Wvla"
fail=0
run() { printf '%-112s ' "$*"; if out=$(nice -n 19 "$@" 2>&1); then echo OK; else echo FAIL; echo "$out" | head -12; fail=1; fi; }
mustfail() { printf 'must fail: %-101s ' "$*"; if out=$(nice -n 19 "$@" 2>&1); then echo "COMPILED (FAIL)"; fail=1; else echo "refused OK ($(echo "$out" | grep -c -i error) error lines)"; fi; }
mkdir -p bin
cmp canon_c.h shop/canon_c.h && cmp canon_c.h zoo/canon_c.h && echo "runtime copies identical"
for cc in gcc clang; do
  for std in c99 c11 c17 c2x; do
    for f in zoo/zoo.gen.c shop/shop.gen.c big/big.gen.c use_shop.c; do
      run $cc -std=$std $W -O2 -c $f -o bin/$(basename $f .c).$cc.$std.o
    done
  done
  for f in shop/shop.gen.c zoo/zoo.gen.c big/big.gen.c; do run $cc -std=c99 $W $X -O2 -c $f -o /dev/null; done
  run $cc -std=c99 $W -DCANON_C_PORTABLE_BITS -O0 zoo/zoo.gen.c shop/shop.gen.c use_shop.c -o bin/use_shop.$cc.portable
  run $cc -std=c99 $W -ffreestanding -O2 -c shop/shop.gen.c -o bin/shop.$cc.free.O2.o
  run $cc -std=c99 $W -ffreestanding -Os -c shop/shop.gen.c -o bin/shop.$cc.free.Os.o
  for f in zoo/zoo.gen.c big/big.gen.c; do for o in O2 Os; do run $cc -std=c99 $W -ffreestanding -$o -c $f -o bin/$(basename $f .c).$cc.free.$o.o; done; done
  run $cc -std=c99 bin/zoo.gen.$cc.c99.o bin/shop.gen.$cc.c99.o bin/use_shop.$cc.c99.o -o bin/use_shop.$cc
  run $cc -std=c99 -fsanitize=address,undefined -fno-sanitize-recover=all -O1 zoo/zoo.gen.c shop/shop.gen.c use_shop.c -o bin/use_shop.$cc.san
  mustfail $cc -std=c99 $W -c wrongpos.c -o /dev/null
done
run clang --target=thumbv7em-none-eabi -mcpu=cortex-m4 -std=c99 $W -ffreestanding -Os -c shop/shop.gen.c -o bin/shop.m4.o
run clang --target=powerpc-linux-gnu -std=c99 $W -ffreestanding -DCANON_C_PORTABLE_BITS -O2 -c shop/shop.gen.c -o bin/shop.ppc.o
for cxx in g++ clang++; do
  for std in c++17 c++20; do
    run $cxx -std=$std -Wall -Wextra -Werror -pedantic -Wconversion -Wshadow -O2 -c use_shop.cpp -o bin/usecpp.$cxx.$std.o
  done
  run $cxx -std=c++17 -O2 bin/usecpp.$cxx.c++17.o bin/zoo.gen.gcc.c99.o bin/shop.gen.gcc.c99.o -o bin/use_shop_cpp.$cxx
  mustfail $cxx -std=c++17 -DWRONGPOS -c use_shop.cpp -o /dev/null
  mustfail $cxx -std=c++17 -DMIX -c use_shop.cpp -o /dev/null
done
for b in use_shop.gcc use_shop.clang use_shop.gcc.san use_shop.clang.san use_shop.gcc.portable use_shop.clang.portable; do ./bin/$b > bin/out.$b.txt; done
ok=1; for b in use_shop.clang use_shop.gcc.san use_shop.clang.san use_shop.gcc.portable use_shop.clang.portable; do cmp -s bin/out.use_shop.gcc.txt bin/out.$b.txt || { echo "output of $b differs"; ok=0; fail=1; }; done
[ $ok = 1 ] && echo "gcc, clang, sanitized and portable-bits outputs equal"
cmp bin/out.use_shop.gcc.txt use_shop.expected && echo "output equals use_shop.expected"
./bin/use_shop_cpp.g++; ./bin/use_shop_cpp.clang++
printf 'undefined symbols (nm -u), freestanding shop.gen.c: '
for o in bin/shop.gcc.free.O2.o bin/shop.gcc.free.Os.o bin/shop.clang.free.O2.o bin/shop.clang.free.Os.o bin/shop.m4.o bin/*.gen.*.free.O?.o; do printf '%s=[%s] ' $(basename $o) "$(nm -u $o | awk '{print $2}' | tr '\n' ' ')"; done; echo
printf 'undefined symbols (nm -u), hosted -O2: '; for o in bin/shop.gen.gcc.c99.o bin/shop.gen.clang.c99.o bin/zoo.gen.gcc.c99.o; do printf '%s=[%s] ' $(basename $o) "$(nm -u $o | awk '{print $2}' | tr '\n' ' ')"; done; echo
printf 'undefined symbols (nm -u), hosted -O2 -fno-stack-protector (the reference flags): '
for cc in gcc clang; do for f in shop/shop.gen.c zoo/zoo.gen.c big/big.gen.c; do nice -n 19 $cc -std=c99 -O2 -fno-stack-protector -c $f -o bin/nsp.o; printf '%s/%s=[%s] ' $cc $(basename $f) "$(nm -u bin/nsp.o | awk '{print $2}' | tr '\n' ' ')"; done; done; echo
printf 'size -A of the data objects (x86-64 gcc -O2 c99, Cortex-M4 -Os):\n'
size -A bin/shop.gen.gcc.c99.o | grep -E '^\.(text|rodata|data|bss)'
size -A bin/shop.m4.o | grep -E '^\.(text|rodata|data|bss)'
printf 'relocation sections against data (shop, gcc -fPIC): '
nice -n 19 gcc -std=c99 -O2 -fPIC -c shop/shop.gen.c -o bin/shop.pic.o && readelf -rW bin/shop.pic.o | grep -c -E "Relocation section '\.rela\.(data|rodata)"
exit $fail
