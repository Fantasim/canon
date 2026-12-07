// CODEGEN.md §5.3, §5.9 (DECISIONS 296, 619): Get with a value that is no member aborts: a hole of a direct id, and any value of an empty one, whose ordinal equals the member count.
#include "bk/bk.gen.h"
#include <cstdio>
#include <string>

int main(int argc, char** argv) {
    if (argc > 1 && std::string(argv[1]) == "empty") {
        std::printf("%d\n", static_cast<int>(cd::bk::GetVoids().Get(static_cast<cd::bk::VoidId>(0)).GetCode()));
    } else {
        std::printf("%d\n", static_cast<int>(cd::bk::GetBadges().Get(static_cast<cd::bk::BadgeId>(4)).GetCode()));
    }
    return 0;
}
