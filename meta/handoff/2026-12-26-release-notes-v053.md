# canon 0.5.3, `emit c { mode: data }`

## Downloads and checksums

- Linux: `canon_0.5.3_linux_amd64.tar.gz`, `canon_0.5.3_linux_arm64.tar.gz`
- macOS: `canon_0.5.3_darwin_arm64.tar.gz` (Apple silicon), `canon_0.5.3_darwin_amd64.tar.gz` (Intel)
- Windows: `canon_0.5.3_windows_amd64.zip` (`canon.exe`)

Verify with `checksums.txt` (`sha256sum -c checksums.txt`). On Linux and macOS, `tools/install.sh` installs or updates canon.

```
1f2120507f61cf144a2e80b6f2a0b124d102b2c60470548e5c9dee7c527752dd  canon_0.5.3_darwin_amd64.tar.gz
34a14fe336c497d331877cc25bc0a4afd70d9bb232906a1af1573927bc797ea3  canon_0.5.3_darwin_arm64.tar.gz
934de36d2421acf1ec33335a75adccb88b6015e74379cfedf468d320ffd2f939  canon_0.5.3_linux_amd64.tar.gz
387db93ccb2a5a2e192a8f9f6fb8ea73a4ae930ed1b0e8cfaf82752d75177146  canon_0.5.3_linux_arm64.tar.gz
897b9661baf59271b150fd3e7efaa2b1c2577e6b098fb56b422cab9ead98736d  canon_0.5.3_windows_amd64.zip
```

## What is new: C reads binary data files

A point release. The language stays `canon: "0.2"` and no data format changes. 0.5.2 wrote your values into the C program;
`mode: data` keeps them in `.cbin` files, the ones `emit bin` already writes for Go, C++ and TypeScript, and generates a C
reader for them.

```
emit bin { out: "out/data/" }
emit c { out: "out/c/", mode: data, prefix: "app" }
```

```c
app_Items items;
canon_bin_error err;
if (!app_Items_Open(&items, bytes, len, scratch, sizeof scratch, &err)) return 1; /* every byte is checked here */
```

- **You give it bytes**: read, mapped or linked into flash. `Open` checks the whole file and refuses a damaged, foreign or
  outdated one with a reason; reads after it trust the bytes.
- **It never allocates**, keeps no global state and needs no C library beyond four memory functions. A table's reader is
  40 bytes on a 64-bit machine; some values need a scratch buffer of yours during `Open`, whose size a function gives.
- **The same view structs as `baked`**, with `Find`, `At`, `Read`, lists, maps, refs, and snapshots of `@reload` values.
- C99, also valid C11, C17, C23, C++17 and C++20; little- and big-endian; hosted and freestanding.

`canon guide c`, "Data files", walks through it and says when to choose `baked` and when `data`.

## What it refuses

- `emit c { mode: data }` without an `emit bin` that reaches the values (`E8153`);
- a value that is no table, keyed list or record (`E8015`); a map with dependent keys or values (`E8019`);
- `mode: embedded`, not built yet; translated functions, as in every C mode.

## Fixes that change behaviour

**Generated C** (0.5.2). **Rebuild every file that includes a regenerated header.**

- An id or a coded enum value past the type of its code was read as the member its low bits name. It is now no member.
- An optional record without fields was read as absent or present alike. It has a presence reader now.
- These stopped the C compiler: a list or map of records without fields; a list or map of optional records or variants; a
  stored result of a record declared later, or of one without fields. A finite method with a `Bool` parameter and equal results
  failed under `-Wextra -Werror`.
- These stopped `canon build`: a `Never?` field; an imported variant or record with an optional case field; a record that
  holds another package's recursive record.

**Generated Go** (0.5.0 to 0.5.2).

- Loading a snapshot now refuses a file whose ref names a missing entry of another `@reload` value, wherever the ref stands
  (map values, nested lists, a shared record). Before, some such files loaded. **Rebuild the data files together.**
- A plain table whose resolved refs stand only in a lookup's cells did not compile; such a lookup alone in a snapshot
  stopped `canon build`.

**The editor** (`canon edit`, the editor API and Undo; older than 0.5.0 where not said).

- A rename, a set or an Undo no longer turns a reference into the fixed word of the same text (`ref t | "all"`), or back.
- Undoing a change to a reference written as a string gives the string back, unless it equals its field's default.
- `canon edit` writes a reference's key as your `source` spells it, and a map key that is a bare word can be renamed to one
  that is not.
- Undoing two linked changes over a spread gave a wrong value; writing inside a default that holds a spread changed the
  other fields' values. Both keep the values now.
- A field set to its default inside a record no longer changes value while a layer is active. A rewritten record no longer
  drops a field equal to its old default when its argument changes.
- Renaming a field that no load or output reaches keeps its `@json` name.
- Adding, renaming or setting an entry whose key is also a name used where a reference is expected turned that name into the
  new entry, in silence. Such an edit is refused now: `would change what another name refers to`, with the place.
- A rename leaves a word that is reported ambiguous (`E2101`) as it is, and writes the new key as a string where a variable
  of that name stands around it.
- An amendment of a list item that does not exist, of a type that takes arguments, was an internal compiler error. It is
  `E1905`, with its place.
- Two edits in two packages with errors allowed could end in an internal compiler error.

## Documented limits

- The C reader does not write files and there is no JSON reading in C, as in 0.5.2. Strings carry a length and no NUL.
- `data` mode has no field getters: a loop over a few fields of every row is far slower than in `baked`; copy the fields
  you need into an array of your own.
- While a layer is active, an edit or its Undo can still leave a value the layer changes different from what you gave, in the
  cases DECISIONS 795 lists; a few edits that would change nothing are refused. Without a layer none of these is known.
- A rename does not find a key written as a bare word where a type function computes the type, inside a function's body. When
  another name of that word is in scope, the word silently means that name after the rename. Older than 0.5.3.
- In one edit of several operations, a field left out because it equals its default follows a later operation that changes
  that default.
- Promised for GCC 9 and Clang 10 or later; the floor versions are not verified. MSVC, 32-bit and embedded hosts: not run.
  Big-endian: run on an emulated PowerPC, not on a machine.

## Compatibility

On a real project of 165 packages, 0.5.3 and 0.5.2 report the same findings and write the same outputs, byte for byte. The
fixes above change an output only where they apply.

## Release evidence

- `make check` from nothing kept: 136 packages green, 53 minutes. Fuzzing: 43 jobs, 93 million inputs, and the 13 that reach the editor's last changes
  again, 15 million. Long random tests: formulas on three seeds, whole programs and the binary readers on four. Race checks:
  every package that works in parallel, at two, four and all threads.
- The C reader against damaged files: 6.1 million inputs under the address and undefined-behaviour checkers, and every good and hostile file of the tests read alike by the Go, C++, C and
  TypeScript readers and the reference decoder.
- C on the real project: 9 data files and 100 damaged copies of each, read alike by every reader; 1,121 generated files compiled,
  none over its limits.
- Speed of C, a table of 7,696 rows (1.1 MB), gcc 15 and clang 21: `Open` 4.1 to 4.3 ms, one row about 0.11 µs, every row 3.3 to
  3.9 ms. Opening and reading every row takes 0.90 to 0.98 of the generated C++'s time there, and 0.40 to 0.48 on the real
  project's largest table. Editing is as fast as in 0.5.2, on a project of 7,000 entries and on
  the examples.
- CI: green on Linux with the race checks, macOS, Windows, and TypeScript on two Node versions.
