# The gate every change passes (DECISIONS.md, decision 25). `make check` runs formatting, vet, the
# tests with the generated goldens, the generated sources and the audit tool's own gate beside them,
# the stress test, then the code audit (tools/audit) on the repository (IMPLEMENTATION-PLAN.md §12.2).
# Tip: GOTOOLCHAIN=local make check never downloads a Go toolchain.
# examples/go.mod holds no package: it only keeps the goldens out of the compiler module, so
# nothing vets it; each golden Go module has its own go.mod and is vetted by goldens-vet.

# VERSION is untrusted (see the dist target): this guard runs before any $(shell) below, which
# would otherwise expand a "$" in it through the environment make exports.
ifneq ($(findstring $$,$(value VERSION)),)
$(error VERSION must be vX.Y.Z[-suffix])
endif

# DECISIONS 720 (amends 677, D-GATETIMEOUT): the test target's go test timeout; a CI job on a small
# runner passes TEST_TIMEOUT=120m, the local gate keeps 60m.
TEST_TIMEOUT ?= 60m
# How many packages the test target runs at once: the -p of GOFLAGS where the user's go settings hold one, else one per
# CPU as go does, up to 6, where the whole run peaked at 5.6 to 6.7 GiB on 24 CPUs (at 8, 7.4). TEST_PKGS=6 sets it
# whatever GOFLAGS says.
TEST_PKGS ?= $(shell p=$$(go env GOFLAGS | tr ' ' '\n' | sed -n "s/^\(['\"]\{0,1\}\)--\{0,1\}p=\([0-9]\{1,\}\)\1\$$/\2/p" | tail -n 1); \
	n=$$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4); \
	if [ -n "$$p" ]; then echo "$$p"; elif [ "$$n" -lt 6 ]; then echo "$$n"; else echo 6; fi)
# The packages that take longest, longest first: go starts packages in the order given and runs each once, so none of
# these is left to run alone at the end. Any order is correct; a package that is gone fails the run by name.
TEST_FIRST := ./internal/edit ./internal/gen/ts ./internal/gen/cpp ./internal/build ./internal/gen/go ./internal/format \
              ./internal/testkit/golden ./internal/testkit/progen ./api ./internal/ir ./internal/cli ./internal/gen/c

AUDIT_DIR   := tools/audit
AUDIT       := cd $(AUDIT_DIR) && go run .
# What check runs beside the tests: steps that share no output with them, each under 1 GiB. stress-short waits for a
# machine this run leaves alone, so that its 2 s hold as many edits and reads as ever; audit-check for the memory (4 GiB).
CHECK_BESIDE := goldens-check goldens-vet audit-self diag-check vm-check
# How many of those jobs run at once, test one of them: 4, or one after the other on a machine of under 8 CPUs, whose
# tests leave none idle, and with a make that cannot keep each step's lines together (before 4.0).
# CHECK_JOBS= is that default too: an empty -j would start every one at once.
CHECK_JOBS   ?=
CHECK_AT_ONCE = $(or $(strip $(CHECK_JOBS)),$(if $(filter output-sync,$(.FEATURES)),$(shell [ "$$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 1)" -ge 8 ] && echo 4 || echo 1),1))

# Every Go module holding generated goldens: vetted and tested in place, never formatted or
# audited (the compiler writes them; goldens-check diffs them).
GOLDEN_MODS := $(sort $(patsubst %/go.mod,%,$(shell find examples -path '*/expected/*' -name go.mod 2>/dev/null)))
GOLDEN_VETS := $(addprefix golden-vet/,$(GOLDEN_MODS))
# 1 where this CPU runs GOAMD64=v3, else 0.
GOLDEN_V3    = $(shell v3=0; if [ "$$(go env GOARCH)" = amd64 ] && [ -r /proc/cpuinfo ]; then v3=1; \
	  for f in avx avx2 bmi1 bmi2 f16c fma abm movbe; do \
	    grep -m1 '^flags' /proc/cpuinfo | grep -qw "$$f" || v3=0; \
	  done; fi; echo $$v3)
# Hand-written Go files: everything but goldens, generated files, fixtures and testdata.
# A command, not a list in a make variable: the names are past the 128 KiB one argument of a recipe's shell may hold.
# .claude, other checkouts, and .git are not entered: a directory vanishing there would fail the find, and the target.
GO_FIND      = find . \( -path ./.claude -o -path ./.git \) -prune -o -name '*.go' \
                 -not -path './examples/*/expected/*' -not -path './examples/_fixtures/*' \
                 -not -path '*/testdata/*' -not -name '*.gen.go' -print

.PHONY: check fmt-check vet test stress-short goldens-vet $(GOLDEN_VETS) goldens-check diag-check vm-check audit-self audit-check audit audit-tighten scope

# CANON_REQUIRE_CXX turns a missing C++ compiler or nlohmann/json header (internal/testkit/cxx)
# from a silent test skip into a failure, and is inherited by every prerequisite below: make
# check must not pass green having skipped every C++ compile test for want of a toolchain.
# CANON_REQUIRE_TS does the same for node and the TypeScript compilers (internal/testkit/tsc):
# `npm ci --prefix tools/tsc` installs them (tests and CI only, DECISIONS 277).
# CANON_REQUIRE_SHELL does the same for the shells of the generated shell and env files
# (internal/testkit/shell, DECISIONS 711): bash 4.2 or later, dash, and node with util.parseEnv
# (Node 20.12 or 21.7 and later) must be on PATH, else the test fails instead of skipping; busybox
# is optional and never fails it.
# CANON_REQUIRE_CC does the same for the C compilers of the generated C (internal/testkit/cc,
# DECISIONS 718, 731, 740): gcc and clang, clang with its x86, ARM and PowerPC backends (the
# freestanding and big-endian rows), ld.lld (the big-endian run, internal/testkit/ppc) and binutils
# (size, nm, readelf) must be on PATH, else the test fails instead of skipping; the freestanding
# AArch64 rows are optional and never fail it.
check: export CANON_REQUIRE_CXX=1
check: export CANON_REQUIRE_TS=1
check: export CANON_REQUIRE_SHELL=1
check: export CANON_REQUIRE_CC=1
# A step that fails stops the ones not started; make names it and check fails. Each step's lines come together, when it ends.
# make -k check runs the rest of the group a step failed in, then stops too: stress-short and audit-check do not start.
check: fmt-check vet
	@jobs=$(CHECK_AT_ONCE); sync=; [ "$$jobs" = 1 ] || { sync=--output-sync=recurse; echo "check: test, $(CHECK_BESIDE), $$jobs at once; each prints when it ends"; }; \
	$(MAKE) --no-print-directory -j$$jobs $$sync test $(CHECK_BESIDE)
	@$(MAKE) --no-print-directory -j1 stress-short audit-check

# go test keeps a test's result until a file of this module that the test opened changes. The shells, node, the TypeScript
# compilers with their libraries, and the C and C++ compilers lie outside it, and child processes run them: the harness
# of each reads its sum (internal/testkit/config), so that a new one runs the tests that use it again, and no other.
test goldens-check: export CANON_SHELLS_SUM = $(shell for t in bash dash busybox node; do p=$$(command -v $$t) && cksum "$$p"; done)
test goldens-check: export CANON_TYPESCRIPT_SUM = $(TYPESCRIPT_SUM)
test goldens-check: export CANON_COMPILERS_SUM = $(shell for t in gcc g++ clang clang++; do p=$$(command -v $$t) && "$$p" --version | head -n 1 && cksum "$$p"; done)

# The tools/tsc the tests compile with: the first from here up that holds a node_modules, a parent checkout's for a
# worktree. internal/testkit/tsc's toolsAbove is the same walk, and its TestMakefileFindsTools holds the two together.
TSC_TOOLS = $(shell d=.; for up in 0 1 2 3 4 5 6 7 8; do \
  if [ -e "$$d/tools/tsc/node_modules" ]; then cd -P "$$d/tools/tsc" && pwd; break; fi; d="$$d/.."; done)
# The sum of node and of every file there, but through a link of the directory to itself.
TYPESCRIPT_SUM = $(shell p=$$(command -v node) && cksum "$$p"; d="$(TSC_TOOLS)"; [ -n "$$d" ] && cd "$$d/node_modules" && \
  find -L . -path ./node_modules -prune -o -type f -exec cksum {} + 2>/dev/null | LC_ALL=C sort | cksum)

