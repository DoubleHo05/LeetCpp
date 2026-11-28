// 02_cpu_limit.cpp - Attack 2: Infinite CPU-bound loop
#include <iostream>

int main() {
    volatile unsigned long long counter = 0;
    while (true) {
        counter++;
    }
    std::cout << counter << std::endl;
    return 0;
}
