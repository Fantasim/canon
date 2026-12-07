// CODEGEN.md §5.3, §5.6, §5.8, §5.9 (DECISIONS 619; owed 69): a data emit's coded id is a baked one's; refs are read as ids and a branch through one is found by its code; FindBy of the code goes through the id; a template writes the key. argv[1] and argv[2] are styles.json and holders.json; a load that fails prints its error.
#include "dt/dt.gen.h"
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
}  // namespace

static_assert(static_cast<int64_t>(cd::dt::StyleId::ghost) == -1, "the underlying value is the code");
static_assert(cd::dt::ToPosition(cd::dt::StyleId::guard) == 3, "the position is the entry's");

int main(int argc, char** argv) {
    using namespace cd::dt;
    if (argc < 3) return 1;
    std::string error;
    const auto styles = Styles::Load(argv[1], error);
    if (!styles) {
        std::printf("%s\n", error.c_str());
        return 0;
    }
    const auto holders = Holders::Load(argv[2], error);
    if (!holders) {
        std::printf("%s\n", error.c_str());
        return 0;
    }
    for (const StyleId s : kStyleIdMembers) {
        const Style* row = styles->Find(ToWire(s));
        check(row != nullptr && row->GetId() == s && row->GetCode() == static_cast<int64_t>(s), "a row's id is its coded id");
        check(row != nullptr && styles->FindByCode(row->GetCode()) == row, "FindByCode is Find of FromCode");
    }
    check(styles->FindByCode(0) == nullptr && styles->FindByCode(-2) == nullptr && styles->Find("nope") == nullptr, "no row for a code or key no entry holds");
    check(styles->FindByCode(-1) != nullptr && styles->FindByCode(-1)->GetRetired(), "the retired entry found by its code");
    check(!StyleIdFromCode(3) && StyleIdFromCode(5) == StyleId::guard && IsRetired(StyleId::ghost), "FromCode and IsRetired");
    const Holder* h1 = holders->Find("h1");
    const Holder* h2 = holders->Find("h2");
    check(h1 != nullptr && h1->GetStyleKey() == StyleId::staff && h1->GetOtherKey() == StyleId::patron, "refs read as coded ids");
    check(h1 != nullptr && h1->GetParam().AsWord() != nullptr && *h1->GetParam().AsWord() == "x", "staff's branch, word");
    check(h2 != nullptr && h2->GetStyleKey() == StyleId::patron && !h2->GetOtherKey().has_value(), "an absent optional ref");
    check(h2 != nullptr && h2->GetParam().AsCount() == std::optional<int64_t>(4), "patron's branch, count");
    check(StyleText(1) == "style=patron" && StyleText(0) == "style=staff", "a template writes the key, never the code");
    if (failures == 0) std::printf("ok\n");
    return 0;
}
