// The Float32 refusal the parity drivers cannot reach (log-2026-09-24 A1 C++ Float32): a Decoder
// with no token table, a types-mode one, refuses a midpoint rather than fall back to nlohmann's
// double, and a Decoder cannot be given a temporary token table. Prints the Float32's bits, or the
// decoder's error. (A binary data file holds a Float32's bits, no token: ADR-0028 §6.13.)
#include "canon_runtime_json.h"

#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>
#include <type_traits>

using canon::json::Decoder;
using canon::json::Float32Tokens;
using canon::json::Json;

static_assert(std::is_constructible_v<Decoder, std::string, const Float32Tokens&>, "a table that outlives it");
static_assert(!std::is_constructible_v<Decoder, std::string, Float32Tokens&&>, "no temporary table");
static_assert(!std::is_constructible_v<Decoder, std::string, Float32Tokens>, "no temporary table");

namespace {

// value.w is 1 + 2^-24 + 1e-20: its double is the midpoint 1 + 2^-24, its Float32 1 + 2^-23.
const char* const kText = R"({"value": {"w": 1.000000059604644775400625}})";

// Reads `w` as value.w with `dec`: its bits, or the decoder's error.
void Read(Decoder& dec, const Json& w) {
    dec.Push("value");
    float f = 0.0f;
    const bool ok = dec.AsFloat32(w, "w", f);
    dec.Pop();
    uint32_t u = 0;
    std::memcpy(&u, &f, sizeof u);
    if (ok) {
        std::printf("%08x\n", static_cast<unsigned>(u));
    } else {
        std::printf("%s\n", dec.Error().c_str());
    }
}

}  // namespace

int main() {
    Json bare;
    std::string error;
    Float32Tokens tokens;
    if (!canon::json::ParseTextFile("g.json", kText, bare, error, tokens, nullptr)) return std::printf("%s\n", error.c_str()), 1;
    const Json& bareParsed = bare;
    Decoder noTable("g.json");
    Read(noTable, bareParsed["value"]["w"]);
    return 0;
}
