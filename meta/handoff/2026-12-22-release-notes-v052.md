# canon 0.5.2, `emit c`

## Downloads and checksums

- Linux: `canon_0.5.2_linux_amd64.tar.gz`, `canon_0.5.2_linux_arm64.tar.gz`
- macOS: `canon_0.5.2_darwin_arm64.tar.gz` (Apple silicon), `canon_0.5.2_darwin_amd64.tar.gz` (Intel)
- Windows: `canon_0.5.2_windows_amd64.zip` (`canon.exe`)

Verify with `checksums.txt` (`sha256sum -c checksums.txt`). On Linux and macOS, `tools/install.sh` installs or updates canon.

```
eef74aa808537dea6a21316b8a866f50a947abddeace2b7e2b32a0adb2601d10  canon_0.5.2_darwin_amd64.tar.gz
297227dbf54e9b7e0658360612adb907e278047e9eea31bb1880113661ffd3f3  canon_0.5.2_darwin_arm64.tar.gz
83624986c16b101e59204085b06c1f83cb7f827b1ba4bbf1d82864defc37c95d  canon_0.5.2_linux_amd64.tar.gz
5a98eead4307524b023ef6f80b7c39c2c8b2cf2ecceb48e1917bd92869375126  canon_0.5.2_linux_arm64.tar.gz
501e2cf81f340cde69c6f0b01f90d6d71b7dd4d9fb2b9b534e3b168979959907  canon_0.5.2_windows_amd64.zip
```

## What is new: C

A point release. The language stays `canon: "0.2"` and no data format changes. `emit c` writes C99 (also valid C11,
C17, C23, and usable from C++17 and C++20). There are two modes. `baked`, the default, writes your values as constant
data with typed readers. `types` writes declarations only. Baked data is `const`, allocates nothing and needs no setup.

Source (excerpt of `examples/features/c`, other fields and declarations left out):

```
const MAX_STACK = 99
record Item {
  name: String
  weight: Int
}
emit c { out: "out/c/shop/", prefix: "shop" }
```

Generated C (lines of `c.gen.h`):

```c
#define shop_MAX_STACK INT64_C(99)
static inline int64_t shop_Items_GetWeight(const shop_Items *v, shop_ItemsRow row) {
    (void)v;
    (void)row;
    return (int64_t)((UINT64_C(3) + (uint64_t)canon_c_bits32(shop_d_Items_18_Lc83c6ade461b07e5, (uint32_t)(row.i_) * 3u, 3u)));
}
```

## Turning it on

Add `emit c { out: "<dir>/" }` to a package and run `canon build`, or `canon build --target c` for C only. The other
options are `mode`, `values`, `prefix` and `header`. Compile every `.gen.c` you need with your program.
`@c(name:)` renames a C name. Run `canon guide c` for a walk through.

## What it refuses

The build stops with a finding that names a way out:

- modes `data` and `embedded` (not built yet), and `@reload` on a value;
- translated functions and `input` fields. Precomputed functions and lookups are supported in `baked`;
- a `String` constant over 4,095 bytes, and a list or map constant of records or other structures;
- some refs as parameters or results, where there is no C id type for them;
- two generated names that collide, a name that C or C++ reserves, or a C and a C++ emit in one directory.

## Documented limits

- C reads values. It does not write them, and there is no JSON reading in C.
- Strings are a pointer and a length, with no terminating NUL.
- A header changes when the data changes. A header that does not match its data fails to link. `header: stable` keeps
  the header steady, at some cost per read.
- Promised for GCC 9 and Clang 10 or later. The floor versions themselves are not verified. MSVC: not run.

## Fixes that change behaviour

All concern a keyed list whose entry is written in its own `entry` file, except the last.

- A field that defaults to the key (`label: String = id`) got an empty value with no error. Other defaults reading the
  key could stop the compiler with an internal error. The key is now filled first. **Such an output may change.**
- A written field whose type depends on the key was refused (`E3804`). It is now accepted.
- A key with a rule that reads its own list was accepted. It is now refused with `E4301`, as the inline form always was.
- `canon edit` refused a valid Set to the default, or Reset, on such an entry (`E3321`). It now accepts it.
- `canon test`: a `load` refused inside a `test` block failed with no reason. Its findings are now printed.

## Compatibility

On the project's real data (164 packages, dry run of 2026-12-22 against 0.5.1) every output of 0.5.1 is byte-identical
and the check findings are the same. No regeneration is needed.

## Release evidence

- `make check`: green.
- Fuzzing: green, all 43 jobs. `fuzz-edit` ran its 10 minutes at full size: 110,839 inputs past its baseline, no failing
  input, every throughput floor met.
- Long random tests: green, all jobs (three seeds for the formulas and the binary readers).
- Race checks: green, 15 packages at three processor counts each.
- C memory (`bench-c-mem`): green. 7,696 benchmark rows take 1.27 MB of constant data, 0.92 of a tightly packed bound
  (limit 1.15), with no relocation, no writable data and no allocation.
- Speed against 0.5.1: no slowdown. Medians of rounds run in turns, on a machine in use: an editor update after an edit
  0.37 s (0.5.1: 0.36 s), editing one field at the 95th percentile 0.42 s (0.45 s), a cold check 2.6 s (2.7 s). The binary
  readers of the benchmark are byte-identical to 0.5.1's. Some absolute time limits were missed on that machine.
- C on the real project: green. All 144 packages with an `emit c` compile with gcc and clang, and the values read back in
  C equal the compiler's. The generated Go, C++ and TypeScript compile as before.
- Binary readers on the real project: green, every row and 100 damaged copies of each file.
- CI: green on Linux (race checks included), macOS, Windows and both TypeScript jobs. The C compile tests run on Linux only.
