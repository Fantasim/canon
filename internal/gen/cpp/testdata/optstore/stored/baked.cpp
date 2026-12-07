// CODEGEN.md §5.14: the package's stored results, a lookup's cells and a precomputed value, whose class's default holds a ref into the baked table.
#include "n/n.gen.h"
#include <cstdio>

int main() {
    const auto& a = st::n::GetItems().Get(st::n::ItemId::a);
    const st::n::Sub d;
    const bool pkg = st::n::Pickp(true).GetLink() == nullptr && st::n::Pickp(false).GetLink() != nullptr && st::n::First().GetLink() != nullptr && &st::n::First().GetLink()->GetTo() == &a;
    const bool own = d.GetLink() != nullptr && &d.GetLink()->GetTo() == &a;
    std::printf("stored %d own %d\n", pkg, own);
    return 0;
}
