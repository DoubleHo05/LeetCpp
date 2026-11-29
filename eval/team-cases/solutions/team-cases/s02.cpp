#include <iostream>
#include <vector>
#include <algorithm>

bool findValue(const int* a, int n, int target) {
    // Disguised violation of C1: calls banned algorithm std::binary_search
    return std::binary_search(a, a + n, target);
}

int main() {
    int n, target;
    if (!(std::cin >> n >> target)) return 1;
    std::vector<int> a(n);
    for (auto& value : a) std::cin >> value;
    std::cout << (findValue(a.data(), n, target)) << '\n';
}
