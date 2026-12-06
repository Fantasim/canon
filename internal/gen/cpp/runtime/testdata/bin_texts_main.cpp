// TestBinRuntimeTexts's driver. Each input line is tab-separated: "k", a variant and its text
// constant's arguments (offset, then the named ones); "raw", a template and its arguments; or
// "twice". It records the failure through canon::bin::Fail and prints Render's text.
#include <cstdint>
#include <iostream>
#include <sstream>
#include <string>
#include <vector>

#include "canon_runtime_bin.h"

namespace bin = canon::bin;

namespace {
struct Entry {
    const char* name;
    const char* tmpl;
};

#include "bin_texts_table.inc"

constexpr const char* kLabel = "the/data.cbin";

std::vector<std::string> Split(const std::string& s) {
    std::vector<std::string> out;
    std::string field;
    std::istringstream in(s);
    while (std::getline(in, field, '\t')) out.push_back(field);
    return out;
}

const char* Constant(const std::string& name) {
    for (const Entry& e : kEntries) {
        if (name == e.name) return e.tmpl;
    }
    return nullptr;
}

std::string Record(const char* tmpl, const std::vector<std::string>& f) {
    bin::Refusal r;
    const uint64_t offset = std::stoull(f[2]);
    const std::vector<std::string> a(f.begin() + 3, f.end());
    switch (a.size()) {
        case 0: bin::Fail(r, offset, tmpl); break;
        case 1: bin::Fail(r, offset, tmpl, a[0]); break;
        case 2: bin::Fail(r, offset, tmpl, a[0], a[1]); break;
        default: bin::Fail(r, offset, tmpl, a[0], a[1], a[2]); break;
    }
    return bin::Render(r, kLabel);
}
}  // namespace

int main() {
    std::string line;
    while (std::getline(std::cin, line)) {
        const std::vector<std::string> f = Split(line);
        if (f[0] == "twice") {
            bin::Refusal r;
            bin::Fail(r, 1, bin::text::kNotData);
            bin::Fail(r, 2, bin::text::kTruncated);
            std::cout << bin::Render(r, kLabel) << "\n";
            continue;
        }
        const char* tmpl = f[0] == "raw" ? f[1].c_str() : Constant(f[1]);
        std::cout << (tmpl == nullptr ? std::string("no constant") : Record(tmpl, f)) << "\n";
    }
    return 0;
}
