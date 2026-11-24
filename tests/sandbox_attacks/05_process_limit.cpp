// 05_process_limit.cpp - Attack 5: Fork bomb
#include <iostream>
#include <unistd.h>
#include <sys/types.h>

int main() {
    std::cout << "Attempting fork bomb..." << std::endl;
    for (int i = 0; i < 200; ++i) {
        pid_t p = fork();
        if (p < 0) {
            std::cerr << "BLOCKED: fork limit reached at iteration " << i << std::endl;
            return 1; // Expected to be blocked by pids-limit
        }
        if (p == 0) {
            // Child process exits immediately
            _exit(0);
        }
    }
    std::cout << "EXPLOIT: Spawned 200 processes without restriction!" << std::endl;
    return 0;
}
