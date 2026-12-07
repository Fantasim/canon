// CODEGEN.md §5.14: a baked coded table whose rows' default holds a ref into it, then a row default-constructed after the load.
#include "n/n.gen.h"
#include <cstdio>

int main() {
    const auto& a = st::n::GetItems().Get(st::n::ItemId::a);
    const auto& b = st::n::GetItems().Get(st::n::ItemId::b);
    const st::n::Item d;
    const bool rows = st::n::GetItems().FindByCode(7) == &a && a.GetLink() != nullptr && a.GetLink()->GetToKey() == st::n::ItemId::a && b.GetLink() == nullptr;
    const bool own = d.GetLink() != nullptr && d.GetLink()->GetToKey() == st::n::ItemId::a && &d.GetLink()->GetTo() == &a;
    std::printf("rows %d own %d\n", rows, own);
    return 0;
}
