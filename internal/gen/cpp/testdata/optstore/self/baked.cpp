// CODEGEN.md §5.14: a baked value and table rows whose default holds their own type, then one default-constructed.
#include "n/n.gen.h"
#include <cstdio>

int main() {
    const auto& r = st::n::GetRoot();
    const st::n::N d;
    const auto& a = st::n::GetNs().Get(st::n::NId::a);
    const bool rows = a.GetKids() != nullptr && a.GetKids()->size() == 1 && st::n::GetNs().Get(st::n::NId::b).GetKids() == nullptr;
    const bool root = rows && r.GetKids() != nullptr && r.GetKids()->size() == 1 && (*r.GetKids())[0].GetKids() == nullptr;
    const bool own = d.GetKids() != nullptr && d.GetKids()->size() == 1 && (*d.GetKids())[0].GetNid() == 1 && (*d.GetKids())[0].GetKids() == nullptr;
    std::printf("root %d own %d\n", root, own);
    return 0;
}
