// The fnparams fixture's public functions under a handler that returns: each takes the pure
// parameter types (a Duration's milliseconds, an optional's std::optional, a String's
// std::string_view, a Float32's float, an enum, a list), checks its argument on entry and converts
// its result after the exit check; an optional sized result converts through std::optional's
// converting constructor (DECISIONS 644).
#include "p/p.gen.h"

#include <cstdint>
#include <cstdio>
#include <optional>
#include <string>
#include <type_traits>
#include <vector>

namespace {

std::string g_codes;

void Record(std::string_view code, std::string_view /*message*/) {
    g_codes += g_codes.empty() ? "" : " ";
    g_codes += std::string(code);
}

void Show(const char* call, const std::string& value) {
    std::printf("%s = %s [%s]\n", call, value.c_str(), g_codes.c_str());
    g_codes.clear();
}

template <typename T>
void Code(const char* call, const T& /*value*/) {
    std::printf("%s [%s]\n", call, g_codes.c_str());
    g_codes.clear();
}

std::string Int(long long v) { return std::to_string(v); }

}  // namespace

using namespace fp::p;

static_assert(std::is_same_v<decltype(PDur(0)), uint8_t> && std::is_same_v<decltype(PStr("")), uint8_t>);
static_assert(std::is_same_v<decltype(POpt(0, std::nullopt)), uint8_t> && std::is_same_v<decltype(PF32(0.0f)), uint8_t>);
static_assert(std::is_same_v<decltype(PHue(Hue::red, 0)), uint8_t> && std::is_same_v<decltype(PList({})), uint8_t>);
static_assert(std::is_same_v<decltype(PRes(0)), std::optional<int8_t>>);

int main() {
    canon::SetEvalErrorHandler(&Record);
    Show("pDur(2000)", Int(PDur(2000)));
    Show("pDur(1000)", Int(PDur(1000)));
    Show("pOpt(0, 5)", Int(POpt(0, 5)));
    Show("pOpt(0, none)", Int(POpt(0, std::nullopt)));
    Code("pOpt(0, 256)", POpt(0, 256));
    Show("pStr(ab)", Int(PStr("ab")));
    Show("pStr(x)", Int(PStr("x")));
    Show("pF32(2)", Int(PF32(2.0f)));
    Show("pF32(1)", Int(PF32(1.0f)));
    Show("pHue(green, 7)", Int(PHue(Hue::green, 7)));
    Show("pHue(red, 7)", Int(PHue(Hue::red, 7)));
    Code("pHue(green, 254)", PHue(Hue::green, 254));
    Show("pList(1, 2, 3)", Int(PList({1, 2, 3})));
    Show("pRes(5)", PRes(5) ? Int(*PRes(5)) : "none");
    Show("pRes(200)", PRes(200) ? Int(*PRes(200)) : "none");
    Code("pRes(-200)", PRes(-200));
    return 0;
}
