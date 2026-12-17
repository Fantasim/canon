// Reads each argument, the path of a file holding a demo.clock ClockDoc, with the generated C++
// types-mode decoder of demo.clock (CODEGEN.md §5.13), through Parse, and prints one line per
// argument: the first decoder error, or the milliseconds of each Duration field. The C++ twin of
// clock_main.go (TestSourceDurationParity).
#include "clock.gen.h"

#include <cstdio>
#include <fstream>
#include <iterator>
#include <optional>
#include <string>

int main(int argc, char** argv) {
    for (int i = 1; i < argc; ++i) {
        std::ifstream in(argv[i], std::ios::binary);
        if (!in) return 100;
        const std::string text((std::istreambuf_iterator<char>(in)), std::istreambuf_iterator<char>());
        std::string error;
        const std::optional<demo::clock::ClockDoc> doc = demo::clock::ClockDoc::Parse(text, error);
        if (!doc) {
            std::printf("%s\n", error.c_str());
            continue;
        }
        const demo::clock::Clock& v = doc->GetValue();
        const auto maybe = v.GetMaybe();
        const auto* wait = v.GetEvent().AsWait();
        std::printf("millis=%lld secs=%lld mins=%lld hours=%lld days=%lld waits=%lld maybe=%s legacy=%lld after=%lld\n",
                    static_cast<long long>(v.GetMillis().count()), static_cast<long long>(v.GetSecs().count()),
                    static_cast<long long>(v.GetMins().count()), static_cast<long long>(v.GetHours().count()),
                    static_cast<long long>(v.GetDays().count()), static_cast<long long>(v.GetWaits().at(0).count()),
                    maybe ? std::to_string(maybe->count()).c_str() : "none", static_cast<long long>(v.GetLegacyDelay().count()),
                    static_cast<long long>(wait != nullptr ? wait->GetAfter().count() : -1));
    }
    return 0;
}
