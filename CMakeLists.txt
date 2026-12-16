cmake_minimum_required(VERSION 3.25)
project(DeskBrain VERSION 0.1.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

add_library(deskbrain-core
  core/src/dock_model.cpp
  core/src/launchpad.cpp
  core/src/theme.cpp
  core/src/resource_catalog.cpp
  core/src/widget_layout.cpp
  core/src/settings.cpp)
target_include_directories(deskbrain-core PUBLIC core/include)
if(MSVC)
  target_compile_options(deskbrain-core PRIVATE /W4)
else()
  target_compile_options(deskbrain-core PRIVATE -Wall -Wextra)
endif()

# Windows shell skeleton: only built on Windows, never on Linux CI.
if(WIN32)
  add_library(deskbrain-platform-windows
    platform/windows/window_enumeration.cpp
    platform/windows/dock_window.cpp
    platform/windows/taskbar.cpp
    platform/windows/wallpaper_host.cpp
    platform/windows/dynamic_island.cpp)
  target_include_directories(deskbrain-platform-windows PUBLIC platform/windows)
  target_link_libraries(deskbrain-platform-windows PUBLIC deskbrain-core
    PRIVATE user32 shell32 dwmapi psapi ole32)
endif()

enable_testing()
foreach(suite dock_model launchpad theme resource_catalog widget_layout settings)
  add_executable(deskbrain-${suite}-test tests/${suite}_test.cpp)
  target_link_libraries(deskbrain-${suite}-test PRIVATE deskbrain-core)
  add_test(NAME ${suite} COMMAND deskbrain-${suite}-test)
endforeach()
