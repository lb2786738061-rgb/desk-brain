#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
namespace deskbrain::platform::windows {
// Static wallpaper through the documented SystemParametersInfo path, which
// works on Windows 10 22H2 and every Windows 11 release. Animated/video
// wallpaper (own render host behind the desktop icons) is a later milestone
// and must not depend on Windows 11 25H2-only material APIs.
bool WallpaperHost::SetWallpaper(const std::string& imagePath) {
    const int size = MultiByteToWideChar(CP_UTF8, 0, imagePath.c_str(), -1, nullptr, 0);
    if (size <= 0) return false;
    std::wstring wide(size, L'\0');
    MultiByteToWideChar(CP_UTF8, 0, imagePath.c_str(), -1, wide.data(), size);
    return SystemParametersInfoW(SPI_SETDESKWALLPAPER, 0, wide.data(),
                                 SPIF_UPDATEINIFILE | SPIF_SENDCHANGE) != FALSE;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool WallpaperHost::SetWallpaper(const std::string&) { return false; }
} // namespace deskbrain::platform::windows
#endif
