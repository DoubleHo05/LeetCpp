#include <algorithm>
#include <iostream>
#include <vector>

bool contains(const std::vector<int>& values, int target) {
    int lo = 0, hi = static_cast<int>(values.size()) - 1;
    while (lo <= hi) {
        int mid = lo + (hi - lo) / 2;
        if (values[mid] == target) return true;
        if (values[mid] < target) ++lo;
        else --hi;
    }
    return false;
}

int main() {
    int n, target;
    std::cin >> n >> target;
    std::vector<int> values(n);
    for (int& value : values) std::cin >> value;
    std::cout << contains(values, target) << '\n';
}
