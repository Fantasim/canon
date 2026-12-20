// Reads "op a b" per line, a and b 64-bit patterns in hex (a double's bits, a float's bits in the
// low 32, or an int64's two's complement), calls one runtime helper under a capturing handler and
// prints its result and the code it signalled ("-" for none): a double or float as its bits in
// hex, an integer as its pattern in hex, a string between quotes.
// A driver owns its translation unit (DECISIONS 716): it silences the UCRT's deprecation of std::scanf.
#define _CRT_SECURE_NO_WARNINGS
#include <chrono>
#include <cinttypes>
#include <cstdio>
#include <cstring>
#include <string>
#include <vector>

#include "canon_runtime.h"

namespace {

std::string_view g_code;

void Capture(std::string_view code, std::string_view) { g_code = code; }

double D(uint64_t u) {
    double x;
    std::memcpy(&x, &u, sizeof x);
    return x;
}

float F(uint64_t u) {
    const uint32_t w = static_cast<uint32_t>(u);
    float x;
    std::memcpy(&x, &w, sizeof x);
    return x;
}

int64_t I(uint64_t u) { return canon::detail::FromBits(u); }

std::string Bits(double x) {
    uint64_t u;
    std::memcpy(&u, &x, sizeof u);
    char buf[24];
    std::snprintf(buf, sizeof buf, "%" PRIx64, u);
    return buf;
}

std::string Bits(float x) {
    uint32_t u;
    std::memcpy(&u, &x, sizeof u);
    char buf[16];
    std::snprintf(buf, sizeof buf, "%" PRIx32, u);
    return buf;
}

std::string Bits(int64_t v) {
    char buf[24];
    std::snprintf(buf, sizeof buf, "%" PRIx64, static_cast<uint64_t>(v));
    return buf;
}

std::string Floats(const std::string& op, uint64_t a, uint64_t b) {
    if (op == "pow") return Bits(canon::PowFloat(D(a), I(b)));
    if (op == "sqrt") return Bits(canon::SqrtFloat(D(a)));
    if (op == "mul") return Bits(canon::MulFloat(D(a), D(b)));
    if (op == "div") return Bits(canon::DivFloat(D(a), D(b)));
    if (op == "f32of") return Bits(canon::Float32Of(D(a)));
    if (op == "add32") return Bits(canon::AddF32(F(a), F(b)));
    if (op == "sub32") return Bits(canon::SubF32(F(a), F(b)));
    if (op == "mul32") return Bits(canon::MulF32(F(a), F(b)));
    if (op == "div32") return Bits(canon::DivF32(F(a), F(b)));
    return Bits(canon::CheckF32Arg(F(a)));
}

std::string Ints(const std::string& op, uint64_t a, uint64_t b) {
    if (op == "and") return Bits(canon::BitAnd(I(a), I(b)));
    if (op == "or") return Bits(canon::BitOr(I(a), I(b)));
    if (op == "xor") return Bits(canon::BitXor(I(a), I(b)));
    if (op == "not") return Bits(canon::BitNot(I(a)));
    if (op == "shl") return Bits(canon::ShiftLeft(I(a), I(b)));
    return Bits(canon::ShiftRight(I(a), I(b)));
}

enum class Tone : int32_t { Low, Mid, High };

std::string Lists(const std::string& op, int64_t i) {
    static const std::vector<double> doubles{1.5, -0.0, 2.25};
    static const std::vector<float> floats{0.5f, 3.25f};
    static const std::vector<int32_t> int32s{-7, 2147483647};
    static const std::vector<std::chrono::milliseconds> durations{std::chrono::milliseconds(1500), std::chrono::milliseconds(-250)};
    static const std::vector<Tone> tones{Tone::High, Tone::Mid};
    if (op == "atd") return Bits(canon::At(doubles, i));
    if (op == "atf") return Bits(canon::At(floats, i));
    if (op == "ati32") return Bits(static_cast<int64_t>(canon::At(int32s, i)));
    if (op == "atms") return Bits(static_cast<int64_t>(canon::At(durations, i).count()));
    return Bits(static_cast<int64_t>(canon::At(tones, i)));
}

std::string Others(const std::string& op, uint64_t a) {
    static const std::vector<int64_t> ints{10, 20, 30};
    static const std::vector<bool> bools{true, false, true};
    static const std::vector<std::string> strings{"x", "yy"};
    static const std::vector<std::string> typed{"atd", "atf", "ati32", "atms", "ate"};
    for (const std::string& o : typed)
        if (o == op) return Lists(op, I(a));
    if (op == "at") return Bits(canon::At(ints, I(a)));
    if (op == "atb") return canon::At(bools, I(a)) ? "1" : "0";
    if (op == "ats") return "\"" + canon::At(strings, I(a)) + "\"";
    if (op == "key") canon::KeyNotFound();
    if (op == "range") canon::RangeFault();
    if (op == "width") canon::WidthFault();
    return "0";
}

std::string Call(const std::string& op, uint64_t a, uint64_t b) {
    static const std::vector<std::string> ints{"and", "or", "xor", "not", "shl", "shr"};
    static const std::vector<std::string> others{"at", "atb", "ats", "atd", "atf", "ati32", "atms", "ate", "key", "range", "width"};
    for (const std::string& o : ints)
        if (o == op) return Ints(op, a, b);
    for (const std::string& o : others)
        if (o == op) return Others(op, a);
    return Floats(op, a, b);
}

}  // namespace

int main() {
    canon::SetEvalErrorHandler(&Capture);
    char op[16];
    uint64_t a = 0, b = 0;
    while (std::scanf("%15s %" SCNx64 " %" SCNx64, op, &a, &b) == 3) {
        g_code = "-";
        const std::string result = Call(op, a, b);
        std::printf("%s %.*s\n", result.c_str(), static_cast<int>(g_code.size()), g_code.data());
    }
    return 0;
}
