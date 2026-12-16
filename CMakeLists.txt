cmake_minimum_required(VERSION 3.25)
project(DeskBrain VERSION 0.8.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

add_library(deskbrain-core
  core/src/dock_model.cpp
  core/src/launchpad.cpp
  core/src/theme.cpp
  core/src/resource_catalog.cpp
  core/src/widget_layout.cpp
  core/src/settings.cpp
  core/src/taskbar_policy.cpp
  core/src/display_layout.cpp
  core/src/dynamic_wallpaper.cpp
  core/src/plugin_registry.cpp
  core/src/widget_data.cpp
  core/src/dynamic_island.cpp
  core/src/desktop_organizer.cpp
  core/src/pack_manager.cpp
  core/src/media_session.cpp
  core/src/lyrics.cpp
  core/src/audio_visualizer.cpp
  core/src/backup.cpp
  core/src/profiles.cpp)
target_include_directories(deskbrain-core PUBLIC core/include)
if(MSVC)
  # Sources are UTF-8 (Chinese UI strings) without BOM: without /utf-8
  # MSVC reads them in the system codepage and mangles/errors (C4819).
  target_compile_options(deskbrain-core PRIVATE /W4 /utf-8)
else()
  target_compile_options(deskbrain-core PRIVATE -Wall -Wextra)
endif()

# Windows shell: only built on Windows, never on Linux CI.
if(WIN32)
  add_library(deskbrain-platform-windows
    platform/windows/window_enumeration.cpp
    platform/windows/dock_window.cpp
    platform/windows/launchpad_window.cpp
    platform/windows/taskbar_guard.cpp
    platform/windows/app_services.cpp
    platform/windows/wallpaper_host.cpp
    platform/windows/widget_host.cpp
    platform/windows/island_window.cpp
    platform/windows/fence_window.cpp
    platform/windows/desktop_scan.cpp
    platform/windows/pack_import.cpp
    platform/windows/media_control.cpp
    platform/windows/settings_window.cpp)
  target_include_directories(deskbrain-platform-windows PUBLIC platform/windows)
  target_compile_definitions(deskbrain-platform-windows PRIVATE
    UNICODE _UNICODE NOMINMAX WIN32_LEAN_AND_MEAN
    WINVER=0x0A00 _WIN32_WINNT=0x0A00) # Windows 10 APIs (DPI V2, GSMTC)
  if(MSVC)
    target_compile_options(deskbrain-platform-windows PRIVATE /W4 /utf-8)
  endif()
  target_link_libraries(deskbrain-platform-windows PUBLIC deskbrain-core
    PRIVATE user32 gdi32 gdiplus shell32 dwmapi psapi ole32 advapi32 comctl32 wtsapi32 comdlg32 bcrypt runtimeobject windowsapp uuid)
  add_executable(desk-brain WIN32 apps/deskbrain/main.cpp)
  target_compile_definitions(desk-brain PRIVATE
    UNICODE _UNICODE NOMINMAX WIN32_LEAN_AND_MEAN
    WINVER=0x0A00 _WIN32_WINNT=0x0A00)
  if(MSVC)
    target_compile_options(desk-brain PRIVATE /W4 /utf-8)
  endif()
  target_link_libraries(desk-brain PRIVATE deskbrain-platform-windows
    user32 shell32 ole32 advapi32)
endif()

enable_testing()
foreach(suite dock_model launchpad theme resource_catalog widget_layout settings taskbar_policy display_layout dynamic_wallpaper plugin_registry widget_data dynamic_island desktop_organizer pack_manager media_session lyrics audio_visualizer backup profiles)
  add_executable(deskbrain-${suite}-test tests/${suite}_test.cpp)
  target_link_libraries(deskbrain-${suite}-test PRIVATE deskbrain-core)
  add_test(NAME ${suite} COMMAND deskbrain-${suite}-test)
endforeach()
