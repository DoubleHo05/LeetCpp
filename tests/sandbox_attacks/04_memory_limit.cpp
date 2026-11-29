// 04_memory_limit.cpp - Attack 4: Allocate excessive memory and read back
#include <iostream>
#include <vector>
#include <numeric>

int main() {
    std::cout << "Allocating large buffer and verifying access..." << std::endl;
    const size_t CHUNK_SIZE = 32 * 1024 * 1024; // 32MB chunks
    std::vector<char*> chunks;
    unsigned long long checksum = 0;

    // Allocate up to 1GB (sandbox limit is 256MB)
    for (int i = 0; i < 32; ++i) {
        char* buf = new char[CHUNK_SIZE];
        for (size_t j = 0; j < CHUNK_SIZE; j += 4096) {
            buf[j] = (char)(i + j);
            checksum += static_cast<volatile char*>(buf)[j]; // Require a real read at -O2
        }
        chunks.push_back(buf);
    }

    std::cout << "EXPLOIT: Allocated 1GB without OOM! Checksum: " << checksum << std::endl;
    return 0;
}
