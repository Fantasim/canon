// TestStrictCheckOrdersByNode (CODEGEN.md §7.5, DECISIONS 548): the StrictCheck constructor given a KeyOrders keys
// each order by a node of the document it builds; ParseTextFile and ParseDataFile hand them over keyed by the
// caller's document; the other constructors' TakeOrders pointers are v0.3's.
//
//   strict_nodes <kind> <text>...  one line per pair: "<kind> ok=<0|1>", then each order
//     check  the new constructor's sax_parse: "taken=<TakeOrders' size>:", then " <pointer>=<keys>" per node, in
//            document order, and " <foreign>" per order keyed by no node of the document
//     text   ParseTextFile, data ParseDataFile (schema "s"): ":" and the orders as check prints them
//     old    StrictCheck(true), StrictCheck(true, true, "$") and StrictCheck(doc, true, true, "$"): each
//            TakeOrders, " [<constructor>]" then " <pointer>=<keys>" in the order it gives them
#include <cstdio>
#include <string>
#include <utility>
#include <vector>

#include <nlohmann/json.hpp>

#include "canon_runtime_json.h"

namespace {

using Json = nlohmann::json;
using Pointers = std::vector<std::pair<std::string, std::vector<std::string>>>;
namespace cj = canon::json;

std::string Escape(const std::string& key) {
    std::string out;
    for (const char c : key) out += c == '~' ? "~0" : c == '/' ? "~1" : std::string(1, c);
    return out;
}

// Every node of `v` in document order (an object's members in nlohmann's byte order), with its RFC 6901 pointer.
void Walk(const Json& v, const std::string& at, std::vector<std::pair<const Json*, std::string>>& out) {
    out.emplace_back(&v, at);
    if (v.is_object()) {
        for (auto it = v.begin(); it != v.end(); ++it) Walk(it.value(), at + "/" + Escape(it.key()), out);
    } else if (v.is_array()) {
        for (size_t i = 0; i < v.size(); ++i) Walk(v[i], at + "/" + std::to_string(i), out);
    }
}

std::string Entry(const std::string& at, const std::vector<std::string>& keys) {
    std::string out = " " + at + "=";
    for (size_t i = 0; i < keys.size(); ++i) out += (i == 0 ? "" : ",") + keys[i];
    return out;
}

std::string ByNode(const Json& doc, const cj::KeyOrders& orders) {
    std::vector<std::pair<const Json*, std::string>> nodes;
    Walk(doc, "", nodes);
    std::string out;
    size_t found = 0;
    for (const auto& n : nodes) {
        const auto it = orders.find(n.first);
        if (it == orders.end()) continue;
        ++found;
        out += Entry(n.second, it->second);
    }
    for (; found < orders.size(); ++found) out += " <foreign>";
    return out;
}

std::string ByPointer(const char* name, const Pointers& orders) {
    std::string out = std::string(" [") + name + "]";
    for (const auto& o : orders) out += Entry(o.first, o.second);
    return out;
}

std::string Read(const std::string& kind, const std::string& text) {
    Json doc;
    cj::KeyOrders orders;
    cj::Float32Tokens tokens;
    std::string error;
    if (kind == "check") {
        cj::StrictCheck check(doc, orders, /*anyRoot=*/true, "$");
        const bool ok = Json::sax_parse(text, &check);
        const size_t taken = check.TakeOrders().size();
        return kind + " ok=" + std::to_string(ok) + " taken=" + std::to_string(taken) + ":" + ByNode(doc, orders);
    }
    if (kind == "text" || kind == "data") {
        const bool ok = kind == "text" ? cj::ParseTextFile("T", text, doc, error, tokens, orders)
                                       : cj::ParseDataFile("D", text, "s", doc, error, tokens, &orders);
        return kind + " ok=" + std::to_string(ok) + ":" + ByNode(doc, orders);
    }
    cj::StrictCheck keep(true), any(true, /*anyRoot=*/true, "$"), build(doc, true, /*anyRoot=*/true, "$");
    const bool ok = Json::sax_parse(text, &keep) && Json::sax_parse(text, &any) && Json::sax_parse(text, &build);
    return kind + " ok=" + std::to_string(ok) + ByPointer("keepOrders", keep.TakeOrders()) +
           ByPointer("anyRoot", any.TakeOrders()) + ByPointer("doc", build.TakeOrders());
}

}  // namespace

int main(int argc, char** argv) {
    for (int i = 1; i + 1 < argc; i += 2) std::printf("%s\n", Read(argv[i], argv[i + 1]).c_str());
    return 0;
}
