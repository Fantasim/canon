// CODEGEN.md §5.14: a loaded table whose rows hold, by value and in a lookup's cells, a class whose default holds a ref into it: the values holding the default have their refs resolved, and the class default-constructed has it absent.
#include "n/n.gen.h"
#include <cstdio>
#include <string>

int main(int, char** argv) {
    std::string e;
    const auto items = st::n::Items::Load(std::string(argv[1]) + "/items.json", e);
    const st::n::Item* a = items ? items->Find("a") : nullptr;
    const st::n::Item* b = items ? items->Find("b") : nullptr;
    const st::n::Sub d;
    const bool member = a != nullptr && b != nullptr && a->GetSub().GetLink() != nullptr && &a->GetSub().GetLink()->GetTo() == a && b->GetSub().GetLink() == nullptr;
    // A cell's ref keeps its key: a data loader resolves no ref inside a lookup's cells (on the base too, reported).
    const bool cells = member && a->Pick(true).GetLink() == nullptr && a->Pick(false).GetLink() != nullptr && a->Pick(false).GetLink()->GetToKey() == "a";
    std::printf("nested %d own %d\n", cells, d.GetLink() == nullptr);
    return 0;
}
