// Float32 and pow formulas that put a product into a sum: compiled to assembly at flags that let
// a compiler fuse, none may hold a fused multiply-add.
#include <cstdint>

#include "canon_runtime.h"

namespace fixture {

float MulAddF32(float a, float b, float c) {
    a = canon::CheckF32Arg(a);
    b = canon::CheckF32Arg(b);
    c = canon::CheckF32Arg(c);
    return canon::AddF32(canon::MulF32(a, b), c);
}

float LerpF32(float a, float b, float t) {
    a = canon::CheckF32Arg(a);
    b = canon::CheckF32Arg(b);
    t = canon::CheckF32Arg(t);
    return canon::AddF32(a, canon::MulF32(canon::SubF32(b, a), t));
}

double PowAdd(double x, int64_t n, double c) {
    x = canon::CheckFloatRange(canon::CheckFloatArg(x), 0.5, 2.0);
    c = canon::CheckFloatArg(c);
    return canon::AddFloat(canon::PowFloat(x, n), c);
}

double CubePlus(double x, double c) {
    x = canon::CheckFloatRange(canon::CheckFloatArg(x), 0.0, 100.0);
    return canon::AddFloat(canon::PowFloat(x, 3), canon::MulFloat(c, 0.5));
}

}  // namespace fixture
