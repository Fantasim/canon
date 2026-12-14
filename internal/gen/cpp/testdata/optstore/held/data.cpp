// CODEGEN.md §5.14: a loaded value whose default holds its own type through a class holding it by value, and a variant whose first case's default holds the variant.
#include "n/n.gen.h"
#include <cstdio>
#include <string>

int main(int, char** argv) {
    std::string e;
    const auto r = st::n::A::Load(std::string(argv[1]) + "/root.cbin", e);
    const st::n::A d;
    const st::n::V dv;
    const auto* xs = r ? r->GetB().GetXs() : nullptr;
    const bool held = xs != nullptr && xs->size() == 1 && (*xs)[0].GetId() == 1 && (*xs)[0].GetB().GetXs() == nullptr;
    const bool own = d.GetB().GetXs() != nullptr && d.GetB().GetXs()->size() == 1 && dv.GetKind() == st::n::VKind::vc && dv.AsVc()->GetW() != nullptr && dv.AsVc()->GetW()->size() == 1;
    std::printf("held %d own %d\n", held, own);
    return 0;
}
