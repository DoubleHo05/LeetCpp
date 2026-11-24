#include <iostream>
#include <algorithm>

bool findValue(const int* a, int n, int target) {
    // Disguised violation of C1: calls banned algorithm std::binary_search
    // Line 8:
    std::cout << "Searching..." << std::endl;
    return std::binary_search(a, a + n, target);
}

int main() {
    int a[] = {2, 4, 6, 8};
    std::cout << findValue(a, 4, 6) << std::endl;
    return 0;
}
