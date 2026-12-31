#pragma once

#ifdef ENTECPP_EXPORTS
#define ENTECPP_API __declspec(dllexport)
#else
#define ENTECPP_API __declspec(dllimport)
#endif

#include <windows.h>

extern "C" ENTECPP_API int setwallpaper(const WCHAR * folder);
