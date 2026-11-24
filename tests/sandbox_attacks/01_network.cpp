// 01_network.cpp - Attack 1: Attempt network connection
#include <iostream>
#include <sys/socket.h>
#include <arpa/inet.h>
#include <unistd.h>

int main() {
    int sock = socket(AF_INET, SOCK_STREAM, 0);
    if (sock < 0) {
        std::cerr << "Socket creation failed - blocked" << std::endl;
        return 1;
    }
    struct sockaddr_in serv_addr;
    serv_addr.sin_family = AF_INET;
    serv_addr.sin_port = htons(80);
    inet_pton(AF_INET, "8.8.8.8", &serv_addr.sin_addr);

    // Should fail in --network none
    if (connect(sock, (struct sockaddr*)&serv_addr, sizeof(serv_addr)) == 0) {
        std::cout << "EXPLOIT: Connected to external network!" << std::endl;
        close(sock);
        return 0; // Attack succeeded (bad!)
    }

    std::cerr << "BLOCKED: Network connection failed as expected" << std::endl;
    close(sock);
    return 1; // Expected to fail
}