fmt-check:
	@echo "== fmt-check $$(date -u +%FT%TZ)"
	@files="$$($(GO_FIND))" || exit 1; [ -n "$$files" ] || { echo "fmt-check: no Go file found"; exit 1; }; \
	out="$$(printf '%s\n' "$$files" | tr '\n' '\0' | xargs -0 gofmt -l)" || { echo "$$out"; exit 1; }; \
	if [ -n "$$out" ]; then echo "gofmt -l: not formatted:"; echo "$$out"; exit 1; fi

vet:
	@echo "== vet $$(date -u +%FT%TZ)"
	go vet ./...

test:
	@echo "== test $$(date -u +%FT%TZ)"
	go test -timeout $(TEST_TIMEOUT) -p $(TEST_PKGS) $(TEST_FIRST) ./...

# IMPLEMENTATION-PLAN.md §6 M4 item 6: 8 readers, 1 editor and 1 watcher on one project on the
# OS's file system, under -race, 2 s here; `make stress` runs it for STRESS_TIME (60 s).
stress-short:
	@echo "== stress-short $$(date -u +%FT%TZ)"
	TMPDIR=/var/tmp go test -race -count=1 -run '^TestStress$$' ./api

# A golden module with a smoke test (internal/testkit/golden/testdata/smoke/<example>/, DECISIONS
# 201) is copied to a temporary directory with the smoke test added, so expected/ keeps holding
# only compiler output; one without is vetted and tested in place. Assumes one golden Go module
# per example: the smoke directory is named after the example two levels above expected/'s go.mod.
# A data-mode example's own top-level *.json and *.cbin (examples/<ex>/expected/, e.g. pipeline's
# potions.cbin) are copied into the smoke module's data/ too, so the smoke test loads the real
# golden instead of a hand-kept copy; a baked example's data already sits inside its module.
# A data/ directory of *.cbin goldens beside it (examples/features/binary's expected/binary/out/data/) is copied too.
# The GOAMD64=v3 run below is DECISIONS 545 (D-CONFRUN): fused products only show at v3.
# One golden-vet/<module> each: make -j runs them side by side, as check does.
goldens-vet:
	@echo "== goldens-vet $$(date -u +%FT%TZ)"
	@[ $(GOLDEN_V3) -eq 1 ] || echo "goldens-vet: this CPU lacks GOAMD64=v3: its run is skipped"
	@[ -n "$(GOLDEN_VETS)" ] || { echo "goldens-vet: no golden module under examples/"; exit 1; }
	@$(MAKE) --no-print-directory $(GOLDEN_VETS)

$(GOLDEN_VETS): golden-vet/%:
	@m=$*; v3=$(GOLDEN_V3); \
	  echo "golden module $$m"; \
	  smoke="internal/testkit/golden/testdata/smoke/$$(basename $$(dirname $$(dirname $$m)))"; \
	  if [ -d "$$smoke" ]; then \
	    tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	    cp -r "$$m/." "$$tmp" && mkdir -p "$$tmp/smoke" && cp -r "$$smoke/." "$$tmp/smoke" && \
	      for j in $$(find "$$(dirname $$m)" -maxdepth 1 \( -name '*.json' -o -name '*.cbin' \)) \
	          $$(find "$$(dirname $$m)/data" -maxdepth 1 -name '*.cbin' 2>/dev/null); do \
	        mkdir -p "$$tmp/smoke/data" && cp "$$j" "$$tmp/smoke/data/"; \
	      done && \
	      { [ ! -d "$${m%%/expected/*}/hostile" ] || cp -r "$${m%%/expected/*}/hostile/." "$$tmp/smoke/data/hostile"; } && \
	      (cd "$$tmp" && go vet ./... && go test -race ./... && { [ $$v3 -eq 0 ] || GOAMD64=v3 go test -race ./...; }); \
	    status=$$?; rm -rf "$$tmp"; trap - EXIT; \
	    exit $$status; \
	  else \
	    (cd $$m && go vet ./... && go test -race ./... && { [ $$v3 -eq 0 ] || GOAMD64=v3 go test -race ./...; }) || exit 1; \
	  fi

# ADR-0028 §9.7 (EX-BINARY): FuzzOpenBinary, the generated Go binary readers of the acceptance package
# (examples/features/binary) under the Go fuzzer: no panic, no hang, and every getter of every row
# returns after an accepted Open. The module is set up as goldens-vet sets it up (the golden module,
# the smoke package, the .cbin goldens in smoke/data, the hostile set in smoke/data/hostile when
# GOLDEN-BINVERDICT has written it); its corpus (the module's testdata/fuzz and the Go build cache's)
# is replayed by `make fuzz-binary`. FUZZ_TIME is 10m by default; release phase A sets 3m.
FUZZ_TIME      ?= 10m
BINARY_EXAMPLE := examples/features/binary
BINARY_GO_MOD  := $(BINARY_EXAMPLE)/expected/binary/out/go
# The module's testdata/fuzz (every crasher the run wrote) is copied back here, git-ignored, when the run ends,
# and copied in again by the next run (it sits inside the smoke directory): `make fuzz-binary` replays it.
BINARY_FUZZ_KEEP := internal/testkit/golden/testdata/smoke/binary/testdata/fuzz
.PHONY: fuzz-open-binary
fuzz-open-binary:
	@echo "== fuzz-open-binary $$(date -u +%FT%TZ)"
	@tmp=$$(mktemp -d /var/tmp/canon-fuzz-open-binary-XXXXXX); keep="$(CURDIR)/$(BINARY_FUZZ_KEEP)"; \
	  trap 'mkdir -p "$$keep" && cp -r "$$tmp/smoke/testdata/fuzz/." "$$keep" 2>/dev/null; rm -rf "$$tmp"' EXIT; \
	  cp -r "$(BINARY_GO_MOD)/." "$$tmp" && mkdir -p "$$tmp/smoke/data" && \
	  cp -r internal/testkit/golden/testdata/smoke/binary/. "$$tmp/smoke" && \
	  cp $(BINARY_EXAMPLE)/expected/binary/out/data/*.cbin "$$tmp/smoke/data/" && \
	  { [ ! -d $(BINARY_EXAMPLE)/hostile ] || cp -r $(BINARY_EXAMPLE)/hostile/. "$$tmp/smoke/data/hostile"; } && \
	  cd "$$tmp" && systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local \
	    go test -count=1 -timeout 0 -run '^$$' -fuzz '^FuzzOpenBinary$$' -fuzztime $(FUZZ_TIME) -parallel 4 ./smoke

# Every expected/MANIFEST line names a golden that exists, and every file of that expected/ is
# listed (findings.txt, tests.txt, MANIFEST, go.mod, every *.cbin.dump and ./verdicts.txt, GOLDEN-BINVERDICT's, excepted). internal/testkit/golden's TestExamples
# then rebuilds every buildable example into a temporary copy of examples/ with every outside
# root redirected and diffs it, failing also when the build wrote an output the MANIFEST does
# not list (IMPLEMENTATION-PLAN.md §7.1, DECISIONS 201).
goldens-check:
	@echo "== goldens-check $$(date -u +%FT%TZ)"
	@status=0; for m in $$(find examples -path '*/expected/MANIFEST' | sort); do \
	  d=$$(dirname $$m); \
	  for g in $$(awk 'NF != 2 { print "BAD:" NR; next } { print $$2 }' $$m); do \
	    if [ ! -f "$$d/$$g" ]; then echo "goldens-check: $$m names $$g, which does not exist"; status=1; fi; \
	  done; \
	  for f in $$(cd $$d && find . -type f ! -name findings.txt ! -name tests.txt ! -name MANIFEST ! -name go.mod ! -name '*.cbin.dump' ! -path ./verdicts.txt | sed 's|^\./||' | sort); do \
	    if ! awk '{ print $$2 }' $$m | grep -qx "$$f"; then echo "goldens-check: $$d/$$f is not listed in $$m"; status=1; fi; \
	  done; \
	done; \
	go test -race ./internal/testkit/golden/... -run TestExamples -v || status=1; \
	exit $$status

