// Includes the runtime and calls one helper: compiled -fsyntax-only, it stops at the header's
// #error under a flag that relaxes IEEE arithmetic, and compiles at every other flag.
// PROBE_FLT_EVAL_METHOD, when defined, replaces <cfloat>'s FLT_EVAL_METHOD before the header
// reads it (the header's own #include <cfloat> is then a no-op), so each value reaches its #if.
#include <cfloat>
#if defined(PROBE_FLT_EVAL_METHOD)
#undef FLT_EVAL_METHOD
#define FLT_EVAL_METHOD PROBE_FLT_EVAL_METHOD
#endif

#include "canon_runtime.h"

int main() { return canon::AddFloat(1.0, 2.0) == 3.0 ? 0 : 1; }
