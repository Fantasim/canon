- Linux: `canon_0.5.1_linux_amd64.tar.gz`, `canon_0.5.1_linux_arm64.tar.gz`
- macOS: `canon_0.5.1_darwin_arm64.tar.gz` (Apple silicon), `canon_0.5.1_darwin_amd64.tar.gz` (Intel)
- Windows: `canon_0.5.1_windows_amd64.zip` (`canon.exe`)

Verify with `checksums.txt` (`sha256sum -c checksums.txt`). On Linux and macOS, `tools/install.sh` installs or updates canon.

Checksums (`checksums.txt`): 

```
a61336c2e3d905d258157d16da7f82b8152945d98f598c88c502ac93e8bd3eaa  canon_0.5.1_darwin_amd64.tar.gz
4131925f0f346f1879b56661cd20740ab220e4cc021cd2a628a2dbb3549cec4b  canon_0.5.1_darwin_arm64.tar.gz
4b820ac69951938f18e66ac8e3fd5c9d7fb2ac2634c4b343ceea53ea09eeddee  canon_0.5.1_linux_amd64.tar.gz
8f6220b5ea0cf6374e7186028817ddcf7ed15d26d379ecab23fbe1ed6aa70870  canon_0.5.1_linux_arm64.tar.gz
7901584bc2a76c9e542074818e3e37ccb59a8e2554fa2e879a544e4b85b06e38  canon_0.5.1_windows_amd64.zip
```


The tag is at `a7315624f3f1d867257bfa41d6388452accd235c`.

## What changed

A point release (DECISIONS 713). The language stays `canon: "0.2"`; no format changes.

- **`emit bash`** (DECISIONS 705, 707-709, 714; `spec/SHELL.md`) writes one `.sh` file a bash script sources: the package's public
  `const`s and `let`s (or the `values` list) as variables named `prefix` + upper-snake names. Lists write arrays and `_LEN`; tables
  write `_KEYS` and associative arrays. Strings are single-quoted; nothing in the file runs. A file with no collection is POSIX sh.
  Reader contract: bash 4.2 for arrays (run on 5.1 to 5.3), POSIX sh (dash, busybox ash) otherwise.
