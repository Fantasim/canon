// TestBinRuntimeVectors's driver. Each input line is a file and what its reader expects, as
// tab-separated fields: label, kind, flags, key form (n s i o), key min, key max, ordinals, codes
// (comma-separated, or -), their keys, count min, count max, the elementCount template (or -), its
// site, its bound, the domains of the package functions' lookup, the length given to ReadHead,
// the bytes in hex and the schema identifier. It prints "ok <rows> <chunks>" when ReadHead and every ReadChunk accept,
// else the first refusal's text.
#include <cstdint>
#include <iostream>
#include <sstream>
#include <string>
#include <vector>

#include "canon_runtime_bin.h"

namespace bin = canon::bin;

namespace {
std::vector<std::string> Split(const std::string& s, char sep) {
    std::vector<std::string> out;
    std::string field;
    std::istringstream in(s);
    while (std::getline(in, field, sep)) out.push_back(field);
    return out;
}

std::vector<unsigned char> FromHex(const std::string& s) {
    std::vector<unsigned char> out;
    for (std::size_t i = 0; i + 1 < s.size(); i += 2) out.push_back(static_cast<unsigned char>(std::stoul(s.substr(i, 2), nullptr, 16)));
    return out;
}

std::vector<int64_t> gCodes;

std::size_t Position(int64_t code) {
    std::size_t i = 0;
    while (i < gCodes.size() && gCodes[i] != code) ++i;
    return i;
}

// A package functions row of one lookup over `domains` ref domains of String keys, with Bool cells.
bool ReadFns(bin::Cursor& c, void* out) {
    const int domains = *static_cast<int*>(out);
    if (!c.Enter() || !c.Enter()) return false;
    std::size_t cells = 1;
    for (int d = 0; d < domains; ++d) {
        std::size_t n = 0;
        if (!c.Enter() || !c.Count(1, n)) return false;
        for (std::size_t i = 0; i < n; ++i) {
            std::string key;
            if (!c.Str(key)) return false;
        }
        c.Leave();
        cells *= n;
    }
    std::vector<unsigned char> bits((cells + 7) / 8);
    if (!c.Bits(cells, bits.data())) return false;
    c.Leave();
    c.Leave();
    return true;
}

bin::KeyForm Form(const std::string& s) {
    if (s == "s") return bin::KeyForm::string;
    if (s == "i") return bin::KeyForm::integer;
    if (s == "o") return bin::KeyForm::ordinal;
    return bin::KeyForm::none;
}

std::string Verdict(const std::vector<std::string>& f) {
    const std::vector<unsigned char> b = FromHex(f[16]);
    bin::Expect want;
    want.schema = f[17];
    want.kind = static_cast<bin::Kind>(std::stoi(f[1]));
    want.flags = static_cast<uint8_t>(std::stoi(f[2]));
    want.keys = Form(f[3]);
    want.keyMin = std::stoll(f[4]);
    want.keyMax = std::stoll(f[5]);
    want.ordinals = std::stoul(f[6]);
    gCodes.clear();
    std::vector<std::string> keys;
    std::vector<const char*> keyPtrs;
    bin::Coded coded;
    if (f[7] != "-") {
        for (const std::string& c : Split(f[7], ',')) gCodes.push_back(std::stoll(c));
        keys = Split(f[8], ',');
        for (const std::string& k : keys) keyPtrs.push_back(k.c_str());
        coded = bin::Coded{gCodes.size(), Position, gCodes.data(), keyPtrs.data()};
        want.coded = &coded;
    }
    want.countMin = std::stoull(f[9]);
    want.countMax = std::stoull(f[10]);
    if (f[11] != "-") {
        want.countTemplate = f[11].c_str();
        want.countSite = f[12].c_str();
        want.countBound = f[13].c_str();
    }
    int domains = std::stoi(f[14]);
    if (domains > 0) {
        want.fns = ReadFns;
        want.fnsOut = &domains;
    }
    bin::Refusal r;
    bin::Head h;
    const std::string label = f[0];
    if (!bin::ReadHead(b.data(), std::stoull(f[15]), want, h, r)) return bin::Render(r, label);
    for (uint32_t c = 0; c < h.chunks; ++c) {
        bin::Chunk chunk;
        if (!bin::ReadChunk(h, c, chunk, r)) return bin::Render(r, label);
    }
    return "ok " + std::to_string(h.rows) + " " + std::to_string(h.chunks);
}
}  // namespace

int main() {
    std::string line;
    while (std::getline(std::cin, line)) std::cout << Verdict(Split(line, '\t')) << "\n";
    return 0;
}
