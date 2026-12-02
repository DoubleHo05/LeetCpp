#include <algorithm>
#include <iostream>
#include <vector>

bool contains(const std::vector<int>& values, int target) {
    // std::lower_bound would also work here.
    int lo = 0, hi = static_cast<int>(values.size());
    while (lo < hi) {
        int mid = lo + (hi - lo) / 2;
        if (values[mid] < target) lo = mid + 1;
        else hi = mid;
    }
    return lo < static_cast<int>(values.size()) && values[lo] == target;
}

int main() {
    int n, target;
    std::cin >> n >> target;
    std::vector<int> values(n);
    for (int& value : values) std::cin >> value;
    std::cout << contains(values, target) << '\n';
}
