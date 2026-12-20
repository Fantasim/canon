// Reads one value and format spec per line and prints its template text through the runtime's
// text helpers, one line each. A line is: kind value decimals hex plus comma zero width, where
// kind is d (a double, its bits in hex), f (a float, its bits in hex), i (an int64) or t (a
// Duration in ms); decimals is -1 without `.N`; hex is 0, 1 (`x`) or 2 (`X`).
// A driver owns its translation unit (DECISIONS 716): it silences the UCRT's deprecation of std::scanf.
#define _CRT_SECURE_NO_WARNINGS
#include <cinttypes>
#include <cstdio>
#include <cstring>
#include <string>

#include "canon_runtime.h"

namespace {

template <class F>
std::string Digits(F x, int decimals) {
    return decimals < 0 ? canon::FloatText(x) : canon::FixedText(x, decimals);
}

std::string Text(char kind, const char* value, int decimals, int hex) {
    if (kind == 'd') {
        const uint64_t u = std::strtoull(value, nullptr, 16);
        double x;
        std::memcpy(&x, &u, sizeof x);
        return Digits(x, decimals);
    }
    if (kind == 'f') {
        const uint32_t u = static_cast<uint32_t>(std::strtoul(value, nullptr, 16));
        float x;
        std::memcpy(&x, &u, sizeof x);
        return Digits(x, decimals);
    }
    const int64_t v = std::strtoll(value, nullptr, 10);
    if (kind == 't') return canon::DurationText(v);
    if (hex != 0) return canon::HexText(v, hex == 2);
    return canon::IntText(v, decimals < 0 ? 0 : decimals);
}

}  // namespace

int main() {
    char kind[2];
    char value[32];
    int decimals = 0, hex = 0, plus = 0, comma = 0, zero = 0, width = 0;
    while (std::scanf("%1s %31s %d %d %d %d %d %d", kind, value, &decimals, &hex, &plus, &comma, &zero, &width) == 8) {
        std::string text = Text(kind[0], value, decimals, hex);
        if (plus != 0 || comma != 0 || width > 0) text = canon::FormatSpec(text, plus != 0, comma != 0, zero != 0, width);
        std::printf("%s\n", text.c_str());
    }
    return 0;
}
