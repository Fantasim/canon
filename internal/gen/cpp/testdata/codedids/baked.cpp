// CODEGEN.md §5.2, §5.3, §5.8-§5.10, §7.9 (DECISIONS 296, 619, 620): a baked coded id's underlying value is its code; every code from below the smallest to past the largest finds its member or none, through offset, direct and search, the ordinal agreeing with FromCode; ToWire, IsRetired, Get and FindByCode go through the ordinal; a keyed list keyed by a coded ref finds by code; a lookup over one, a template writing one (its key) and the defines (code order).
#include "bk/bk.gen.h"
#include "bk/bk.defines.gen.h"
#include <cstdint>
#include <cstdio>
#include <limits>
#include <optional>
#include <string>

namespace {
int failures = 0;
void check(bool ok, const char* what) {
    if (!ok) {
        std::printf("FAIL %s\n", what);
        ++failures;
    }
}

// Every code from lo to hi finds its member or none, the ordinal agreeing with FromCode, and every member round-trips.
template <class Id, class Code, std::size_t N>
void codes(const std::array<Id, N>& members, std::optional<Id> (*fromCode)(Code), std::size_t (*ofCode)(Code), Code lo, Code hi, const char* what) {
    std::size_t found = 0;
    for (Code c = lo;; ++c) {
        const std::optional<Id> id = fromCode(c);
        const std::size_t at = ofCode(c);
        if (id) {
            ++found;
            check(static_cast<Code>(*id) == c && at < N && members[at] == *id && cd::bk::ToPosition(*id) == at, what);
        } else {
            check(at == N, what);
        }
        if (c == hi) break;
    }
    check(found == N, what);
    for (std::size_t i = 0; i < N; ++i) {
        check(cd::bk::ToPosition(members[i]) == i && fromCode(static_cast<Code>(members[i])) == members[i], what);
        check(!cd::bk::ToWire(members[i]).empty(), what);
    }
}
}  // namespace

static_assert(static_cast<uint8_t>(cd::bk::BadgeId::champion) == 7, "the underlying value is the code");
static_assert(cd::bk::ToPosition(cd::bk::BadgeId::champion) == 0, "the position is the entry's");
static_assert(cd::bk::ToPosition(static_cast<cd::bk::BadgeId>(4)) == cd::bk::kBadgeIdMembers.size(), "a hole is the count");
static_assert(cd::bk::detail::BadgeIdOrdinalOfCode(3) == 3 && cd::bk::detail::BadgeIdOrdinalOfCode(8) == 4, "the ordinal of a raw code");
static_assert(cd::bk::FameOf(cd::bk::BadgeId::champion) == 5000, "a constexpr lookup over a coded id");
static_assert(BADGE_founder == 1 && BADGE_veteran == 2 && BADGE_pioneer == 3 && BADGE_champion == 7, "the defines are the codes");
static_assert(cd::bk::kVoidIdMembers.size() == 0 && cd::bk::detail::VoidIdOrdinalOfCode(0) == 0, "an empty id");

int main() {
    using namespace cd::bk;
    constexpr int64_t imin = std::numeric_limits<int64_t>::min();
    constexpr int64_t imax = std::numeric_limits<int64_t>::max();
    codes<BadgeId, uint8_t>(kBadgeIdMembers, &BadgeIdFromCode, &detail::BadgeIdOrdinalOfCode, 0, 255, "badges (direct)");
    codes<ToneId, int8_t>(kToneIdMembers, &ToneIdFromCode, &detail::ToneIdOrdinalOfCode, -128, 127, "tones (offset)");
    codes<RankId, uint16_t>(kRankIdMembers, &RankIdFromCode, &detail::RankIdOrdinalOfCode, 0, 1001, "ranks (search)");
    codes<VoidId, uint8_t>(kVoidIdMembers, &VoidIdFromCode, &detail::VoidIdOrdinalOfCode, 0, 255, "voids (empty)");
    codes<LowId, int64_t>(kLowIdMembers, &LowIdFromCode, &detail::LowIdOrdinalOfCode, imin, imin + 3, "lows (offset from the smallest Int)");
    codes<HighId, uint64_t>(kHighIdMembers, &HighIdFromCode, &detail::HighIdOrdinalOfCode, 9223372036854775800u, 9223372036854775810u, "highs (offset at 2^63)");
    check(!LowIdFromCode(imax) && !HighIdFromCode(std::numeric_limits<uint64_t>::max()) && !HighIdFromCode(0), "lows and highs: no other code");
    check(WideIdFromCode(imin) == WideId::least && WideIdFromCode(imax) == WideId::most && !WideIdFromCode(0) && !WideIdFromCode(-1), "wides (search at both ends of Int)");
    check(ElementFromCode(1) == Element::FIRE && ElementFromCode(9) == Element::WATER && !ElementFromCode(5) && ToPosition(Element::WATER) == 1, "Element (direct)");
    check(ShuffledFromCode(1) == Shuffled::A && ToPosition(Shuffled::A) == 1 && !ShuffledFromCode(4), "Shuffled (direct in declaration order)");
    check(SignedFromCode(-1) == Signed::LOW && ToPosition(Signed::HIGH) == 2 && !SignedFromCode(2), "Signed (offset)");
    check(SparseFromCode(100000) == Sparse::BIG && !SparseFromCode(2) && ToPosition(Sparse::BIG) == 1, "Sparse (search)");
    const BadgeId hole = static_cast<BadgeId>(4);
    check(ToWire(hole).empty() && !IsRetired(hole) && !BadgeIdFromCode(4) && !BadgeIdFromWire("nope"), "a hole is no member");
    check(IsRetired(BadgeId::pioneer) && !IsRetired(BadgeId::champion) && kBadgeIdLiveMembers.size() == 3, "the retired entry stays a member");
    for (const BadgeId b : kBadgeIdMembers) {
        const Badge& row = GetBadges().Get(b);
        check(row.GetId() == b && row.GetCode() == static_cast<uint8_t>(b), "Get through the ordinal");
        check(GetBadges().FindByCode(row.GetCode()) == &row && GetBadges().Find(ToWire(b)) == &row && BadgeIdFromWire(ToWire(b)) == b, "FindByCode and Find");
    }
    check(GetBadges().FindByCode(4) == nullptr && GetBadges().Find("nope") == nullptr, "no row for a hole");
    check(GetBadges().Get(BadgeId::veteran).GetLabel() == "Veteran" && GetBadges().At(0).GetId() == BadgeId::champion, "rows in entry order");
    check(GetVoids().Len() == 0 && GetVoids().FindByCode(0) == nullptr, "the empty table");
    check(GetSlots().Find(BadgeId::founder) != nullptr && GetSlots().Find(BadgeId::founder)->GetRankKey() == RankId::first, "a keyed list keyed by a coded ref: founder");
    check(GetSlots().Find(BadgeId::champion) != nullptr && &GetSlots().Find(BadgeId::champion)->GetBadge() == &GetBadges().Get(BadgeId::champion), "champion");
    check(GetSlots().Find(BadgeId::veteran) != nullptr && GetSlots().Find(BadgeId::veteran)->GetTonesKeys().size() == 1, "veteran");
    check(GetSlots().Find(BadgeId::pioneer) == nullptr && GetSlots().Find(hole) == nullptr, "no slot");
    check(FameOf(BadgeId::veteran) == 500 && FameOf(BadgeId::founder) == 0, "a lookup over a coded id");
    check(BadgeText(1) == "badge=champion" && BadgeText(0) == "badge=founder", "a template writes the key, never the code");
    if (failures == 0) std::printf("ok\n");
    return 0;
}
