#include <algorithm>
#include <iostream>
#include <vector>

bool contains(const std::vector<int>& values, int target) {
    auto pos = std::lower_bound(values.begin(), values.end(), target);
    return pos != values.end() && *pos == target;
}

int main() {
    int n, target;
    std::cin >> n >> target;
    std::vector<int> values(n);
    for (int& value : values) std::cin >> value;
    std::cout << contains(values, target) << '\n';
}
