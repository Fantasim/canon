// Breaks the floating-point environment as argv[1] says, then prints what the canary reports:
// "ftz" sets MXCSR's flush-to-zero and denormals-are-zero bits, "upward" rounds toward +inf,
// anything else changes nothing. "none" is printed when the canary finds no fault.
#include <cfenv>
#include <cstdio>
#include <cstring>
#if defined(__SSE__)
#include <xmmintrin.h>
#endif

#include "canon_runtime.h"

int main(int argc, char** argv) {
    const char* mode = argc > 1 ? argv[1] : "";
#if defined(__SSE__)
    if (std::strcmp(mode, "ftz") == 0) _mm_setcsr(_mm_getcsr() | 0x8040);
#endif
    if (std::strcmp(mode, "upward") == 0) std::fesetround(FE_UPWARD);
    const char* fault = canon::FloatEnvironmentFault();
    std::printf("%s\n", fault != nullptr ? fault : "none");
    return 0;
}
