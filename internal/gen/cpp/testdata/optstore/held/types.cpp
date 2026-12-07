// CODEGEN.md §5.14: values whose default holds their own type through a holder, and a variant whose first case's default holds the variant, decoded with the keys absent, then default-constructed.
#include "n/n.gen.h"
#include <cstdio>
#include <nlohmann/json.hpp>
#include <string>

int main() {
    std::string e;
    const auto r = st::n::A::Parse(R"({"id": 0, "b": {}})", e);
    const auto o = st::n::A::Decode(nlohmann::ordered_json::parse(R"({"id": 0, "b": {}})"), e);
    const auto v = st::n::V::Parse(R"({"kind": "vc"})", e);
    const auto p = st::n::V::Decode(nlohmann::ordered_json::parse(R"({"kind": "vp"})"), e);
    const st::n::A d;
    const st::n::V dv;
    const auto one = [](const st::n::A& a) { return a.GetB().GetXs() != nullptr && a.GetB().GetXs()->size() == 1 && (*a.GetB().GetXs())[0].GetB().GetXs() == nullptr; };
    const auto w = [](const st::n::V& x) { return x.GetKind() == st::n::VKind::vc && x.AsVc()->GetW() != nullptr && x.AsVc()->GetW()->size() == 1; };
    const bool held = r && one(*r) && o && one(*o) && v && w(*v) && p && p->GetKind() == st::n::VKind::vp;
    std::printf("held %d own %d\n", held, one(d) && w(dv));
    return 0;
}
