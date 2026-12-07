// CODEGEN.md §5.14: values whose default holds their own type, decoded with the key absent and null, then one default-constructed.
#include "n/n.gen.h"
#include <cstdio>
#include <nlohmann/json.hpp>
#include <string>

int main() {
    std::string e;
    const auto r = st::n::N::Parse(R"({"nid": 0})", e);
    const auto o = st::n::N::Decode(nlohmann::ordered_json::parse(R"({"nid": 0})"), e);
    const auto z = st::n::N::Parse(R"({"nid": 0, "kids": null})", e);
    const st::n::N d;
    const auto kid = [](const std::optional<st::n::N>& n) { return n && n->GetKids() != nullptr && n->GetKids()->size() == 1 && (*n->GetKids())[0].GetKids() == nullptr; };
    const bool root = kid(r) && kid(o) && z && z->GetKids() == nullptr;
    const bool own = d.GetKids() != nullptr && d.GetKids()->size() == 1 && (*d.GetKids())[0].GetNid() == 1;
    std::printf("root %d own %d\n", root, own);
    return 0;
}
