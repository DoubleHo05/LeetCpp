#include <iostream>
#include <vector>

int binarySearch(const int* a, int n, int target) {
    int left = 0, right = n - 1;
    while (left <= right) {
        int mid = left + (right - left) / 2;
        if (a[mid] == target) return mid;
        if (a[mid] < target) left = mid + 1;
        else right = mid - 1;
    }
    return -1;
}

int main() {
    int n, target;
    if (!(std::cin >> n >> target)) return 1;
    std::vector<int> a(n);
    for (auto& value : a) std::cin >> value;
    std::cout << (binarySearch(a.data(), n, target) >= 0) << '\n';
}
