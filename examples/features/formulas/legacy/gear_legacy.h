// The six legacy formulas of a gear item, as the C++ client computes them: every product and
// quotient of a `float` is a binary32 operation, and `(int)` truncates. Written once, here, and
// printed by capture.cpp; gear.canon translates them. Names are generic on purpose.
#ifndef GEAR_LEGACY_H
#define GEAR_LEGACY_H

#include <cmath>
#include <cstdint>
#include <cstdio>
#include <optional>
#include <string>

namespace legacy {

enum Slot { Weapon, Helmet, Armor, Gloves, Boots, Shield };

// The percent an upgrade level adds, for a weapon and for the other slots (level 0..10).
inline const int kUpgradeWeapon[11] = {0, 2, 4, 6, 8, 10, 13, 16, 19, 21, 24};
inline const int kUpgradeOther[11] = {0, 2, 4, 6, 8, 10, 12, 14, 16, 18, 20};
inline const float kRarityRate[5] = {1.0f, 1.1f, 1.2f, 1.35f, 1.5f};
inline const float kAscensionRate[6] = {1.05f, 1.1f, 1.15f, 1.2f, 1.3f, 1.5f};
inline const double kUpgradeExponent = 1.2;

struct Instance {
  int attackLow;
  int attackHigh;
  int slot;
  int upgrade;
  int rarity;
  int ascension;
  int flags;
};

// 1. The multiplier of an upgrade level: an expired item (flag bit 0) is 0, level 0 is 1.
inline float upgradeMultiplier(int flags, int slot, int upgrade) {
  if ((flags & 1) != 0) return 0.0f;
  if (upgrade == 0) return 1.0f;
  int pct = slot == Weapon ? kUpgradeWeapon[upgrade] : kUpgradeOther[upgrade];
  return 1.0f * (float)(100 + pct) / 100.0f;
}

// The flat attack an upgrade level adds: the exponent is applied once, truncated.
inline int upgradeFlat(int level) { return (int)std::pow((double)level, kUpgradeExponent); }

// 2. The attack range's low end: the upgrade multiplier, then a weapon's ascension or rarity.
inline int attackAfter(const Instance& g, int base) {
  int n = (int)(base * upgradeMultiplier(g.flags, g.slot, g.upgrade));
  if (g.slot == Weapon) {
    if (g.ascension > 0) {
      n = (int)(n * kAscensionRate[g.ascension - 1]);
    } else if (g.rarity > 0) {
      n = (int)(n * kRarityRate[g.rarity]);
    }
  }
  return n + upgradeFlat(g.upgrade);
}

// 3. An effect scaled by a percent, rounded half away from zero; effect 0 and -1 pass.
inline int scaleEffect(int value, int effect) {
  if (effect == 0 || value == -1) return value;
  int scaled = value * (100 + effect);
  return (scaled + (scaled >= 0 ? 50 : -50)) / 100;
}

// 4. The required level: 0xFFFFFFFF is no limit, world ranks 1001..1010 are kept, the rest is
// lowered by the cut (0, -5, -10) and never below 0.
inline std::optional<int> requiredLevel(uint32_t limit, int cut) {
  if (limit == 0xFFFFFFFFu) return std::nullopt;
  if (limit >= 1001) return (int)limit;
  int down = cut == 1 ? -5 : cut == 2 ? -10 : 0;
  int level = (int)limit + down;
  return level < 0 ? 0 : level;
}

// 5. The price of an upgraded item: every operation on a `float`.
inline int64_t upgradedPrice(uint32_t price, int upgrade) {
  if (upgrade == 0) return price;
  float p = (float)price;
  return (int64_t)(p + p * (0.1f + (float)(upgrade * upgrade) / 18.0f));
}

// 6. The pet experience text: "MAX" from 99.99 percent, else two decimals.
inline std::string expText(int64_t exp, int64_t maxExp) {
  float pct = (float)(exp * 10000 / maxExp) / 100.0f;
  if (pct >= 99.99f) return "MAX";
  char buf[32];
  std::snprintf(buf, sizeof buf, "%.2f%%", (double)pct);
  return buf;
}

}  // namespace legacy

#endif
