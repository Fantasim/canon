// CODEGEN.md §5.14: coded rows whose default holds a ref, decoded with the key absent and null, then one default-constructed.
#include "n/n.gen.h"
#include <cstdio>
#include <nlohmann/json.hpp>
#include <string>

int main() {
    std::string e;
    const auto a = st::n::Item::Parse(R"({"code": 7, "name": "x"})", e);
    const auto o = st::n::Item::Decode(nlohmann::ordered_json::parse(R"({"code": 7, "name": "x"})"), e);
    const auto b = st::n::Item::Parse(R"({"code": 3, "name": "y", "link": null})", e);
    const st::n::Item d;
    const auto to = [](const st::n::Item& i) { return i.GetLink() != nullptr && i.GetLink()->GetToKey() == st::n::ItemId::a; };
    const bool rows = a && to(*a) && o && to(*o) && b && b->GetLink() == nullptr;
    std::printf("rows %d own %d\n", rows, to(d));
    return 0;
}