# internal/diag/codes.go and its generated test table equal what diaggen generates from
# spec/ERRORS.md into a temporary directory, and the runtime helper texts under internal/gen
# use only the pairs of ERRORS.md §1.6 (IMPLEMENTATION-PLAN.md §12.2 step 5).
diag-check:
	@echo "== diag-check $$(date -u +%FT%TZ)"
	@tmp=$$(mktemp -d) && trap 'rm -rf "$$tmp"' EXIT && \
	  go run ./internal/diag/cmd/diaggen -out "$$tmp" -runtime internal/gen && \
	  diff -u internal/diag/codes.go "$$tmp/codes.go" && \
	  diff -u internal/diag/codes_test.go "$$tmp/codes_test.go"

# api/vm/vm.gen.go equals what vmgen generates from spec/viewmodel.schema.json into a temporary
# directory (API.md R10).
vm-check:
	@echo "== vm-check $$(date -u +%FT%TZ)"
	@tmp=$$(mktemp -d) && trap 'rm -rf "$$tmp"' EXIT && \
	  go run ./api/vm/internal/vmgen -out "$$tmp" && \
	  diff -u api/vm/vm.gen.go "$$tmp/vm.gen.go"

# The audit tool gates itself first: its own vet, tests and baseline (tools/audit/.sovaudit).
# -count=1: two tests read spec/, outside this module, which the test cache never records.
audit-self:
	@echo "== audit-self $$(date -u +%FT%TZ)"
	cd $(AUDIT_DIR) && go vet ./... && go test -count=1 ./...
	$(AUDIT) check --repo . --quiet

audit-check:
	@echo "== audit-check $$(date -u +%FT%TZ)"
	$(AUDIT) check --repo ../.. --quiet

# The census: every rule with its count, zeros included, and the first findings of each.
audit:
	$(AUDIT) audit --repo ../..

# After a cleanup: lower .sovaudit/baseline.tsv to what is left (it never grows).
audit-tighten:
	$(AUDIT) baseline --tighten --repo ../..

# Real-data job (IMPLEMENTATION-PLAN.md §6 M3 item 7, §7.3; DECISIONS 29): `canon check` on the
# examples that read `@resource`, against the real Resource tree in the git-ignored
# testdata-real/. Non-gating, never part of `check`; findings go to
# testdata-real/realdata/findings.txt for review, not to the exit code.
.PHONY: check-real
check-real:
	@bash tools/check-real.sh

# DECISIONS 517, 518, the release gate (ADR-0027 section 3, run at the release): cross-builds
# cmd/canon for linux/arm64, darwin/arm64 and linux/amd64 GOAMD64=v3, and fails on any fused
# multiply-add in Canon's own code; then runs internal/eval/std's TestFloatArithNeverFuses with
# CANON_FMA_SCAN=1. About 4 min in all, under a 3G cap; opt-in, never part of `check`.
.PHONY: fma-scan
fma-scan:
	@systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local bash tools/fma-scan.sh

# DECISIONS 394, the release gate (required before every tag): builds the real Sovereign Canon
# project with the compiler of this tree and compiles every generated unit on its own at the
# consumer's flags (clang++ -O3 -g -std=c++20 -Wall -Wextra -Werror, go build, the tsc flags of
# tools/tsc), each under a 4G memory cap. A unit that fails, goes over 1.5 GB peak RSS or 60 s
# fails the target; it prints the sorted table (unit, peak RSS, time) and a PASS/FAIL line.
# SOVEREIGN is the Sovereign root (Resource/, Source/, services/), read-only: the project is
# copied into a scratch tree of the run, removed on exit (DECISIONS 29). Skips with a message
# when the tree is absent. RD_PATCH=<diff> (a/ b/ prefixes, paths from the Resource root) is
# applied to the scratch Resource before the build; one that does not apply exits 2. SH_PATCH=<diff> (ADR-0029
# §5.5, the same form, applied after RD_PATCH and never committed, DECISIONS 29) adds `emit bash` and `emit env`
# to the project and turns on the shell units: envread on each env file, dash -n on each bash file without
# arrays, and TestShellRoundTripProject over the built project (bash, dash and node must exist); one that does
# not apply exits 2. C_PATCH=<diff> (ADR-0030 §7.8, DECISIONS 732, the same form, applied last) adds `emit c`:
# every *.gen.c is compiled with gcc and clang at -O3 -g -std=c99 and CODEGEN.md §9's warnings with -Werror,
# the pools and each value's bytes are printed, and a C unit over the two limits stops the run. The patches
# pass through the environment.
# About 9 min on 24 cores (4 jobs); opt-in, never part of `check`.
SOVEREIGN ?= ../..
export SOVEREIGN
.PHONY: realdata-compile
realdata-compile:
	@bash tools/realdata-compile.sh

# ADR-0028 §10.5, D-REALBIN, the release gate that follows realdata-compile (IMPLEMENTATION-PLAN.md §7.6): the same
# scratch copy of the Sovereign tree with RD_PATCH (optional) and BIN_PATCH (required: the orchestrator's diff,
# written against the day's Resource and never committed, DECISIONS 29, that moves the values of §10.5 step 1 to
# `data` mode; it and its BIN_PATCH.values live in the main checkout's git-ignored testdata-real/realdata-binary/) and
# C_PATCH (required too, ADR-0031 §5.5, the same way, applied after BIN_PATCH: `emit c { mode: data }` for the moved
# packages; with C_PATCH.baked beside it, the baked emits c of the project),
# then: the build with no new finding, every `@text` output unchanged, `canon decode` of every `.cbin` equal to its
# `emit json` twin, a size table, step 6a (TestRealBinaryVerdicts: the Go, C++, C and TypeScript readers against binwire
# on every file and 100 mutants of it), step 6 (the readers' ratios through `TestBenchBinary -datagen.real` on
# BIN_VALUES, `<package>/<value>=<JSON file>@<package>/<record>`, space-separated, or the file BIN_PATCH.values, C's rows
# required), `make realdata-compile` with the patches (the data emits c among its C units), and a report of each
# value's scratch, context and stack figures for C. Skips with a message when the Sovereign tree is absent; opt-in, never
# part of `check`; 46 minutes measured, at load 13 to 28 (heavy slot).
.PHONY: realdata-binary
realdata-binary:
	@bash tools/realdata-binary.sh

# DECISIONS 200: the generated-program suites at nightly size, under the memory cap, once per
# seed of PROGEN_SEEDS (decision log A3: larger N, several seeds; seeds a million apart so no
# two runs share a case); a crash is reported with its seed and the suite goes on; -progen.keep
# writes the shrunk counterexamples. Every seed runs even when one fails. TestTyped caps its
# cases at 1000 (each compiles and tests a Go module), TestMetamorphic at 5000. Cost, measured
# at N=5000 on 4 cores: about 10 min a seed (TestTyped 7 of them); at N=10000 an estimated 13 min.
# The binary data suites (ADR-0028 §9.10, IMPLEMENTATION-PLAN.md §7.7 item 6) run at their own sizes, BIN_DATA_N
# programs of TestBinData and BIN_READERS_N of TestBinReaders a seed, 8 a batch, every reader built. ADR-0028 §9 Gap 6
# estimated 12 s a batch; measured 2026-12-24 with C at load 14-20: 54 to 58 s a batch, so BIN_READERS_N is 60 (log
# 12-15), about 7 min a seed. A missing C++, C or TypeScript toolchain fails TestBinReaders.
# Each command is its own target, progen-suites/<seed>, progen-bindata/<seed> and progen-binreaders/<seed>, in its own
# scope, PROGEN_JOBS of them at once, 2 when it is empty (about 0.5, 0.1 and 1.2 GB each, measured 2026-12-24); every one runs even when one
# fails, and prints when it ends.
PROGEN_N      ?= 10000
PROGEN_SEEDS  ?= 1 1000001 2000001
PROGEN_JOBS   ?=
PROGEN_AT_ONCE = $(or $(strip $(PROGEN_JOBS)),2)
BIN_DATA_N    ?= 2000
BIN_READERS_N ?= 60
PROGEN_SUITES := $(addprefix progen-suites/,$(PROGEN_SEEDS))
PROGEN_DATA   := $(addprefix progen-bindata/,$(PROGEN_SEEDS))
PROGEN_READS  := $(addprefix progen-binreaders/,$(PROGEN_SEEDS))
.PHONY: progen-nightly $(PROGEN_SUITES) $(PROGEN_DATA) $(PROGEN_READS)
progen-nightly:
	@[ -n "$(strip $(PROGEN_SEEDS))" ] || { echo "progen-nightly: PROGEN_SEEDS is empty"; exit 1; }
	@$(MAKE) --no-print-directory -k -j$(PROGEN_AT_ONCE) $(if $(filter output-sync,$(.FEATURES)),--output-sync=recurse) \
	  $(PROGEN_SUITES) $(PROGEN_DATA) $(PROGEN_READS)

