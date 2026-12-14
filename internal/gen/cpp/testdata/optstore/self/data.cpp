// CODEGEN.md §5.14: a loaded value and table whose default holds their own type, the rows built without it, then one default-constructed.
#include "n/n.gen.h"
#include <cstdio>
#include <string>

int main(int, char** argv) {
    std::string e;
    const auto r = st::n::N::Load(std::string(argv[1]) + "/root.cbin", e);
    const auto ns = st::n::Ns::Load(std::string(argv[1]) + "/ns.cbin", e);
    const st::n::N* a = ns ? ns->Find("a") : nullptr;
    const st::n::N* b = ns ? ns->Find("b") : nullptr;
    const bool rows = a != nullptr && b != nullptr && a->GetKids() != nullptr && a->GetKids()->size() == 1 && b->GetKids() == nullptr;
    const st::n::N d;
    const bool root = rows && r != nullptr && r->GetKids() != nullptr && r->GetKids()->size() == 1 && (*r->GetKids())[0].GetKids() == nullptr;
    const bool own = d.GetKids() != nullptr && d.GetKids()->size() == 1 && (*d.GetKids())[0].GetNid() == 1 && (*d.GetKids())[0].GetKids() == nullptr;
    std::printf("root %d own %d\n", root, own);
    return 0;
}
