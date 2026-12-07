// CODEGEN.md §5.2, §5.3, §5.6, §5.8, §5.13 (DECISIONS 362, 619): a types decoder reads a closed coded ref by its key, through a branch found by code, and refuses a key the id lacks with `unknown value <key>`, its own id or another package's; an opened id keeps any key; a template writes the key.
#include "op/op.gen.h"
#include "ox/ox.gen.h"
#include "tx/tx.gen.h"
#include "ty/ty.gen.h"
#include <cstdint>
#include <cstdio>
#include <string>

namespace {
int failures = 0;
void check(bool ok, const char* what) {
    if (!ok) {
        std::printf("FAIL %s\n", what);
        ++failures;
    }
}
bool says(const std::string& error, const char* text) { return error.find(text) != std::string::npos; }
}  // namespace

static_assert(static_cast<uint8_t>(cd::ty::TierId::gold) == 9, "the underlying value is the code");

int main() {
    std::string error;
    const auto silver = cd::ty::Pick::Parse(R"({"tier": "silver", "param": "w"})", error);
    check(silver && silver->GetTierKey() == cd::ty::TierId::silver && silver->GetParam().AsWord() != nullptr, "ty: silver, a word");
    const auto gold = cd::ty::Pick::Parse(R"({"tier": "gold", "param": 3})", error);
    check(gold && gold->GetTierKey() == cd::ty::TierId::gold && gold->GetParam().AsCount() == std::optional<int64_t>(3), "ty: gold, a count");
    check(!cd::ty::Pick::Parse(R"({"tier": "bronze", "param": 3})", error) && says(error, "unknown value bronze"), "ty: an unknown key");
    const auto staff = cd::tx::Use::Parse(R"({"style": "staff"})", error);
    check(staff && staff->GetStyleKey() == cd::dt::StyleId::staff, "tx: another package's coded id");
    check(!cd::tx::Use::Parse(R"({"style": "nope"})", error) && says(error, "unknown value nope"), "tx: an unknown key");
    const auto bronze = cd::op::Pick::Parse(R"({"tier": "bronze"})", error);
    check(bronze && cd::op::ToWire(bronze->GetTierKey()) == "bronze" && !cd::op::IsKnown(bronze->GetTierKey()) && !cd::op::ToCode(bronze->GetTierKey()), "op: an unknown key kept");
    const auto known = cd::op::Pick::Parse(R"({"tier": "silver"})", error);
    check(known && known->GetTierKey() == cd::op::TierId::silver && cd::op::ToCode(known->GetTierKey()) == std::optional<uint8_t>(2), "op: a known key");
    check(cd::op::TierIdFromCode(1) == cd::op::TierId::gold && !cd::op::TierIdFromCode(3), "op: FromCode");
    const auto word = cd::op::Bet::Parse(R"({"tier": "silver", "param": "w"})", error);
    check(word && word->GetParam().AsWord() != nullptr && *word->GetParam().AsWord() == "w", "op: a branch found through an opened id, by its wire");
    const auto count = cd::op::Bet::Parse(R"({"tier": "gold", "param": 3})", error);
    check(count && count->GetParam().AsCount() == std::optional<int64_t>(3), "op: gold's branch");
    check(!cd::op::Bet::Parse(R"({"tier": "bronze", "param": 3})", error) && says(error, "no branch for this value"), "op: a key no branch covers");
    const auto wager = cd::ox::Wager::Parse(R"({"tier": "silver", "param": "x"})", error);
    check(wager && wager->GetTierKey() == cd::op::TierId::silver && wager->GetParam().AsWord() != nullptr, "ox: another package's opened id, a branch by its wire");
    check(!cd::ox::Wager::Parse(R"({"tier": "bronze", "param": "x"})", error) && says(error, "no branch for this value"), "ox: a key no branch covers");
    check(cd::ty::TierText(1) == "tier=gold" && cd::tx::StyleText(0) == "style=staff", "a template writes the key, never the code");
    if (failures == 0) std::printf("ok\n");
    return 0;
}