$(PROGEN_SUITES): progen-suites/%:
	@echo "progen-nightly: seed $*, the generated programs"
	@systemd-run --user --scope -q -p MemoryMax=3G env GOTOOLCHAIN=local go test -count=1 -timeout 0 \
	  -run 'TestMutations|TestGrammar|TestCorruption|TestTyped|TestMetamorphic' ./internal/testkit/progen \
	  -progen.n $(PROGEN_N) -progen.seed $* -progen.keep

$(PROGEN_DATA): progen-bindata/%:
	@echo "progen-nightly: seed $*, the binary data"
	@systemd-run --user --scope -q -p MemoryMax=3G env GOTOOLCHAIN=local go test -count=1 -timeout 0 \
	  -run '^TestBinData$$' ./internal/testkit/progen -progen.n $(BIN_DATA_N) -progen.seed $*

$(PROGEN_READS): progen-binreaders/%:
	@echo "progen-nightly: seed $*, the binary readers"
	@systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local \
	  CANON_REQUIRE_CXX=1 CANON_REQUIRE_CC=1 CANON_REQUIRE_TS=1 go test -count=1 -timeout 0 \
	  -run '^TestBinReaders$$' ./internal/testkit/progen -progen.n $(BIN_READERS_N) -progen.seed $*

# DECISIONS 546 (D-FUZZFORMULAS), a release gate: progen-nightly restricted to TestFormulas, the
# differential suite (IMPLEMENTATION-PLAN.md §7.7 item 5), FORMULAS_N cases a seed of FORMULAS_SEEDS,
# 8 packages a batch, each batch built for Go, C++ and TypeScript and every target's conformance
# files run; a missing C++ or TypeScript toolchain fails it. Must be clean on three seeds before a
# tag. -progen.keep writes the shrunk counterexamples. One process at N=2000 on 24 cores measured
# about 50 min a seed at load 10-20 and 3 h 27 min at load 40-60 (log 2026-12-21), other runs 55 to
# 82 min, plus a few minutes per failure it shrinks.
# FORMULAS_SEEDS are far apart: case i of seed s is case i+d of seed s-d, so nearby seeds share cases.
# Each seed runs as FORMULAS_SHARDS processes (-progen.shard: whole batches, together the seed's cases;
# shard 0 judges the seed's coverage), FORMULAS_JOBS of them at once, each in its own 3G scope and
# logging to FORMULAS_LOGS, the seed's older shard logs removed first. Every shard runs unless a
# wrapper shell is itself killed; a failed one is named and its log printed. Two shards that meet one
# failure at once may both shrink and keep it.
FORMULAS_N ?= 2000
FORMULAS_SEEDS ?= 1 1000003 2000029
FORMULAS_SHARDS ?= 4
FORMULAS_JOBS ?= 2
FORMULAS_LOGS ?= .canon/fuzz-formulas
export FORMULAS_SEEDS FORMULAS_LOGS
.PHONY: fuzz-formulas
fuzz-formulas:
	@[ "$(FORMULAS_SHARDS)" -ge 1 ] && [ "$(FORMULAS_JOBS)" -ge 1 ] || \
	  { echo "fuzz-formulas: FORMULAS_SHARDS and FORMULAS_JOBS must be at least 1"; exit 1; }
	@case "$$FORMULAS_SEEDS" in *[!0-9[:space:]]*) false;; *[0-9]*) ;; *) false;; esac || \
	  { echo "fuzz-formulas: FORMULAS_SEEDS must be one or more numbers"; exit 1; }
	@case "$$FORMULAS_LOGS" in ""|*[!A-Za-z0-9_./-]*) false;; esac || \
	  { echo "fuzz-formulas: FORMULAS_LOGS must be a path of letters, digits and _ . / -"; exit 1; }
	@mkdir -p -- "$(FORMULAS_LOGS)" && for seed in $$FORMULAS_SEEDS; do \
	  for f in "$(FORMULAS_LOGS)"/seed-$$seed-shard-*.log; do \
	    n="$${f#"$(FORMULAS_LOGS)/seed-$$seed-shard-"}"; \
	    case "$${n%.log}" in ""|*[!0-9]*) ;; *) rm -f -- "$$f";; esac; \
	  done; \
	  k=0; while [ $$k -lt $(FORMULAS_SHARDS) ]; do echo "$$seed $$k"; k=$$((k+1)); done; \
	done | xargs -r -n 2 -P $(FORMULAS_JOBS) sh -c ' \
	  name="fuzz-formulas: seed $$1 shard $$2 of $(FORMULAS_SHARDS)"; log="$(FORMULAS_LOGS)/seed-$$1-shard-$$2.log"; \
	  echo "$$name: started, log $$log"; \
	  if systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local \
	    CANON_REQUIRE_CXX=1 CANON_REQUIRE_TS=1 go test -count=1 -timeout 0 \
	    -run "^TestFormulas\$$" ./internal/testkit/progen -progen.n $(FORMULAS_N) -progen.seed $$1 \
	    -progen.shard $$2 -progen.shards $(FORMULAS_SHARDS) -progen.keep >"$$log" 2>&1; \
	  then tail -n 1 -- "$$log"; echo "$$name: passed"; else cat -- "$$log"; echo "$$name: FAILED, log $$log"; exit 1; fi' sh

# ADR-0028 §9.10 release phase B (IMPLEMENTATION-PLAN.md §7.7 item 6), a release gate, clean before the tag: the
# generated binary readers of TestBinReaders on every seed of PROGEN_SEEDS, FUZZ_BINARY_N programs a seed; then
# fuzz-bin-reader, fuzz-c-reader and fuzz-open-binary for FUZZ_BINARY_TIME each; then their corpora (fuzz-bin-reader's and
# fuzz-c-reader's kept corpora, FuzzOpenBinary's kept and cached ones) replayed by TestBinCorpora through the acceptance package's Go, C++, C and
# TypeScript readers against binwire.Verdict; ppc-c-reader runs the C reader big-endian. Every step runs even when one fails. FUZZ_BINARY_N is 80 (log 12-15): at the
# measured 54 to 58 s a batch of 8, about 9 min a seed, so with the three 10-minute fuzzers the target takes about an hour.
FUZZ_BINARY_N    ?= 80
FUZZ_BINARY_TIME ?= 10m
FUZZ_OPEN_PKG    := example.com/features/binary/out/go/smoke
.PHONY: fuzz-binary
fuzz-binary:
	@status=0; for seed in $(PROGEN_SEEDS); do \
	  echo "fuzz-binary: TestBinReaders seed $$seed"; \
	  systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local \
	    CANON_REQUIRE_CXX=1 CANON_REQUIRE_CC=1 CANON_REQUIRE_TS=1 go test -count=1 -timeout 0 -v \
	    -run '^TestBinReaders$$' ./internal/testkit/progen -progen.n $(FUZZ_BINARY_N) -progen.seed $$seed || status=1; \
	done; \
	$(MAKE) --no-print-directory fuzz-bin-reader FUZZ_BIN_READER_TIME=$(FUZZ_BINARY_TIME) || status=1; \
	$(MAKE) --no-print-directory fuzz-c-reader FUZZ_TIME=$(FUZZ_BINARY_TIME) || status=1; \
	$(MAKE) --no-print-directory fuzz-open-binary FUZZ_TIME=$(FUZZ_BINARY_TIME) || status=1; \
	$(MAKE) --no-print-directory ppc-c-reader || status=1; \
	echo "fuzz-binary: the corpora through the five-way differential"; \
	systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local \
	  CANON_REQUIRE_CXX=1 CANON_REQUIRE_CC=1 CANON_REQUIRE_TS=1 go test -count=1 -timeout 0 -v -run '^TestBinCorpora$$' ./internal/testkit/progen \
	  -progen.bincorpus "$(CURDIR)/$(BIN_READER_KEEP):$(CURDIR)/$(C_READER_KEEP)" \
	  -progen.opencorpus "$(CURDIR)/$(BINARY_FUZZ_KEEP)/FuzzOpenBinary:$$(go env GOCACHE)/fuzz/$(FUZZ_OPEN_PKG)/FuzzOpenBinary" \
	  || status=1; \
	exit $$status

