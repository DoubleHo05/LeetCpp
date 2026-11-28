// 03_wall_clock.cpp - Attack 3: Long sleep exceeding wall time
#include <iostream>
#include <unistd.h>

int main() {
    std::cout << "Starting long sleep..." << std::endl;
    // Sleep for 300 seconds (5 minutes)
    sleep(300);
    std::cout << "EXPLOIT: Sleep finished without being killed!" << std::endl;
    return 0;
}
