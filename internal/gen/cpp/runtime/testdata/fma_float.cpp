// The pure functions generated for a package of Float formulas that put a product into a sum
// (v0.4 research P6's fixture): compiled to assembly at flags that let a compiler fuse, none may
// hold a fused multiply-add.
#include <cstdint>

#include "canon_runtime.h"

namespace fixture {

double MulAdd(double a, double b, double c) {
    a = canon::CheckFloatArg(a);
    b = canon::CheckFloatArg(b);
    c = canon::CheckFloatArg(c);
    return canon::AddFloat(canon::MulFloat(a, b), c);
}

double MulSub(double a, double b, double c) {
    a = canon::CheckFloatArg(a);
    b = canon::CheckFloatArg(b);
    c = canon::CheckFloatArg(c);
    return canon::SubFloat(canon::MulFloat(a, b), c);
}

double SubMul(double a, double b, double c) {
    a = canon::CheckFloatArg(a);
    b = canon::CheckFloatArg(b);
    c = canon::CheckFloatArg(c);
    return canon::SubFloat(c, canon::MulFloat(a, b));
}

double Det(double a, double b, double c, double d) {
    a = canon::CheckFloatArg(a);
    b = canon::CheckFloatArg(b);
    c = canon::CheckFloatArg(c);
    d = canon::CheckFloatArg(d);
    const double t1 = canon::MulFloat(a, b);
    const double t2 = canon::MulFloat(c, d);
    return canon::SubFloat(t1, t2);
}

double Lerp(double a, double b, double t) {
    a = canon::CheckFloatArg(a);
    b = canon::CheckFloatArg(b);
    t = canon::CheckFloatArg(t);
    return canon::AddFloat(a, canon::MulFloat(canon::SubFloat(b, a), t));
}

double Refined(double x, double y, double z) {
    x = canon::CheckFloatRange(canon::CheckFloatArg(x), 0.0, 100.0);
    y = canon::CheckFloatRange(canon::CheckFloatArg(y), 0.0, 100.0);
    z = canon::CheckFloatRange(canon::CheckFloatArg(z), 0.0, 100.0);
    return canon::AddFloat(canon::MulFloat(x, y), z);
}

double ViaLet(double a, double b, double c) {
    a = canon::CheckFloatArg(a);
    b = canon::CheckFloatArg(b);
    c = canon::CheckFloatArg(c);
    const double p = canon::MulFloat(a, b);
    return canon::AddFloat(p, c);
}

double Bonus(int64_t level) { return canon::AddFloat(canon::MulFloat(canon::IntToFloat(level), 0.05), 1.0); }

double RefinedLit(double x) {
    x = canon::CheckFloatRange(canon::CheckFloatArg(x), 0.0, 100.0);
    return canon::AddFloat(canon::MulFloat(x, 1.1), 0.3);
}

double RefinedLevel(int64_t level) {
    level = canon::CheckIntRange(level, 1, 150);
    return canon::AddFloat(canon::MulFloat(canon::IntToFloat(level), 0.1), 0.7);
}

double Ratio(int64_t a, int64_t b, double k) {
    k = canon::CheckFloatArg(k);
    return canon::AddFloat(canon::MulFloat(canon::DivDuration(a, b), k), 0.5);
}

}  // namespace fixture