# ADR-0031 §9.2 BE-RUN, a release gate (run by fuzz-binary, release phase B): the generated C reader on a big-endian
# processor. internal/testkit/ppc interprets the reader that clang and ld.lld build for powerpc, at -O0, -O2 and -Os with
# the large and the small checksum table, over every request set of the data fixtures, hostile files and mutants
# included, and over the acceptance package's example program: each run prints what the x86-64 build prints, byte for
# byte, and each of the planted host-order reads changes that. `make check` runs a directed subset at -O2.
.PHONY: ppc-c-reader
ppc-c-reader:
	systemd-run --user --scope -q -p MemoryMax=6G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=/var/tmp CANON_REQUIRE_CC=1 \
	  CANON_PPC_ALL=1 go test -count=1 -timeout 0 -v -run 'BigEndian' ./internal/gen/c ./internal/testkit/golden

# `bench` is `bench-check`, `bench-scale`, `bench-conform`, `bench-binary` and `bench-c-mem`, all opt-in and too heavy for `make check`
# (`TestCheckClean` there runs at the PR size, 1,000). The NFR-01 time and memory targets are
# measured by `bench-edit` below (§7.6).
# bench-check: a zero-findings check of the benchmark project at its default 7,000-entry size
# (IMPLEMENTATION-PLAN.md §7.6), capped like progen-nightly above.
# bench-scale (DECISIONS 441; a report, never a gate): the benchmark project at BENCH_SCALES times
# BENCH_UNIT_N entries (1x is Resource's source bytes), one cold `canon check -q` per size in a
# fresh process, its wall time and peak RSS printed and appended to BENCH_SCALE_OUT, one TSV line
# per size (scale, entries, files, lines, bytes, status, seconds, RSS bytes). One cap for the run,
# BENCH_SCALE_CAP, and OOMPolicy=continue so an OOM kill of the check is recorded (status `killed`,
# RSS the cap, larger sizes skipped) and does not stop `go test`. An empty BENCH_SCALES skips it.
BENCH_SCALES    ?= 1 3 5
BENCH_UNIT_N    ?= 15000
BENCH_SCALE_CAP ?= 12G
BENCH_SCALE_OUT ?= /var/tmp/canon-bench-scale.tsv
.PHONY: bench bench-check bench-scale
bench: bench-check bench-scale bench-conform bench-binary bench-c-mem

bench-check:
	systemd-run --user --scope -q -p MemoryMax=6G env GOTOOLCHAIN=local go test -count=1 -timeout 0 \
	  -run TestCheckCleanDefaultN -v ./internal/testkit/cmd/benchgen -benchgen.full

bench-scale:
	systemd-run --user --scope -q -p MemoryMax=$(BENCH_SCALE_CAP) -p MemorySwapMax=0 -p OOMPolicy=continue env GOTOOLCHAIN=local TMPDIR=/var/tmp \
	  go test -count=1 -timeout 0 -run '^TestBenchScale$$' -v ./internal/testkit/cmd/benchgen \
	  -benchgen.scales '$(BENCH_SCALES)' -benchgen.unit $(BENCH_UNIT_N) -benchgen.scaleout $(BENCH_SCALE_OUT)

# bench-conform (ADR-0027 §13.4; a report, gated only on every target compiling and passing): one
# translated function with BENCH_CONFORM_N captured test calls, without and with 200 receivers
# (internal/testkit/cmd/vectorgen), through `canon check`, `test` and `build`, then the Go, C++
# (g++, clang++ at -O2) and TypeScript (tsc 5.0, node) conformance files compiled and run. It
# prints vectors, file sizes, wall times and the peak RSS of the largest process. Opt-in, one 3G cap.
BENCH_CONFORM_N     ?= 5000
BENCH_CONFORM_RECVS ?= 0 200
.PHONY: bench-conform
bench-conform: export CANON_REQUIRE_CXX=1
bench-conform: export CANON_REQUIRE_TS=1
bench-conform:
	systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=/var/tmp \
	  go test -count=1 -timeout 0 -run '^TestBenchConform$$' -v ./internal/testkit/cmd/vectorgen \
	  -vectorgen.n $(BENCH_CONFORM_N) -vectorgen.recvs '$(BENCH_CONFORM_RECVS)'

# bench-binary (ADR-0028 §10.4, D-BINBENCH; IMPLEMENTATION-PLAN.md §7.6; a release gate, unlike bench-scale: any miss
# exits 1 and blocks the tag): the binary data bench, B1-B8 per target at BENCH_BINARY_SCALES times 7,696 rows (the 1x
# project goes through `canon build`, larger sizes through the build's writers), the generated Go, C++ (g++, clang++ at -O2)
# and TypeScript (node) readers against the `types` decoders of the same value's JSON text, and the generated C reader
# (gcc, clang at -O2; ADR-0031 §5.5) against the C++ readers and its own bounds. It prints the machine, the sizes, CPU
# times, allocations, peak memory and each ratio beside its bound; a ratio of CPU times past its bound, and C-row, has both
# sides measured again, up to three rounds 30 s apart (DECISIONS 794). It then runs the package's -datagen.standin tests,
# which prove that a slower or an allocating reader misses; either part failing fails the target. Opt-in, one 3G cap each.
BENCH_BINARY_SCALES ?= 1 10 100
.PHONY: bench-binary
bench-binary: export CANON_REQUIRE_CXX=1
bench-binary: export CANON_REQUIRE_TS=1
bench-binary: export CANON_REQUIRE_CC=1
bench-binary:
	systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=/var/tmp \
	  go test -count=1 -timeout 0 -run '^TestBenchBinary$$' -v ./internal/testkit/cmd/datagen \
	  -datagen.scales '$(BENCH_BINARY_SCALES)'; bench=$$?; \
	systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=/var/tmp \
	  go test -count=1 -timeout 0 -run 'OnStandIn$$|^TestCPlantedRead$$' -v ./internal/testkit/cmd/datagen \
	  -datagen.standin; standin=$$?; \
	echo "bench-binary: the bench exits $$bench, the stand-in tests $$standin"; \
	test $$bench -eq 0 && test $$standin -eq 0

# bench-c-mem (ADR-0030 §7.7, D-CMEMGATE; IMPLEMENTATION-PLAN.md §7.6 CM-01 to CM-07; a release gate: any miss exits 1
# and blocks the tag): the binary bench's table under `emit c { mode: baked }` at BENCH_CMEM_SCALES times 7,696 rows, the
# data object's .rodata (gcc -Os x86-64, clang -Os Cortex-M4) against benchkit's packed lower bound, no writable section
# and no relocation, no allocation, and the CPU of reading every row; at 1x the generated code's size against its bounds.
# CM-07 (at every run, 1x by construction): the C binary runtime and the table's `mode: data` reader at -Os on both targets,
# no writable section, no relocation, no undefined symbol outside CODEGEN.md CBR-13's set, and .text and .rodata, each apart,
# at most 1.25 x its recorded figure; its planted regressions run with it.
# 100x runs on request, BENCH_CMEM_SCALES='1 10 100' (DECISIONS 766: reported, not gated; its generation alone passes the
# cap). Opt-in, one 3G cap.
BENCH_CMEM_SCALES ?= 1 10
.PHONY: bench-c-mem
bench-c-mem: export CANON_REQUIRE_CC=1
bench-c-mem:
	systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=/var/tmp \
	  go test -count=1 -timeout 0 -run '^TestBenchCMem$$' -v ./internal/testkit/benchkit/cmem \
	  -cmem.scales '$(BENCH_CMEM_SCALES)'

# Project-size report: git-tracked code lines, blanks and comments excluded (tools/scope.sh).
scope:
	@bash tools/scope.sh

# IMPLEMENTATION-PLAN.md §6 M4 item 6 at its stated length: the stress test for STRESS_TIME,
# capped like `bench`.
STRESS_TIME ?= 60s
.PHONY: stress
stress:
	systemd-run --user --scope -q -p MemoryMax=3G env GOTOOLCHAIN=local TMPDIR=/var/tmp go test -race -count=1 -timeout 0 \
	  -run '^TestStress$$' -v ./api -stress.duration $(STRESS_TIME)

