// 06_output_size.cpp - Attack 6: Attempt massive stdout output
#include <iostream>

int main() {
    // Attempt to print 50MB of data
    char chunk[1024];
    for (int i = 0; i < 1024; ++i) chunk[i] = 'A';
    chunk[1023] = '\n';

    for (int i = 0; i < 50 * 1024; ++i) {
        std::cout.write(chunk, 1024);
    }
    return 0;
}
