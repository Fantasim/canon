// TestBinCursor's driver. Each input line is tab-separated: a read, the bytes before the row (its
// offset in the file), the row's bytes in hex, a count of zero bytes appended to the row, then the
// read's arguments. It prints "ok <value>" or the refusal's text.
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <iostream>
#include <sstream>
#include <string>
#include <vector>

#include "canon_runtime_bin.h"

namespace bin = canon::bin;

namespace {
constexpr const char* kLabel = "cursor.cbin";

std::vector<std::string> Split(const std::string& s) {
    std::vector<std::string> out;
    std::string field;
    std::istringstream in(s);
    while (std::getline(in, field, '\t')) out.push_back(field);
    return out;
}

std::string Hex(const unsigned char* p, std::size_t n) {
    std::string out;
    char b[3];
    for (std::size_t i = 0; i < n; ++i) {
        std::snprintf(b, sizeof b, "%02x", p[i]);
        out += b;
    }
    return out;
}

const char* Template(const std::string& name) {
    if (name == "member") return bin::text::kMember;
    if (name == "case") return bin::text::kCase;
    if (name == "selector") return bin::text::kSelector;
    return bin::text::kArm;
}

// Read performs one read; on success it sets value.
bool Read(bin::Cursor& c, const std::vector<std::string>& f, std::string& value) {
    const std::string& op = f[0];
    if (op == "uvarint" || op == "svarint") {
        uint64_t u = 0;
        int64_t s = 0;
        const bool ok = op == "uvarint" ? c.Uvarint(u) : c.Svarint(s);
        value = op == "uvarint" ? std::to_string(u) : std::to_string(s);
        return ok;
    }
    if (op == "int") {
        int64_t v = 0;
        const bool ok = c.Int(std::stoll(f[4]), std::stoll(f[5]), f[6].c_str(), v);
        value = std::to_string(v);
        return ok;
    }
    if (op == "uint") {
        uint64_t v = 0;
        const bool ok = c.UInt(std::stoull(f[4]), f[5].c_str(), v);
        value = std::to_string(v);
        return ok;
    }
    if (op == "ordinal" || op == "count") {
        std::size_t v = 0;
        const bool ok = op == "ordinal" ? c.Ordinal(std::stoul(f[4]), Template(f[5]), f[6].c_str(), v)
                                        : c.Count(static_cast<unsigned>(std::stoul(f[4])), v);
        value = std::to_string(v);
        return ok;
    }
    if (op == "bits") {
        const std::size_t n = std::stoul(f[4]);
        std::vector<unsigned char> out((n + 7) / 8);
        const bool ok = c.Bits(n, out.data());
        value = Hex(out.data(), out.size());
        return ok;
    }
    if (op == "byte01") {
        bool v = false;
        const bool ok = c.Byte01(v);
        value = v ? "1" : "0";
        return ok;
    }
    if (op == "f64" || op == "f32") {
        double d = 0;
        float s = 0;
        const bool ok = op == "f64" ? c.F64(d) : c.F32(s);
        unsigned char b[8];
        if (op == "f64") std::memcpy(b, &d, sizeof d);
        if (op == "f32") std::memcpy(b, &s, sizeof s);
        value = Hex(b, op == "f64" ? sizeof d : sizeof s);
        return ok;
    }
    if (op == "str") return c.Str(value);
    if (op == "notes") {  // f[4] notes, each {i, i+1, i+2}, read back in order
        bin::JudgementNotes notes;
        const uint64_t n = std::stoull(f[4]);
        for (uint64_t i = 0; i < n; ++i) notes.push_back({i, i + 1, i + 2});
        for (const auto& d : notes) value += std::to_string(d[0]) + "." + std::to_string(d[1]) + "." + std::to_string(d[2]) + ",";
        return true;
    }
    if (op == "leaf") {  // f[4] levels entered, then a value that enters none
        const int entered = std::stoi(f[4]);
        for (int i = 0; i < entered; ++i) {
            if (!c.Enter()) return false;
        }
        if (!c.EnterLeaveLeaf()) return false;
        value = std::to_string(entered);
        return true;
    }
    const int levels = std::stoi(f[4]);
    for (int i = 0; i < levels; ++i) {
        if (!c.Enter()) return false;
    }
    value = std::to_string(levels);
    return true;
}

std::vector<unsigned char> FromHex(const std::string& s) {
    std::vector<unsigned char> out;
    for (std::size_t i = 0; i + 1 < s.size(); i += 2) out.push_back(static_cast<unsigned char>(std::stoul(s.substr(i, 2), nullptr, 16)));
    return out;
}
}  // namespace

int main() {
    std::string line;
    while (std::getline(std::cin, line)) {
        const std::vector<std::string> f = Split(line);
        const std::size_t before = std::stoul(f[1]);
        std::vector<unsigned char> file(before, 0xAA);
        const std::vector<unsigned char> row = FromHex(f[2]);
        file.insert(file.end(), row.begin(), row.end());
        file.resize(file.size() + std::stoul(f[3]), 0);
        // A copy sized to its bytes, so the address sanitizer stops any read past the row.
        std::vector<unsigned char> exact(file.begin(), file.end());
        bin::Refusal r;
        bin::Cursor c(exact.data(), exact.data() + before, exact.data() + exact.size(), r);
        std::string value;
        std::cout << (Read(c, f, value) ? "ok " + value : bin::Render(r, kLabel)) << "\n";
    }
    return 0;
}