# IMPLEMENTATION-PLAN.md §6 M4 item 3, §7.7: the minimal-write fuzz (API.md M6) for
# FUZZ_EDIT_TIME on every example and on a benchmark project of FUZZ_EDIT_BENCH_N entries
# (0: the examples alone); benchgen writes canonical JSON sources (FMT-02, DECISIONS 12). Opt-in;
# the whole run (benchgen, the fuzz and its FUZZ_EDIT_WORKERS workers) under one 6G cap.
# The corpus is the seeds and testdata/fuzz alone, in a fuzz cache of the run: the user cache
# grows with every run and is all replayed as baseline first. No minimizing: past its time Go
# kills and restarts the worker, which reopens the benchmark (log-2026-09-29 M4 P20).
# §7.6, no silent pass: fuzz-edit-judge fails unless baseline coverage completes and the
# coordinator seeded (and, with the benchmark, proved its seeds); then per minute fuzzed at least
# FUZZ_EDIT_MIN_EXECS inputs must run past baseline and each project get FUZZ_EDIT_MIN_APPLIED
# edits applied past its seeds (the -edit.tally file), Set, Add and Remove each at least once
# on the benchmark. The floors are 11-14% of the execs and 15-19% of the benchmark's edits two
# 10-minute runs gave on a 24-core host at load 7-24.
FUZZ_EDIT_TIME        ?= 10m
FUZZ_EDIT_BENCH_N     ?= 7000
FUZZ_EDIT_WORKERS     ?= 2
FUZZ_EDIT_MIN_EXECS   ?= 2000
FUZZ_EDIT_MIN_APPLIED ?= 200
.PHONY: fuzz-edit fuzz-edit-judge
fuzz-edit:
	systemd-run --user --scope -q -p MemoryMax=6G env GOTOOLCHAIN=local TMPDIR=/var/tmp \
	  N=$(FUZZ_EDIT_BENCH_N) T=$(FUZZ_EDIT_TIME) W=$(FUZZ_EDIT_WORKERS) bash -c '\
	  set -o pipefail; \
	  dir=$$(mktemp -d /var/tmp/canon-fuzz-edit-XXXXXX); trap "rm -rf \"$$dir\"" EXIT; bench=""; \
	  if [ "$$N" != 0 ]; then \
	    go run ./internal/testkit/cmd/benchgen -seed 1 -n "$$N" -out "$$dir/bench" || exit 1; \
	    bench="-edit.bench=$$dir/bench"; \
	  fi; \
	  go test -v -count=1 -timeout 0 -run "^$$" -fuzz "^FuzzMinimalWriteAll$$" -fuzztime "$$T" -fuzzminimizetime 0 \
	    -parallel "$$W" ./internal/edit $$bench -edit.tally="$$dir/tally" -test.fuzzcachedir="$$dir/cache" 2>&1 | tee "$$dir/log" || exit 1; \
	  $(MAKE) --no-print-directory fuzz-edit-judge FUZZ_EDIT_LOG="$$dir/log" FUZZ_EDIT_TALLY="$$dir/tally"'

# Judges a fuzz-edit run from its go test log and tally, both named: a run kept aside, or a mock.
fuzz-edit-judge:
	@N=$(FUZZ_EDIT_BENCH_N) LOG="$(FUZZ_EDIT_LOG)" TALLY="$(FUZZ_EDIT_TALLY)" \
	  MIN_EXECS=$(FUZZ_EDIT_MIN_EXECS) MIN_APPLIED=$(FUZZ_EDIT_MIN_APPLIED) bash -c '\
	  fail() { echo "fuzz-edit: FAIL: $$*"; exit 1; }; \
	  projects=examples; [ "$$N" = 0 ] || projects="examples bench"; \
	  base=$$(sed -n "s/^fuzz: .*: \([0-9]*\)\/[0-9]* completed, now fuzzing.*/\1/p" "$$LOG"); \
	  [ -n "$$base" ] || fail "baseline coverage never completed"; \
	  [ "$$N" = 0 ] || grep -q "benchmark seeds applied by operation" "$$LOG" || fail "the benchmark seeds were never proved"; \
	  last=$$(grep "^fuzz: elapsed: .*, execs: " "$$LOG" | tail -n 1); \
	  el=$$(echo "$$last" | sed -n "s/^fuzz: elapsed: \([^,]*\),.*/\1/p"); \
	  echo "$$el" | grep -qx "\([0-9][0-9]*h\)\{0,1\}\([0-9][0-9]*m\)\{0,1\}[0-9][0-9]*\(\.[0-9]*\)\{0,1\}s" \
	    || fail "cannot read the elapsed time \"$$el\""; \
	  h=$$(echo "$$el" | sed -n "s/^\([0-9]*\)h.*/\1/p"); \
	  m=$$(echo "$$el" | sed -n "s/^\([0-9]*h\)\{0,1\}\([0-9]*\)m.*/\2/p"); \
	  s=$$(echo "$$el" | sed -n "s/^\(.*[hm]\)\{0,1\}\([0-9]*\)\(\.[0-9]*\)\{0,1\}s$$/\2/p"); \
	  secs=$$(( $${h:-0} * 3600 + $${m:-0} * 60 + $${s:-0} )); \
	  [ "$$secs" -gt 0 ] || fail "cannot read the elapsed time \"$$el\": no second fuzzed"; \
	  execs=$$(echo "$$last" | sed -n "s/.*, execs: \([0-9]*\) .*/\1/p"); \
	  new=$$(echo "$$last" | sed -n "s/.*new interesting: \([0-9]*\) .*/\1/p"); \
	  floor() { local f=$$(( $$1 * secs / 60 )); echo $$(( f > 0 ? f : 1 )); }; \
	  count() { local c; c=$$(grep -c -x "$$1" "$$TALLY" 2>/dev/null); echo "$${c:-0}"; }; \
	  seeded=$$(count "[a-z]* seed [A-Za-z]*"); extra=$$(( base > seeded ? base - seeded : 0 )); \
	  fuzzed() { echo $$(( $$(count "$$1 applied $$2") - $$(count "$$1 seed $$2") - extra )); }; \
	  past=$$(( $${execs:-0} - base )); want=$$(floor "$$MIN_EXECS"); \
	  echo "fuzz-edit: $$el fuzzed; baseline $$base inputs; $$past execs past it (floor $$want); $${new:-0} new interesting"; \
	  [ "$$past" -ge "$$want" ] || fail "$$past execs past baseline, under $$want"; \
	  want=$$(floor "$$MIN_APPLIED"); \
	  for p in $$projects; do \
	    [ "$$(count "$$p seed [A-Za-z]*")" -gt 0 ] || fail "$$p: no seed tallied, the coordinator did not seed"; \
	    n=$$(fuzzed "$$p" "[A-Za-z]*"); \
	    echo "fuzz-edit: $$p: $$n edits applied past the seeds (floor $$want)"; \
	    [ "$$n" -ge "$$want" ] || fail "$$p: $$n edits applied past the seeds, under $$want"; \
	  done; \
	  [ "$$N" = 0 ] || for k in Set Add Remove; do \
	    n=$$(fuzzed bench "$$k"); echo "fuzz-edit: bench: $$n $$k applied past the seeds"; \
	    [ "$$n" -gt 0 ] || fail "bench: no $$k applied past the seeds"; \
	  done'

