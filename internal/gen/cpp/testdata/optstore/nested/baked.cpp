// CODEGEN.md §5.14: a baked table whose rows hold, by value and in a lookup's cells, a class whose default holds a ref into it, then that class default-constructed after the load.
#include "n/n.gen.h"
#include <cstdio>

int main() {
    const auto& a = st::n::GetItems().Get(st::n::ItemId::a);
    const auto& b = st::n::GetItems().Get(st::n::ItemId::b);
    const st::n::Sub d;
    const bool member = a.GetSub().GetLink() != nullptr && &a.GetSub().GetLink()->GetTo() == &a && b.GetSub().GetLink() == nullptr;
    const bool cells = a.Pick(true).GetLink() == nullptr && a.Pick(false).GetLink() != nullptr && &a.Pick(false).GetLink()->GetTo() == &a;
    const bool own = d.GetLink() != nullptr && &d.GetLink()->GetTo() == &a;
    std::printf("nested %d own %d\n", member && cells, own);
    return 0;
}
