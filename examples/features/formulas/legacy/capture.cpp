// Prints captured.canon: the legacy formulas' answers on edge inputs plus a fixed 64-bit LCG
// (Knuth's MMIX constants), so the output is the same on every run and every machine.
// Build at -O2 -ffp-contract=off (a contracting build fuses the raw float expressions):
//   c++ -std=c++17 -O2 -ffp-contract=off capture.cpp -o capture && ./capture > ../captured.canon
// TestFormulasCapturedFromLegacy does exactly this and compares.
#include <algorithm>
#include <cstdint>
#include <cstdio>
#include <string>
#include <vector>

#include "gear_legacy.h"

namespace {

const int kVectors = 40;

// The LCG: the high bits are the random ones.
struct Lcg {
  uint64_t state = 0x9E3779B97F4A7C15ull;
  uint64_t next() {
    state = state * 6364136223846793005ull + 1442695040888963407ull;
    return state >> 11;
  }
  // A value in lo..hi, both included.
  int64_t in(int64_t lo, int64_t hi) { return lo + (int64_t)(next() % (uint64_t)(hi - lo + 1)); }
};

const char* const kSlot[] = {"weapon", "helmet", "armor", "gloves", "boots", "shield"};
const char* const kRarity[] = {"common", "fine", "rare", "epic", "mythic"};
const char* const kCut[] = {"whole", "minus5", "minus10"};

// A float as a Canon literal: nine significant digits read back as the same binary32.
std::string flt(float v) {
  char buf[32];
  std::snprintf(buf, sizeof buf, "%.9g", (double)v);
  std::string s = buf;
  if (s.find_first_of(".e") == std::string::npos) s += ".0";
  return s;
}

void open(const char* fn) { std::printf("\ntest \"%s matches the legacy client\" {\n", fn); }
void close() { std::printf("}\n"); }

void multiplier(Lcg& rng) {
  open("upgradeMultiplier");
  for (int i = 0; i < kVectors; i++) {
    int flags = i < 6 ? (i % 2) : (int)rng.in(0, 255);
    int slot = i < 12 ? i % 6 : (int)rng.in(0, 5);
    int upgrade = i < 11 ? i : (int)rng.in(0, 10);
    std::printf("  expect upgradeMultiplier(%d, %s, %d) == %s\n", flags, kSlot[slot], upgrade,
                flt(legacy::upgradeMultiplier(flags, slot, upgrade)).c_str());
  }
  close();
}

void flat() {
  open("upgradeFlat");
  for (int level = 0; level <= 10; level++) {
    std::printf("  expect upgradeFlat(%d) == %d\n", level, legacy::upgradeFlat(level));
  }
  close();
}

void rates() {
  open("rarityRate");
  for (int r = 0; r < 5; r++) {
    std::printf("  expect rarityRate(%s) == %s\n", kRarity[r], flt(legacy::kRarityRate[r]).c_str());
  }
  close();
  open("ascensionRate");
  for (int level = 1; level <= 6; level++) {
    std::printf("  expect ascensionRate(%d) == %s\n", level, flt(legacy::kAscensionRate[level - 1]).c_str());
  }
  close();
}

void attack(Lcg& rng) {
  open("attackAfter");
  const int bases[] = {0, 1, 20, 25, 100, 999, 1000000};
  for (int i = 0; i < kVectors; i++) {
    legacy::Instance g{};
    int base = i < 7 ? bases[i] : (int)rng.in(0, 1000000);
    g.attackLow = i < 7 ? 20 : (int)rng.in(0, 1000000);
    g.attackHigh = std::min(g.attackLow + (int)rng.in(0, 1000), 1000000);
    g.slot = i % 3 == 2 ? (int)rng.in(1, 5) : legacy::Weapon;
    g.upgrade = (int)rng.in(0, 10);
    g.rarity = (int)rng.in(0, 4);
    g.ascension = i % 4 == 1 ? (int)rng.in(1, 6) : 0;
    g.flags = i % 13 == 5 ? 1 : (int)rng.in(0, 254) & ~1;
    // The layout `canon fmt` gives a call this long, so captured.canon is a fixed point of it.
    std::printf(
        "  expect attackAfter(\n    {\n      attackLow: %d\n      attackHigh: %d\n      slot: %s\n"
        "      upgrade: %d\n      rarity: %s\n      ascension: %d\n      flags: %d\n    },\n"
        "    %d,\n  ) ==\n    %d\n",
        g.attackLow, g.attackHigh, kSlot[g.slot], g.upgrade, kRarity[g.rarity], g.ascension, g.flags, base,
        legacy::attackAfter(g, base));
  }
  close();
}

void scale(Lcg& rng) {
  open("scaleEffect");
  const int64_t edges[] = {0, 1, -1, 50, -50, 1234, -1234, 6000000, -6000000, 99, -99};
  for (int i = 0; i < kVectors; i++) {
    int64_t value = i < 11 ? edges[i] : rng.in(-6000000, 6000000);
    int effect = i < 6 ? (i % 3 == 0 ? 0 : i * 40) : (int)rng.in(0, 255);
    std::printf("  expect scaleEffect(%lld, %d) == %lld\n", (long long)value, effect,
                (long long)legacy::scaleEffect(value, effect));
  }
  close();
}

void required(Lcg& rng) {
  open("requiredLevel");
  const uint32_t edges[] = {0, 1, 5, 10, 11, 100, 999, 1000, 1001, 1005, 1010};
  for (int i = 0; i < kVectors; i++) {
    bool none = i % 10 == 9;
    uint32_t limit = none ? 0xFFFFFFFFu : i < 11 ? edges[i] : (uint32_t)rng.in(0, 1010);
    int cut = i < 11 ? i % 3 : (int)rng.in(0, 2);
    std::optional<int> r = legacy::requiredLevel(limit, cut);
    std::string arg = none ? "none" : std::to_string(limit);
    std::string res = r ? std::to_string(*r) : "none";
    std::printf("  expect requiredLevel(%s, %s) == %s\n", arg.c_str(), kCut[cut], res.c_str());
  }
  close();
}

void price(Lcg& rng) {
  open("upgradedPrice");
  const uint32_t edges[] = {0, 1, 45, 100, 16777215, 16777216, 16777217, 4294967294u};
  for (int i = 0; i < kVectors; i++) {
    uint32_t p = i < 8 ? edges[i] : (uint32_t)(rng.in(0, 4294967294ll) >> (i % 3 == 0 ? 0 : 12 + i % 12));
    int u = i < 8 ? (i == 2 ? 9 : 1 + i % 10) : (int)rng.in(0, 10);
    std::printf("  expect upgradedPrice(%u, %d) == %lld\n", p, u, (long long)legacy::upgradedPrice(p, u));
  }
  close();
}

void text(Lcg& rng) {
  open("expText");
  const int64_t big = 900000000000ll;
  for (int i = 0; i < kVectors; i++) {
    int64_t maxExp = i < 4 ? (i == 0 ? 1 : i == 1 ? 10000 : i == 2 ? big : 9999) : rng.in(1, i % 2 ? big : 1000000);
    int64_t exp = i < 4 ? (i == 3 ? 9998 : maxExp) : rng.in(0, maxExp);
    if (i >= 4 && i % 5 == 0) exp = maxExp - maxExp / 10000 * (i % 3);
    std::printf("  expect expText(%lld, %lld) == \"%s\"\n", (long long)exp, (long long)maxExp,
                legacy::expText(exp, maxExp).c_str());
  }
  close();
}

}  // namespace

int main() {
  Lcg rng;
  std::printf("// Printed by legacy/capture.cpp from legacy/gear_legacy.h: never edited by hand.\n");
  std::printf("// TestFormulasCapturedFromLegacy rebuilds it (-O2 -ffp-contract=off) and compares.\n");
  std::printf("package features.formulas\n");
  multiplier(rng);
  flat();
  rates();
  attack(rng);
  scale(rng);
  required(rng);
  price(rng);
  text(rng);
  return 0;
}
