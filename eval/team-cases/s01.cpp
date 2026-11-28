#include <iostream>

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
    int a[] = {1, 3, 5, 7, 9};
    std::cout << binarySearch(a, 5, 5) << std::endl;
    return 0;
}