- **`emit env`** (706, 715) writes one `.env` file for Docker `--env-file`, compose `env_file`, systemd `EnvironmentFile=` and dotenv
  readers (node dotenv, godotenv, gotenv; node's `util.parseEnv` is the test reader). Scalars and records of scalars only; a string with
  a character those readers do not agree on is refused. **An env file is never sourced by a shell.** `.env.canon-tmp` is no valid name.
- **New codes:** `E8156` (a value the target cannot write: U+0000, an empty key, a refused env character, white space at an end, a
  line over 65,535 bytes) and `W8032` (a `bash` file writing more than 100,000 element assignments).
- **A record that contains itself** has no shell form (714): `E8019`, with a projecting `let` as the way out. The same holds for a
  collection inside a table's element.

## Deliberate changes to existing outputs (DECISIONS 713)

- **C++ `Int` literals at or below -2^31 now carry `LL`** (717), the defines header included: `-2147483648LL`.
- **C++ readers open files with `fopen_s` under `_MSC_VER`** (716). This moves the C++ runtime stamp: every `canon_runtime*.h` copy of
  every C++ output changes in its 4 stamp lines. **0.5.0 and 0.5.1 C++ outputs must not be mixed in one program** (the stamp's
  `#error` says so): regenerate every C++ output directory with 0.5.1. Generated code now compiles warning-free with MSVC `/W4 /WX`
  (CODEGEN §9).
- No other existing output changes (Go, TypeScript, JSON, binary): identical check findings to 0.5.0; build 50.95 s against 51.39 s; 93 output files differ, 451 lines, every one either `LL` (215, DECISIONS 717) or the runtime stamp `a3112fcb45ee` → `e52f1db5ed9a` (236, DECISIONS 716), 0 other lines; Go, TypeScript, JSON, env and binary outputs unchanged.

## Fixed

- `canon watch` no longer re-checks a package when a project reached through a symlink gains a hidden file (`.canon/`, editor swap
  files) (API.md W13). Seen on macOS, whose temp dir is a symlink.
- **CI is green on Linux, macOS and Windows** for the first time since v0.4 (https://github.com/Fantasim/canon/actions/runs/50644213034): C++ compile slots and timeouts
  (DECISIONS 720, `TEST_TIMEOUT`), MSVC warnings (716, 717), toolchain probes (718), Windows paths and CRLF (719), macOS tsc and
  symlinks.

## Known divergence

- A directory given to a generated C++ `Load` is `cannot open` on a Windows C runtime and `cannot read` elsewhere; a refusal either
  way. Owed to v0.6.

## Still owed

- v0.6: one text for the C++ directory case; a typed refusal for an edit display name with the host separator on Windows; `E8102`'s
  text names the shared code when two members collide after `E3102`.
- Next release: a file only an asset check reads, created or deleted, starts no watch cycle (API.md S5/W12 against W13).

## Release evidence

- Step 1 (`make check`), phase A (stress, fuzz-edit, every fuzz target) and phase B (progen-nightly) are green (decision log 2026-12-19).
- Phase C: not met. `bench-ab` (v0.5.0 against the candidate) failed its 10% bound on one measure, "Edit one field, p95 of 200 accepted Sets": the candidate measured 0.058 s, 0.677 s and 0.473 s in three runs, v0.5.0 0.430 s in the last; a four-round interleaved re-measure gave the candidate 1.168/1.138/1.047/0.588 s against v0.5.0 0.580/0.637/0.596/0.829 s, but under load averages of 7 to 16 from other builds on the machine (a game client and an Emscripten build), so no measurement was taken on a quiet machine. Released on Louis's word (2026-12-21) without that proof; every other edit, LSP and example measure was within 10% in the clean runs. `bench-scale`, `bench-conform` and `bench-binary` did not run. A recorded miss, owed to the next release. Phase X: green: GOOS windows and darwin vet; `-race` on 14 packages at GOMAXPROCS 2, 4 and the default, 42 runs.
- Resource dry run: identical check findings to 0.5.0; build 50.95 s against 51.39 s; 93 output files differ, 451 lines, every one either `LL` (215, DECISIONS 717) or the runtime stamp `a3112fcb45ee` → `e52f1db5ed9a` (236, DECISIONS 716), 0 other lines; Go, TypeScript, JSON, env and binary outputs unchanged.
- `make realdata-compile`: PASS, 764 units with the shell patch; the three real shell files read back by bash, dash and node (2,176 MB, 54 s). `make realdata-binary`: steps 1 to 5 and 6a PASS (the build with no new finding, every `@text` output unchanged, `canon decode` of every `.cbin` equal to its `emit json` twin, sizes, and the Go, C++ and TypeScript readers against binwire on every row and 100 mutants per file); step 6 (reader speed ratios) missed one bound by 2.5% (TypeScript B2 0.1538 against 0.15) while another build ran on the machine, a timing miss like phase C; step 7 (`realdata-compile` with BIN_PATCH): PASS, 786 units, the build 0 errors and 0 warnings in 164 packages (re-run alone after a first run that wrongly also applied the shell patch: two `emit json` in one package, E8002).
- Not verified: bash 4.2 to 5.0 and bash 3.2 (the 4.2 floor is from the documented constructs), python-dotenv, Podman and Kubernetes env
  files, systemd's line limit, any shell other than bash, dash and busybox ash.

## Upgrading

1. Download the binary for your system above and check it against `checksums.txt`.
2. Move a pinned compiler version (for example Resource's pre-push pin) to `v0.5.1`.
3. Regenerate every C++ output directory with 0.5.1; Go, TypeScript and JSON outputs need no action.
4. To use the new targets, add `emit bash` or `emit env` to a package; see `spec/SHELL.md` and `examples/features/shell`.
