#!/bin/bash
# The reference rows of CS-34 (S3): clang freestanding with -nostdlibinc, gcc freestanding without it, hosted gcc and clang.
cd "$(dirname "$0")"
row() { label=$1; shift; for o in O2 Os; do rm -f bin/ref.o; nice -n 19 "$@" -std=c99 -Wall -Wextra -Werror -pedantic -fno-stack-protector -$o -c shop/shop.gen.c -o bin/ref.o 2>&1 | head -3; [ -f bin/ref.o ] && printf '%s -%s: nm -u=[%s]\n' "$label" $o "$(nm -u bin/ref.o | awk '{print $2}' | tr '\n' ' ')" || printf '%s -%s: COMPILE FAILED\n' "$label" $o; done; }
row "freestanding clang x86-64" clang --target=x86_64-linux-gnu -ffreestanding -nostdlibinc
row "freestanding gcc x86-64" gcc -ffreestanding
row "freestanding clang i386 -fno-pic" clang --target=i386-linux-gnu -ffreestanding -nostdlibinc -fno-pic
row "freestanding clang powerpc -fno-pic" clang --target=powerpc-linux-gnu -ffreestanding -nostdlibinc -fno-pic -DCANON_C_PORTABLE_BITS
row "freestanding clang cortex-m4" clang --target=thumbv7em-none-eabi -mcpu=cortex-m4 -ffreestanding -nostdlibinc
row "hosted gcc x86-64" gcc
row "hosted clang x86-64" clang