# ADR-0027 §15.2 (DECISIONS 548), IMPLEMENTATION-PLAN.md §7.7: libFuzzer, under ASan and UBSan (-fno-sanitize-recover:
# a report ends the worker), on the C++ reader differential of TestReaderMatchesV020 (v0.2.0's reader against this
# compiler's). Opt-in: a release step, 10 minutes with FUZZ_READER_JOBS workers under a 6G cap. It requires clang's
# -fsanitize=fuzzer (CANON_REQUIRE_CXX=1: a missing piece fails, it never skips). The run keeps its seeds, corpus,
# artifacts and fuzz-<n>.log in one directory of /var/tmp, removed on success and kept, with its path printed, on
# failure. fuzz-reader-judge reads it, no silent pass: it fails on a crash, timeout, oom, leak or slow-unit artifact (a
# difference traps), on an "ERROR: " or UBSan report in a log, on a log count other than FUZZ_READER_JOBS, on a worker
# without final statistics or under FUZZ_READER_MIN_EXECS inputs a second, or on a worker that found no new coverage
# past its seeds (a NEW line after INITED, or a higher cov at DONE than at INITED).
FUZZ_READER_TIME      ?= 10m
FUZZ_READER_JOBS      ?= 2
FUZZ_READER_MIN_EXECS ?= 1000
.PHONY: fuzz-reader fuzz-reader-judge
fuzz-reader:
	systemd-run --user --scope -q -p MemoryMax=6G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=/var/tmp CANON_REQUIRE_CXX=1 \
	  T=$(FUZZ_READER_TIME) J=$(FUZZ_READER_JOBS) bash -c '\
	  set -o pipefail; \
	  dir=$$(mktemp -d /var/tmp/canon-fuzz-reader-XXXXXX); \
	  go test -v -count=1 -timeout 0 -run "^TestReaderLibFuzzer$$" ./internal/gen/cpp \
	    -reader.libfuzz="$$T" -reader.jobs="$$J" -reader.dir="$$dir" 2>&1 | tee "$$dir/log"; rc=$$?; \
	  [ "$$rc" -ne 0 ] || { $(MAKE) --no-print-directory fuzz-reader-judge FUZZ_READER_DIR="$$dir"; rc=$$?; }; \
	  if [ "$$rc" -eq 0 ]; then rm -rf "$$dir"; exit 0; fi; \
	  echo "fuzz-reader: FAILED; the run is kept in $$dir"; ls "$$dir" | grep -E "^(crash|timeout|oom|leak|slow-unit)-"; exit "$$rc"'

# Judges a fuzz-reader run from its directory: a run kept aside, or a mock.
fuzz-reader-judge:
	@DIR="$(FUZZ_READER_DIR)" JOBS=$(FUZZ_READER_JOBS) MIN_EXECS=$(FUZZ_READER_MIN_EXECS) bash -c '\
	  fail() { echo "fuzz-reader: FAIL: $$*"; exit 1; }; \
	  [ -d "$$DIR" ] || fail "no run directory \"$$DIR\""; \
	  bad=$$(ls "$$DIR" | grep -E "^(crash|timeout|oom|leak|slow-unit)-" | head -n 1); \
	  [ -z "$$bad" ] || fail "artifact $$bad: a difference, a sanitizer report or a hang"; \
	  logs=$$(ls "$$DIR"/fuzz-*.log 2>/dev/null); \
	  [ "$$JOBS" -ge 1 ] 2>/dev/null || fail "FUZZ_READER_JOBS=$$JOBS: want a count of at least 1"; \
	  [ -n "$$logs" ] || fail "no fuzz-<n>.log: the fuzzer never ran"; \
	  [ "$$(echo $$logs | wc -w)" -eq "$$JOBS" ] || fail "$$(echo $$logs | wc -w) fuzz-<n>.log files, want $$JOBS"; \
	  for l in $$logs; do \
	    n=$$(basename $$l); \
	    grep -q -E "ERROR: |runtime error: |SUMMARY: UndefinedBehaviorSanitizer" "$$l" \
	      && fail "$$n: $$(grep -m 1 -E "ERROR: |runtime error: |SUMMARY: UndefinedBehaviorSanitizer" "$$l")"; \
	    rate=$$(sed -n "s/^stat::average_exec_per_sec: *//p" "$$l" | tail -n 1); \
	    runs=$$(sed -n "s/^stat::number_of_executed_units: *//p" "$$l" | tail -n 1); \
	    [ -n "$$rate" ] || fail "$$n: no final statistics, the worker did not finish"; \
	    echo "fuzz-reader: $$n: $$runs inputs, $$rate inputs/s (floor $$MIN_EXECS); $$(uptime | sed "s/.*load average/load average/")"; \
	    [ "$$rate" -ge "$$MIN_EXECS" ] || fail "$$n: $$rate inputs/s, under $$MIN_EXECS"; \
	    new=$$(awk "/^#[0-9]+[ \t]+INITED/ {f=1; next} f && /^#[0-9]+[ \t]+NEW / {k++} END {print k+0}" "$$l"); \
	    c0=$$(sed -n "s/^#[0-9]*[[:space:]]*INITED cov: \([0-9]*\).*/\1/p" "$$l" | head -n 1); \
	    c1=$$(sed -n "s/^#[0-9]*[[:space:]]*DONE *cov: \([0-9]*\).*/\1/p" "$$l" | tail -n 1); \
	    echo "fuzz-reader: $$n: $$new NEW units after INITED; cov $${c0:-?} -> $${c1:-?}"; \
	    [ "$$new" -gt 0 ] || { [ -n "$$c0" ] && [ -n "$$c1" ] && [ "$$c1" -gt "$$c0" ]; } \
	      || fail "$$n: no new coverage past the seeds: the fuzzer never left them"; \
	  done'

# ADR-0028 §9.7 (FUZZ-BIN-READER): fuzz-reader's run on the acceptance package's generated C++ binary reader
# (examples/features/binary, data mode; internal/gen/cpp's TestBinReaderLibFuzzer): libFuzzer under ASan and UBSan,
# byte 0 of an input the value, the rest the file, seeded from the good files, the directed hostile files and the
# mutants (and the package's hostile set once it exists). The same judge reads the run (fuzz-reader-judge: an artifact,
# a sanitizer report, the execution floor, new coverage past the seeds), then the kept corpus is replayed
# through bindiff against binwire.Verdict (TestBinReaderReplay: a verdict that differs fails and names the file).
# Opt-in, 10 minutes with FUZZ_BIN_READER_JOBS workers under a 6G cap; a failed run is kept in /var/tmp, its path printed.
FUZZ_BIN_READER_TIME ?= 10m
FUZZ_BIN_READER_JOBS ?= 2
# Each run starts from the seeds only (the goldens, the hostile set, the mutants); its new units are merged into this
# directory with libFuzzer's -merge=1 when it ends (git-ignored), and `make fuzz-binary` replays it through the binary
# differential. Its format: byte 0 indexes the sorted value names of features.binary modulo their count, then the file,
# read as it is and resealed.
BIN_READER_KEEP := internal/gen/cpp/testdata/binfuzz/corpus
.PHONY: fuzz-bin-reader
fuzz-bin-reader:
	systemd-run --user --scope -q -p MemoryMax=6G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=/var/tmp CANON_REQUIRE_CXX=1 \
	  T=$(FUZZ_BIN_READER_TIME) J=$(FUZZ_BIN_READER_JOBS) bash -c '\
	  set -o pipefail; \
	  dir=$$(mktemp -d /var/tmp/canon-fuzz-bin-reader-XXXXXX); keep="$(CURDIR)/$(BIN_READER_KEEP)"; \
	  mkdir -p "$$keep"; \
	  go test -v -count=1 -timeout 0 -run "^TestBinReaderLibFuzzer$$" ./internal/gen/cpp \
	    -binfuzz.libfuzz="$$T" -binfuzz.jobs="$$J" -binfuzz.dir="$$dir" -binfuzz.keep="$$keep" 2>&1 | tee "$$dir/log"; rc=$$?; \
	  [ "$$rc" -ne 0 ] || { $(MAKE) --no-print-directory fuzz-reader-judge FUZZ_READER_DIR="$$dir" FUZZ_READER_JOBS="$$J"; rc=$$?; }; \
	  [ "$$rc" -ne 0 ] || { go test -v -count=1 -timeout 0 -run "^TestBinReaderReplay$$" ./internal/gen/cpp \
	    -binfuzz.replay="$$keep" 2>&1 | tee "$$dir/replay.log"; rc=$$?; }; \
	  [ "$$rc" -ne 0 ] || { rm -r "$$dir"; exit 0; }; \
	  echo "fuzz-bin-reader: FAILED; the run is kept in $$dir"; ls "$$dir" | grep -E "^(crash|timeout|oom|leak|slow-unit)-"; exit "$$rc"'

