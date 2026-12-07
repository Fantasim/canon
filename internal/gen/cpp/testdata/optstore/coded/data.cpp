// CODEGEN.md §5.14: a loaded coded table whose rows' default holds a ref into it: the row holding the default has its ref resolved, and a row default-constructed has it absent, no table being loaded to resolve it into.
#include "n/n.gen.h"
#include <cstdio>
#include <string>

int main(int, char** argv) {
    std::string e;
    const auto items = st::n::Items::Load(std::string(argv[1]) + "/items.json", e);
    const st::n::Item* a = items ? items->Find("a") : nullptr;
    const st::n::Item* b = items ? items->Find("b") : nullptr;
    const st::n::Item d;
    const bool rows = a != nullptr && items->FindByCode(7) == a && b != nullptr && a->GetLink() != nullptr && &a->GetLink()->GetTo() == a && b->GetLink() == nullptr;
    const bool own = d.GetLink() == nullptr;
    std::printf("rows %d own %d\n", rows, own);
    return 0;
}
