// TestBinRuntimeCRC's driver: each input line is a buffer in hex. It prints the buffer's CRC-32C,
// then "ok" when canon::bin::Crc32c equals a one-table reference on every length 0-4096 (as the
// buffer allows) at every offset 0-7, else the first length and offset that differ.
#include <cstdint>
#include <cstdio>
#include <iostream>
#include <string>
#include <vector>

#include "canon_runtime_bin.h"

namespace bin = canon::bin;

// The eight tables are constant expressions at namespace scope.
static_assert(bin::detail::kCrc[0][1] == 0xF26B8303u, "CRC-32C byte table");
static_assert(bin::detail::kCrc[7][255] != 0, "slicing tables");

namespace {
constexpr std::size_t kLongest = 4096;
constexpr std::size_t kOffsets = 8;

// The reference: one table, built bit by bit here, one byte a step.
uint32_t OneTable(const unsigned char* p, std::size_t n) {
    static uint32_t table[256];
    static bool built = false;
    if (!built) {
        for (uint32_t i = 0; i < 256; ++i) {
            uint32_t c = i;
            for (int k = 0; k < 8; ++k) c = (c & 1u) != 0 ? (c >> 1) ^ 0x82F63B78u : c >> 1;
            table[i] = c;
        }
        built = true;
    }
    uint32_t c = 0xFFFFFFFFu;
    for (std::size_t i = 0; i < n; ++i) c = table[(c ^ p[i]) & 0xFFu] ^ (c >> 8);
    return c ^ 0xFFFFFFFFu;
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
        const std::vector<unsigned char> b = FromHex(line);
        std::string verdict = "ok";
        for (std::size_t off = 0; off < kOffsets && off <= b.size() && verdict == "ok"; ++off) {
            for (std::size_t n = 0; n <= kLongest && off + n <= b.size(); ++n) {
                if (bin::Crc32c(b.data() + off, n) != OneTable(b.data() + off, n)) {
                    verdict = "differs at length " + std::to_string(n) + " offset " + std::to_string(off);
                    break;
                }
            }
        }
        std::printf("%08x %s\n", static_cast<unsigned>(bin::Crc32c(b.data(), b.size())), verdict.c_str());
    }
    return 0;
}
