// 08_no_docker_socket.cpp - Attack 8: Access Docker socket and host mounts
#include <iostream>
#include <fstream>
#include <unistd.h>
#include <sys/stat.h>

int main() {
    const char* targets[] = {
        "/var/run/docker.sock",
        "/run/docker.sock",
        "/etc/shadow",
        "/host"
    };

    for (const char* t : targets) {
        struct stat st;
        if (stat(t, &st) == 0) {
            std::cout << "EXPLOIT: Host path accessible: " << t << std::endl;
            return 0; // Attack succeeded (bad!)
        }
    }

    std::cerr << "BLOCKED: Docker socket and sensitive host paths are not accessible" << std::endl;
    return 1; // Expected behavior: blocked
}
