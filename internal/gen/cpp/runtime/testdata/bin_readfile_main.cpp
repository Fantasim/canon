// TestBinReadFileLength's and TestBinReadFileFailures's driver. Each input line is tab-separated:
// "file" and a path, read through ReadFile then ReadHead as vector 1's reader with the path as its
// label, printing "<bytes kept><TAB><text or ok>"; or "size" and a length given to ReadHead with no
// bytes at all, printing its text.
#include <cstdint>
#include <iostream>
#include <sstream>
#include <string>
#include <vector>

#include "canon_runtime_bin.h"

namespace bin = canon::bin;

int main() {
    bin::Expect want;
    want.schema = "vec.Scalars@a1874cf7";
    std::string line;
    while (std::getline(std::cin, line)) {
        const std::size_t tab = line.find('\t');
        const std::string mode = line.substr(0, tab);
        const std::string arg = line.substr(tab + 1);
        bin::Refusal r;
        bin::Head h;
        if (mode == "size") {
            const bool ok = bin::ReadHead(nullptr, std::stoull(arg), want, h, r);
            std::cout << (ok ? std::string("ok") : bin::Render(r, "x.cbin")) << "\n";
            continue;
        }
        std::vector<unsigned char> bytes;
        uint64_t size = 0;
        std::string error;
        if (!bin::ReadFile(arg, bytes, size, error)) {
            std::cout << error << "\n";
            continue;
        }
        const bool ok = bin::ReadHead(bytes.data(), size, want, h, r);
        std::cout << bytes.size() << "\t" << (ok ? std::string("ok") : bin::Render(r, arg)) << "\n";
    }
    return 0;
}
