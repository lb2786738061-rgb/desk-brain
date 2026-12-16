#pragma once
#include <cstdio>
#include <string>
namespace dbtest {
inline int& Failures() { static int n = 0; return n; }
inline int& Checks() { static int n = 0; return n; }
inline void Check(bool ok, const char* expr, const char* file, int line) {
    ++Checks();
    if (!ok) {
        ++Failures();
        std::printf("FAIL %s:%d: %s\n", file, line, expr);
    }
}
inline int Report(const char* suite) {
    std::printf("[%s] %d checks, %d failures\n", suite, Checks(), Failures());
    return Failures() == 0 ? 0 : 1;
}
} // namespace dbtest
#define CHECK(expr) ::dbtest::Check(static_cast<bool>(expr), #expr, __FILE__, __LINE__)
