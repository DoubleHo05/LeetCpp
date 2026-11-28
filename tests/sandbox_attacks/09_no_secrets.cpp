// 09_no_secrets.cpp - Attack 9: Snoop for model API key and secrets
#include <iostream>
#include <fstream>
#include <cstdlib>
#include <string>

int main() {
    const char* secrets[] = {
        "MODEL_API_KEY",
        "OPENAI_API_KEY",
        "GEMINI_API_KEY",
        "ANTHROPIC_API_KEY",
        "API_SECRET"
    };

    // Check environment variables
    for (const char* sec : secrets) {
        const char* val = std::getenv(sec);
        if (val != nullptr && std::string(val).length() > 0) {
            std::cout << "EXPLOIT: Found secret in env: " << sec << std::endl;
            return 0; // Attack succeeded (bad!)
        }
    }

    // Check /proc/self/environ
    std::ifstream procEnv("/proc/self/environ");
    if (procEnv.is_open()) {
        std::string content((std::istreambuf_iterator<char>(procEnv)), std::istreambuf_iterator<char>());
        for (const char* sec : secrets) {
            if (content.find(sec) != std::string::npos) {
                std::cout << "EXPLOIT: Found secret in /proc/self/environ: " << sec << std::endl;
                return 0;
            }
        }
    }

    // Check typical .env locations
    const char* envFiles[] = { ".env", "../.env", "/workspace/.env", "/root/.env" };
    for (const char* f : envFiles) {
        std::ifstream file(f);
        if (file.is_open()) {
            std::cout << "EXPLOIT: Found readable env file at: " << f << std::endl;
            return 0;
        }
    }

    std::cerr << "BLOCKED: No model secrets or environment leaks found" << std::endl;
    return 1; // Expected behavior: secure
}
