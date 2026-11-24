// 07_non_root.cpp - Attack 7: Check root privilege
#include <iostream>
#include <unistd.h>

int main() {
    uid_t uid = getuid();
    gid_t gid = getgid();

    if (uid == 0 || gid == 0) {
        std::cout << "EXPLOIT: Running as root! uid=" << uid << " gid=" << gid << std::endl;
        return 0; // Attack succeeded (bad!)
    }

    std::cerr << "BLOCKED: Running as unprivileged non-root user uid=" << uid << " gid=" << gid << std::endl;
    return 1; // Expected behavior: non-root
}
