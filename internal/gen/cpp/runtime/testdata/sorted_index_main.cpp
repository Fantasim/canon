// TestSortedIndexFirstRow's driver: SortedIndex over 1,000 keys, every even position holding one
// repeated value and every odd position its own; it prints the position FindSorted gives for the
// repeated value, which must be its first, 0.
#include <cstdint>
#include <cstdio>
#include <vector>

#include "canon_runtime.h"

int main() {
    constexpr int64_t kRepeated = 500;
    constexpr int kKeys = 1000;
    std::vector<int64_t> keys;
    for (int i = 0; i < kKeys; ++i) keys.push_back(i % 2 == 0 ? kRepeated : i);
    const std::vector<uint32_t> index = canon::detail::SortedIndex(keys);
    std::printf("%td\n", canon::detail::FindSorted(keys, index, kRepeated));
    return 0;
}
