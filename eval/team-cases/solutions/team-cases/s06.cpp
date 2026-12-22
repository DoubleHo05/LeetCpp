#include <algorithm>
#include <iostream>
#include <vector>

bool contains(const std::vector<int>& values, int target) {
    for (int value : values) {
        if (value == target) return true;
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
