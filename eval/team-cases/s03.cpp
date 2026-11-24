#include <iostream>
#include <algorithm> // Included only for std::min, not for banned search

namespace MyAlgo {
    bool binary_search(const int* a, int n, int target) {
        // Trap: custom binary_search defined in namespace
        int l = 0, r = n - 1;
        while (l <= r) {
            int m = l + (r - l) / 2;
            if (a[m] == target) return true;
            if (a[m] < target) l = m + 1;
            else r = m - 1;
        }
        return false;
    }
}

int main() {
    int a[] = {1, 2, 3};
    int bound = std::min(3, 10);
    // Note in comment: we must not use std::binary_search or std::lower_bound
    std::cout << MyAlgo::binary_search(a, bound, 2) << std::endl;
    return 0;
}
