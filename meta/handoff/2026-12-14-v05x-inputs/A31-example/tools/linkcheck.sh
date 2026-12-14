#!/bin/bash
cd /tmp/claude-1000/s/058317690738/scratchpad/A31/example || exit 1
O=/tmp/claude-1000/s/058317690738/scratchpad/A31/obj
W="-std=c99 -Wall -Wextra -Werror -pedantic -Wconversion -Wshadow -Wstrict-prototypes"
for cc in gcc clang; do nice -n 19 $cc $W stub.c zoo_stub.c use_shop.c -o $O/use_$cc && $O/use_$cc >/dev/null && echo "== $cc consumer links and runs"; done
for cxx in g++ clang++; do nice -n 19 $cxx -std=c++17 -Wall -Wextra -Werror -pedantic -fsyntax-only hdr.cpp && echo "== $cxx header OK"; done
nice -n 19 gcc $W -c stub.c -o $O/stub.o; nice -n 19 gcc $W -c zoo_stub.c -o $O/zoo.o; nice -n 19 gcc $W -c zoo_stub_rebuilt.c -o $O/zoo2.o; nice -n 19 gcc $W -c use_shop.c -o $O/use.o
nice -n 19 gcc $W -c reader.c -o $O/reader_new.o; nice -n 19 gcc $W -c stale/reader.c -o $O/reader_old.o
echo "--- (stale/reader.c is a copy of reader.c beside the stale header, so its #include \"shop.gen.h\" finds that header)"
echo "--- reader unit, current header:"; nice -n 19 gcc $O/use.o $O/stub.o $O/zoo.o $O/reader_new.o -o $O/ok; echo "link exit=$?"
echo "--- reader unit compiled against the stale header (Read's stamp renamed by hand):"; nice -n 19 gcc $O/use.o $O/stub.o $O/zoo.o $O/reader_old.o -o $O/bad 2>&1 | grep -o 'undefined reference to `[^'"'"']*' | sort -u; echo "link exit=${PIPESTATUS[0]}"
echo "--- zoo rebuilt (foreign view stamp changed), shop header and object old:"; nice -n 19 gcc $O/use.o $O/stub.o $O/zoo2.o $O/reader_new.o -o $O/bad2 2>&1 | grep -o 'undefined reference to `[^'"'"']*' | sort -u; echo "link exit=${PIPESTATUS[0]}"
echo "--- nm -u reader_old.o:"; nm -u $O/reader_old.o
R=$(clang -print-resource-dir)/include
for o in O2 Os; do
 nice -n 19 gcc -std=c99 -$o -fno-stack-protector -c stub.c -o $O/hn.o; echo "hosted gcc -$o -fno-stack-protector: [$(nm -u $O/hn.o | tr -s ' ' | tr '\n' ' ')]"
 nice -n 19 gcc -std=c99 -$o -c stub.c -o $O/hd.o; echo "hosted gcc -$o defaults: [$(nm -u $O/hd.o | tr -s ' ' | tr '\n' ' ')]"
 nice -n 19 gcc -std=c99 -ffreestanding -fno-stack-protector -$o -c stub.c -o $O/fg.o; echo "freestanding gcc -$o: [$(nm -u $O/fg.o | tr -s ' ' | tr '\n' ' ')]"
 for t in thumbv7em-none-eabi armv7m-none-eabi riscv32-unknown-elf; do nice -n 19 clang --target=$t -std=c99 -ffreestanding -fno-stack-protector -nostdlibinc -isystem $R -$o -c stub.c -o $O/m.o; echo "freestanding clang $t -$o: [$(nm -u $O/m.o | tr -s ' ' | tr '\n' ' ')]"; done
 for t in i386-linux-gnu powerpc-linux-gnu; do nice -n 19 clang --target=$t -std=c99 -ffreestanding -fno-stack-protector -nostdlibinc -fno-pic -isystem $R -$o -c stub.c -o $O/m.o; echo "freestanding clang $t -fno-pic -$o: [$(nm -u $O/m.o | tr -s ' ' | tr '\n' ' ')]"; done
done
for t in armv7m-none-eabi riscv32-unknown-elf i386-linux-gnu; do nice -n 19 clang --target=$t -ffreestanding -nostdlibinc -isystem $R -std=c99 -Wall -Wextra -Werror -pedantic -c stub.c -o /dev/null && nice -n 19 clang --target=$t -ffreestanding -nostdlibinc -isystem $R -std=c99 -c sz.c -o /dev/null && echo "== $t OK"; done
nice -n 19 gcc -std=c99 -pedantic -Werror -c sz.c -o /dev/null && echo "== sz LP64 OK"
for cc in gcc clang; do nice -n 19 $cc -std=c99 -c wrongpos.c -o /dev/null 2>/dev/null; echo "wrongpos $cc exit=$?"; done