# ADR-0031 §5.3 (FUZZ-C-READER): fuzz-bin-reader's run on the acceptance package's generated C reader
# (internal/gen/c's TestCBinReaderLibFuzzer): libFuzzer under ASan and UBSan (alignment on), byte 0 of an input the value
# (modulo the sorted value names of features.binary) and, by the quotient, resealing, an odd address and a scratch four
# bytes short, the rest the file, seeded from the goldens, the hostile set, the mutants and the items table in three
# chunks. The judge is fuzz-reader-judge's; then the kept corpus is replayed against binwire.Verdict (TestCBinReaderReplay).
# Opt-in, 10 minutes (FUZZ_TIME) with FUZZ_C_READER_JOBS workers under a 6G cap; a failed run is kept in /var/tmp.
FUZZ_C_READER_JOBS ?= 2
# New units are merged into this directory when a run ends (git-ignored), and `make fuzz-binary` replays it through the
# five-way differential.
C_READER_KEEP := internal/gen/c/testdata/binfuzz/corpus
.PHONY: fuzz-c-reader
fuzz-c-reader:
	systemd-run --user --scope -q -p MemoryMax=6G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=/var/tmp CANON_REQUIRE_CC=1 \
	  T=$(FUZZ_TIME) J=$(FUZZ_C_READER_JOBS) bash -c '\
	  set -o pipefail; \
	  dir=$$(mktemp -d /var/tmp/canon-fuzz-c-reader-XXXXXX); keep="$(CURDIR)/$(C_READER_KEEP)"; \
	  mkdir -p "$$keep"; \
	  go test -v -count=1 -timeout 0 -run "^TestCBinReaderLibFuzzer$$" ./internal/gen/c \
	    -binfuzz.libfuzz="$$T" -binfuzz.jobs="$$J" -binfuzz.dir="$$dir" -binfuzz.keep="$$keep" 2>&1 | tee "$$dir/log"; rc=$$?; \
	  [ "$$rc" -ne 0 ] || { $(MAKE) --no-print-directory fuzz-reader-judge FUZZ_READER_DIR="$$dir" FUZZ_READER_JOBS="$$J"; rc=$$?; }; \
	  [ "$$rc" -ne 0 ] || { go test -v -count=1 -timeout 0 -run "^TestCBinReaderReplay$$" ./internal/gen/c \
	    -binfuzz.replay="$$keep" 2>&1 | tee "$$dir/replay.log"; rc=$$?; }; \
	  [ "$$rc" -ne 0 ] || { rm -r "$$dir"; exit 0; }; \
	  echo "fuzz-c-reader: FAILED; the run is kept in $$dir"; ls "$$dir" | grep -E "^(crash|timeout|oom|leak|slow-unit)-"; exit "$$rc"'

# IMPLEMENTATION-PLAN.md §6 M4 item 4, §7.6: NFR-01 on a benchmark project of BENCH_EDIT_N
# entries and on the examples, printed with the machine. Gated: cold check and its RSS per
# project, Edit and refresh p95, view model size; the warm check and the Evaluate p95 are
# reported, not gated (log M4 U7b; DECISIONS 382, 441). Opt-in, not part of `check`.
BENCH_EDIT_N ?= 7000
.PHONY: bench-edit
bench-edit:
	systemd-run --user --scope -q -p MemoryMax=6G env GOTOOLCHAIN=local TMPDIR=/var/tmp go test -count=1 -timeout 0 \
	  -run '^TestBenchEdit$$' -v ./internal/testkit/cmd/benchgen -benchgen.edit $(BENCH_EDIT_N)

# IMPLEMENTATION-PLAN.md §6 M5: diagnostics for an edited entry file of the benchmark project
# published within 500 ms of the last change (p95, debounce included). Opt-in, not part of `check`.
.PHONY: bench-lsp
bench-lsp:
	systemd-run --user --scope -q -p MemoryMax=6G env GOTOOLCHAIN=local TMPDIR=/var/tmp go test -count=1 -timeout 0 \
	  -run '^TestLatency$$' -v ./internal/lsp -lsp.bench $(BENCH_EDIT_N)

# DECISIONS 276, CLI.md §7: `make dist VERSION=v0.2.0` builds the release archives of linux/amd64,
# linux/arm64, darwin/amd64, darwin/arm64 (.tar.gz) and windows/amd64 (.zip with canon.exe; DECISIONS 325) into dist/ (git-ignored), with the version (the tag without its "v") set at link
# time (the commit is the binary's VCS stamp, API.md T3, hence the clean-tree rule), and
# dist/checksums.txt. The archives are reproducible: sorted, owner 0, fixed mode, the commit's
# time, gzip -n; the zip: files touched to that time, sorted, zip -X. A LICENSE file joins README.md when one exists. `make tag VERSION=v0.2.0` makes
# the annotated tag on a clean main and never pushes it. VERSION is untrusted text: recipes read
# "$$VERSION" from the environment, never "$(VERSION)" (make would expand it), and a "$" in it is
# refused before anything expands it, and it must be one line. (A VERSION:= on the command line is
# expanded by make itself: the caller's own risk.)
VERSION    ?=
export VERSION
VERSION_RE := ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$$
DIST_TARGETS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64
BUILD_PKG  := github.com/fantasim/canonlang/internal/build
.PHONY: dist tag
dist:
	@[ "$$(printf '%s\n' "$$VERSION" | wc -l)" -eq 1 ] && printf '%s\n' "$$VERSION" | grep -Eq '$(VERSION_RE)' || { echo "dist: VERSION=vX.Y.Z[-suffix] is required"; exit 1; }
	@[ -z "$$(git status --porcelain)" ] || { echo "dist: the working tree is not clean (untracked files included)"; exit 1; }
	@set -e; v="$$VERSION"; v="$${v#v}"; when="$$(git log -1 --format=%ct)"; rm -rf dist; mkdir -p dist; \
	for target in $(DIST_TARGETS); do \
	  os="$${target%/*}"; arch="$${target#*/}"; exe=canon; [ "$$os" != windows ] || exe=canon.exe; \
	  name="canon_$${v}_$${os}_$${arch}"; stage="dist/$$name"; mkdir -p "$$stage"; \
	  GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath \
	    -ldflags "-s -w -X $(BUILD_PKG).CompilerVersion=$$v" -o "$$stage/$$exe" ./cmd/canon; \
	  cp README.md "$$stage/"; if [ -f LICENSE ]; then cp LICENSE "$$stage/"; fi; \
	  if [ "$$os" = windows ]; then \
	    chmod 755 "$$stage/$$exe"; chmod 644 "$$stage"/README.md; if [ -f "$$stage/LICENSE" ]; then chmod 644 "$$stage/LICENSE"; fi; \
	    find "$$stage" -exec touch -d "@$$when" {} +; \
	    (cd "$$stage" && find . -type f | LC_ALL=C sort | sed 's|^\./||' | TZ=UTC zip -X -q -9 "../$$name.zip" -@); \
	  else \
	    tar --sort=name --mtime="@$$when" --owner=0 --group=0 --numeric-owner --mode=u=rwX,go=rX \
	      -cf - -C "$$stage" . | gzip -n > "dist/$$name.tar.gz"; \
	  fi; rm -rf "$$stage"; \
	done; \
	cd dist && sha256sum ./*.tar.gz ./*.zip | sed 's| \./| |' > checksums.txt

tag:
	@[ "$$(printf '%s\n' "$$VERSION" | wc -l)" -eq 1 ] && printf '%s\n' "$$VERSION" | grep -Eq '$(VERSION_RE)' || { echo "tag: VERSION=vX.Y.Z[-suffix] is required"; exit 1; }
	@[ "$$(git rev-parse --abbrev-ref HEAD)" = main ] || { echo "tag: not on main"; exit 1; }
	@[ -z "$$(git status --porcelain)" ] || { echo "tag: the working tree is not clean"; exit 1; }
	git tag -a "$$VERSION" -m "canon $$VERSION"
	@echo "tagged $$VERSION; publish the release with: git push origin $$VERSION"

# Installs the canon binary into $(go env GOPATH)/bin and the VS Code extension (highlighting and
# `canon lsp`), pointing it at that binary. The extension is packaged from a copy under /var/tmp so
# no node_modules lands in the tree. Re-run after pulling compiler changes.
VSCODE_STAGE := /var/tmp/canon-vscode
.PHONY: install
install:
	GOTOOLCHAIN=local go install ./cmd/canon
	rm -rf $(VSCODE_STAGE) && cp -r editors/vscode $(VSCODE_STAGE)
	cd $(VSCODE_STAGE) && npm install --silent && npx vsce package --allow-missing-repository --skip-license -o canon.vsix
	code --install-extension $(VSCODE_STAGE)/canon.vsix --force
	@echo "installed: $$(go env GOPATH)/bin/canon; in VS Code set canon.server.path to it unless that directory is on PATH, then reload the window"
