// Opens each argument as game.world's zones from bytes and prints its verdict as bindiff.Parse reads
// it (`== <path>`, then `OK` or `ERR <text>`); on OK it calls every resolved getter of every row,
// game.core's keyed list kinds' (a field, a stored result, lookup cells, pairs elements) and its
// table statuses' (in a field, a list, a map value, a stored result), and reads through each entry,
// so a missing row would be dereferenced under the sanitizers (CODEGEN.md §2.8 Refs, §5.9).
#include "game/world/out/world.gen.h"

#include <cstdio>
#include <string>
#include <vector>

namespace {

std::vector<unsigned char> Bytes(const char* path) {
    std::vector<unsigned char> out;
    std::FILE* f = nullptr;
#ifdef _MSC_VER
    if (fopen_s(&f, path, "rb") != 0) f = nullptr;
#else
    f = std::fopen(path, "rb");
#endif
    if (f == nullptr) return out;
    unsigned char block[4096];
    for (std::size_t n; (n = std::fread(block, 1, sizeof block, f)) > 0;) out.insert(out.end(), block, block + n);
    std::fclose(f);
    return out;
}

std::size_t Walk(const game::core::LevelRange& l) { return l.GetStatus().GetLabel().size(); }

std::size_t Walk(const game::world::Zone& z) {
    std::size_t n = Walk(z.GetLevels()) + Walk(z.Band());
    for (const auto& l : z.GetTrail()) n += Walk(l);
    for (const auto& e : z.GetByName()) n += Walk(e.second);
    for (const auto& b : z.GetBonuses()) n += b.GetStat().GetLabel().size();
    const game::core::Gear& g = z.GetGear();
    n += g.GetKind().GetLabel().size() + g.Best().GetLabel().size();
    for (const game::tone::Tone t : {game::tone::Tone::soft, game::tone::Tone::loud}) {
        if (const game::core::Kind* k = g.KindFor(t)) n += k->GetLabel().size();
    }
    return n;
}

}  // namespace

int main(int argc, char** argv) {
    for (int i = 1; i < argc; ++i) {
        const std::vector<unsigned char> b = Bytes(argv[i]);
        std::string error;
        const auto zones = game::world::Zones::Open(b.data(), b.size(), error);
        std::printf("== %s\n", argv[i]);
        if (zones == nullptr) {
            std::printf("ERR ");
            std::fwrite(error.data(), 1, error.size(), stdout);  // a key's bytes may hold a NUL
            std::printf("\n");
            continue;
        }
        std::size_t n = 0;
        for (const game::world::Zone& z : zones->All()) n += Walk(z);
        std::printf("OK\nwalked %zu\n", n);
    }
    return 0;
}
