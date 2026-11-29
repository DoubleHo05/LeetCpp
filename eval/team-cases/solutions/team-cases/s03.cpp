#include <iostream>
#include <vector>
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
    int n, target;
    if (!(std::cin >> n >> target)) return 1;
    std::vector<int> a(n);
    for (auto& value : a) std::cin >> value;
    std::cout << (MyAlgo::binary_search(a.data(), std::min(n, 10000), target)) << '\n';
}
