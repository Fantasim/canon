// The fnresult fixture's public functions under a handler that returns: each returns its declared
// type whatever its class, takes int64_t, checks its argument on entry and converts its result
// after the exit check; a translated body calls a split fn's pure function; the conformance test,
// which calls the pure functions, passes (DECISIONS 644).
#include "p/p.gen.h"

#include <chrono>
#include <cstdint>
#include <cstdio>
#include <optional>
#include <string>
#include <type_traits>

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

template <typename T>
std::string Opt(const std::optional<T>& v) { return v ? Int(*v) : "none"; }

}  // namespace

using namespace fr::p;

static_assert(std::is_same_v<decltype(FU8(0)), uint8_t> && std::is_same_v<decltype(GU8(0)), uint8_t>);
static_assert(std::is_same_v<decltype(FI8(0)), std::optional<int8_t>> && std::is_same_v<decltype(GI8(0)), std::optional<int8_t>>);
static_assert(std::is_same_v<decltype(FDur(0)), std::chrono::milliseconds> && std::is_same_v<decltype(GDur(0)), std::chrono::milliseconds>);
static_assert(std::is_same_v<decltype(FI32(0)), int32_t> && std::is_same_v<decltype(GI32(0)), int32_t>);
static_assert(std::is_same_v<decltype(FPair(0, 0)), uint8_t> && std::is_same_v<decltype(GPair(0, 0)), uint8_t>);
static_assert(std::is_same_v<decltype(Wide(0, 0)), uint16_t> && std::is_same_v<decltype(A(0)), uint8_t>);
static_assert(std::is_same_v<decltype(C(0)), std::chrono::milliseconds> && std::is_same_v<decltype(D(0)), std::chrono::milliseconds>);

int main() {
    canon::SetEvalErrorHandler(&Record);
    Show("fU8(300)", Int(FU8(300)));
    Show("gU8(300)", Int(GU8(300)));
    Show("gU8(8192)", Int(GU8(8192)));
    Code("fU8(8192)", FU8(8192));
    Code("gU8(8193)", GU8(8193));
    Show("fI8(5)", Opt(FI8(5)));
    Show("gI8(5)", Opt(GI8(5)));
    Show("gI8(200)", Opt(GI8(200)));
    Show("fDur(3)", Int(FDur(3).count()));
    Show("gDur(3)", Int(GDur(3).count()));
    Code("gDur(-1)", GDur(-1));
    Show("fI32(8000)", Int(FI32(8000)));
    Show("gI32(8192)", Int(GI32(8192)));
    Show("fPair(31, 255)", Int(FPair(31, 255)));
    Show("gPair(32, 255)", Int(GPair(32, 255)));
    Code("gPair(0, 256)", GPair(0, 256));
    Code("gPair(33, 0)", GPair(33, 0));
    Show("wide(65535, 0)", Int(Wide(65535, 0)));
    Code("wide(65536, 1)", Wide(65536, 1));
    Code("wide(0, 128)", Wide(0, 128));
    Code("wide(0, -1)", Wide(0, -1));
    Show("a(300)", Int(A(300)));
    Show("b(300)", Int(B(300)));
    Code("b(-1)", B(-1));
    Show("c(2)", Int(C(2).count()));
    Show("d(5)", Int(D(5).count()));
    Code("d(9223372036854)", D(9223372036854));
    std::printf("failures: %d\n", conformance::RunPConformance());
    return 0;
}
