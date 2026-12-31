#include "pch.h"
#include "ente-cpp.h";

#include <windows.h>
#include <shtypes.h>
#include <stdio.h>

#include <shobjidl_core.h>
#include <shlobj_core.h>

// https://github.com/mvaneerde/blog/blob/develop/desktopwallpaper/desktopwallpaper/main.cpp

class Cleanup {
public:
	Cleanup(IUnknown* p) : m_p(p) {}
	~Cleanup() {
		if (NULL != m_p)
			m_p->Release();
		CoUninitialize();
	}
private:
	IUnknown* m_p;
};

int setwallpaper(const WCHAR* folder) {
	if (FAILED(CoInitialize(NULL))) return -1;
	IDesktopWallpaper* wallpaper = NULL;
	if (FAILED(CoCreateInstance(__uuidof(DesktopWallpaper), NULL, CLSCTX_ALL, IID_PPV_ARGS(&wallpaper)))) return -1;
	Cleanup wallpaperCleanup(wallpaper);

	ITEMIDLIST* folderId = ILCreateFromPath(folder);

	const unsigned int idcount = 1;
	PCIDLIST_ABSOLUTE folderPCID[idcount];
	folderPCID[0] = folderId;

	IShellItemArray* items;
	SHCreateShellItemArrayFromIDLists(idcount, folderPCID, &items);
	if (S_OK != wallpaper->SetSlideshow(items)) { return 1; }

	DESKTOP_SLIDESHOW_OPTIONS options = DSO_SHUFFLEIMAGES;
	unsigned int ms = 5 * 60 * 1000;
	if (S_OK != wallpaper->SetSlideshowOptions(options, ms)) { return 2; }

	return 0;
}
