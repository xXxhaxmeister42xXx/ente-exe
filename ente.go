package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"
	"path/filepath"

	"reflect"
	"time"

	"regexp"
	"encoding/json"
	neturl "net/url"
	"net/http"
	
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	
	"syscall"
	"unsafe"
	"embed"
)

var DEBUG = false

const SOUND_QUACK = "quack.wav"
const SOUND_NOTIFY = "notification.wav"
const SOUND_LOGON = "logon.wav"
const SOUND_LOGOFF = "logout.wav"
const SOUND_UNLOCK = "unlock.wav"
const SOUND_CRITICAL = "critical.wav"
const SOUND_DEVICE_CON = "connect.wav"
const SOUND_DEVICE_DIS = "disconnect.wav"
const SOUND_BATTERY = "battery.wav"

const ENTE_DLL = "ente-cpp-x86.dll"
const ENTE_DLL_SETWALLPAPER = "setwallpaper"
const EMBEDFOLDER_SOUNDS = "sounds"

//go:embed ente-cpp-x86.dll
//go:embed sounds/*.wav
var content embed.FS

const ENTE_IMAGE_MIN = 10
const ENTE_IMAGE_MAX = 40
const ENTE_IMAGE_MINW = 1920
const ENTE_IMAGE_MINH = 1080

func main() {
	if runtime.GOOS != "windows" {
		log.Println("Messing with Windows will most likely only work on Windows. Quack!")
		os.Exit(0)
	}
	
	// windows uses (null) for the user defined sound profile
	const enteTargetScheme string = "(null)"
	// custom names seem to work as well, so ente.exe could create a whole new key set
	// but this doesnt really seem to be a workaround for the only-one-additional-scheme limitation anyway
	// const enteTargetScheme string = "ente"
	
	const enteFolderName string = ".ente"
	
	userdir, err := os.UserHomeDir()
	if err != nil {
		log.Println("Unable to determine user home directory", err)
		os.Exit(1)
	}
	
	// create main file directory (images)
	entendir := filepath.Join(userdir, enteFolderName)
	edex, err := pathExists(entendir)
	if err != nil {
		log.Println("Unable to check directory " + entendir, err)
		os.Exit(2)
	}
	if !edex {
		err := os.Mkdir(entendir, os.ModeSticky | os.ModePerm)
		if err != nil {
			log.Println("Unable to create directory " + entendir, err)
			os.Exit(2)
		}
	}
	
	// additional support file directory
	entendatadir := filepath.Join(entendir, `data`)
	ddex, err := pathExists(entendatadir)
	if err != nil {
		log.Println("Unable to check directory " + entendatadir, err)
		os.Exit(2)
	}
	if !ddex {
		err := os.Mkdir(entendatadir, os.ModeSticky | os.ModePerm)
		if err != nil {
			log.Println("Unable to create directory " + entendatadir, err)
			os.Exit(2)
		}
	}
	
	if !checkOrUnpackDll(entendatadir) {
		log.Println("Support file " + ENTE_DLL + " is required to update desktop settings")
		os.Exit(3)
	}
	if !checkOrUnpackSounds(entendatadir) {
		log.Println("Support audio files are required to update sound scheme")
		os.Exit(4)
	}
	
	enteSounds(entendatadir, enteTargetScheme)
	
	// doesnt really work like its supposed to with Win 10 :/
	// enteSoundsStartup(entendatadir, userdir)
	
	// yes, the only purpose of this popup is to quack
	titlePtr := syscall.StringToUTF16Ptr("ente.exe")
	textPtr := syscall.StringToUTF16Ptr("If you proceed this will likely disturb your user experience and frequently cause quack sounds")
	windows.MessageBox(0, textPtr, titlePtr, windows.MB_OKCANCEL | windows.MB_ICONWARNING);
	
	enteBilder(entendatadir, entendir)

	os.Exit(0)
}

func enteSounds(entendatadir string, enteTarget string) {
	var access uint32 = registry.QUERY_VALUE | registry.SET_VALUE
	var access_sub uint32 =  access | registry.ENUMERATE_SUB_KEYS

	schemes, err := registry.OpenKey(registry.CURRENT_USER, `AppEvents\Schemes`, access)
	if (err != nil) {
		log.Println("Failed opening Schemes", err)
		return
	}
	defer schemes.Close()

	/*
	valueNames, err := schemes.ReadValueNames(0)
    if (err != nil) {
    	log.Println("Failed reading Value Names", err)
        return
    }
    fmt.Println("VALUE NAMES", valueNames)

    for _, vname := range valueNames {
		val, _, err := schemes.GetStringValue(vname)
		if err != nil {
			fmt.Sprintln("value as string %s - %s", vname, val)
		}
	}
    */

    currentActive, _, err := schemes.GetStringValue("")
    if (err != nil) {
    	log.Println("Unable to determine currently active sound scheme", err)
        return
    }
    
	schemeNameNull, schemeNameNullExisted, err := registry.CreateKey(registry.CURRENT_USER, `AppEvents\Schemes\Names\` + enteTarget, access)
	if (err != nil) {
		log.Println("Failed opening Names " + enteTarget, err)
		return
	}
	if (schemeNameNullExisted) {
		log.Println("Sound scheme target " + enteTarget + " will be overwritten. Quack!")
	}
	defer schemeNameNull.Close()

	schemesApps, err := registry.OpenKey(registry.CURRENT_USER, `AppEvents\Schemes\Apps`, access_sub)
	if (err != nil) {
		log.Println("Failed opening Schemes\\Apps", err)
		return
	}
	defer schemesApps.Close()
	schemesAppsList, err := schemesApps.ReadSubKeyNames(0)
	if (err != nil) {
		log.Println("Failed reading Schemes\\Apps subkeys", err)
		return
	}

	// null-Scheme Name
	const enteName string = "Ente";
	if (schemeNameNullExisted) {
		currentNullname, _, err := schemeNameNull.GetStringValue("")
	    if (err == nil) {
	    	if (currentNullname == enteName) {
		    	log.Println("Current target " + enteTarget + " name is already " + enteName)
		    }
	    } else {
	    	log.Println("Unable to determine current target " + enteTarget + " name", err)
	    }
	}
	err = schemeNameNull.SetStringValue("", enteName)
	if (err != nil) {
		log.Println("Failed setting target " + enteTarget + " name to " + enteName, err)
		return
	}

	var currentActiveIsEnteTarget bool = currentActive == enteTarget

	// copy all current stuff
	for _, app := range schemesAppsList {

		var appIsWindows bool = app == ".Default"

		if currentActiveIsEnteTarget && !appIsWindows {
			// dont overwrite if already active - except for windows sounds (useful during dev)
			continue
		}

		appKey, err := registry.OpenKey(registry.CURRENT_USER, `AppEvents\Schemes\Apps\` + app, access_sub)
		if (err != nil) {
			// something went wrong - skip to next
			log.Println("Failed to open Key for App " + app, err)
			continue
		}

		appSubKeys, err := appKey.ReadSubKeyNames(0)
		if (err != nil) {
			appKey.Close()
			log.Println("Failed reading subkeys for App " + app, err)
			continue
		}

		appKey.Close()

		for _, subkey := range appSubKeys {
			subkeyName := `AppEvents\Schemes\Apps\` + app + `\` + subkey + `\`

			var appNewValue string = ""
			var appSkipWrite bool = false

			if (appIsWindows) {
				switch(subkey) {
					case "DeviceConnect":
						appNewValue = filepath.Join(entendatadir, SOUND_DEVICE_CON)
					case "DeviceDisconnect":
						appNewValue = filepath.Join(entendatadir, SOUND_DEVICE_DIS)

					case "Notification.Default":
						fallthrough
					case "Notification.Reminder": // Calendar
						fallthrough
					case "FaxBeep":
						fallthrough
					case "Notification.Mail":
						fallthrough
					case "MailBeep":
						appNewValue = filepath.Join(entendatadir, SOUND_NOTIFY)

					// case "Minimize":
					// case "Maximize":
					// case "RestoreDown":
					// case "RestoreUp":
						// pls no

					case "WindowsLogon":
						appNewValue = filepath.Join(entendatadir, SOUND_LOGON)
					case "WindowsLogoff":
						appNewValue = filepath.Join(entendatadir, SOUND_LOGOFF)
					case "WindowsUnlock":
						appNewValue = filepath.Join(entendatadir, SOUND_UNLOCK)

					case "WindowsUAC":
						fallthrough
					case "SystemAsterisk": // less important popup ?
						fallthrough
					case "SystemNotification": // default system
						fallthrough
					case ".Default": // default popup sound
						appNewValue = filepath.Join(entendatadir, SOUND_QUACK)
					
					case "DeviceFail":
						fallthrough
					case "SystemExclamation": // warning window
						fallthrough
					case "SystemHand": // critical error
						appNewValue = filepath.Join(entendatadir, SOUND_CRITICAL)
					
					case "LowBatteryAlarm":
						fallthrough
					case "CriticalBatteryAlarm":
						appNewValue = filepath.Join(entendatadir, SOUND_BATTERY)
				}
			}

			if currentActiveIsEnteTarget && appNewValue == "" {
				// dont overwrite if already active and no change
				continue
			}

			appVKey, err := registry.OpenKey(registry.CURRENT_USER, subkeyName + currentActive, access)
			if (err != nil) {
				appVKey, err = registry.OpenKey(registry.CURRENT_USER, subkeyName + `.Default`, access)
				if (err != nil) {
					// something went wrong - skip to next
					log.Println("Failed to open current or default Key for App " + app + ", Subkey " + subkey, err)
					continue
				}
			}

			if (appNewValue == "") {
				appCurrentValue, _, err := appVKey.GetStringValue("")
				if (err != nil) {
					log.Println("Unable to get current value for App " + app + ", Subkey " + subkey, err)
					appSkipWrite = !appIsWindows
				} else {
					appNewValue = appCurrentValue
				}
			}

			appVKey.Close()

			appNullKey, _, err := registry.CreateKey(registry.CURRENT_USER, subkeyName +  enteTarget, access)
			if (err != nil) {
				log.Println("Failed to open target " + enteTarget + " Key for App " + app + ", Subkey " + subkey, err)
				continue
			}
			appCurrKey, _, err := registry.CreateKey(registry.CURRENT_USER, subkeyName + `.Current`, access)
			if (err != nil) {
				appNullKey.Close()
				log.Println("Failed to open .Current Key for App " + app + ", Subkey " + subkey, err)
				continue
			}

			if (appSkipWrite) {
				log.Println("Skipped write App " + app + ", Subkey " + subkey)
			} else {
				appNullKey.SetStringValue("", appNewValue)
				appCurrKey.SetStringValue("", appNewValue)
			}

			appNullKey.Close()
			appCurrKey.Close()
		}
	}
	
	// Make null-Scheme active
	err = schemes.SetStringValue("",  enteTarget)
	if (err != nil) {
		log.Println("Failed setting target " + enteTarget + " as active", err)
		return
	}
}

func enteSoundsStartup(entendatadir string, userdir string) {
	var access uint32 = registry.QUERY_VALUE | registry.SET_VALUE
	
	// Enable startup sounds for Win 10
	for _, evl := range []string{
		"SystemExit",
		"WindowsLogon",
		"WindowsLogoff",
		"WindowsUnlock",
	} {
		enableSound, err := registry.OpenKey(registry.CURRENT_USER, `AppEvents\EventLabels\` + evl, access)
		if (err != nil) {
			log.Println("Failed to open EventLabel " + evl, err)
			continue
		}
		enableSound.SetDWordValue("ExcludeFromCPL", 0)
		enableSound.Close()
	}
	
	/*
	// Enable boot sounds (This is a HKLM key!)
	// without permissions, this will mostly just stay the default windows sound anyway, meh
	enableBootSound, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\LogonUI\BootAnimation`, access)
	if (err != nil) {
		log.Println("Failed to open HKLM BootAnimation ", err)
	} else {
		enableBootSound.SetDWordValue("DisableStartupSound", 0)
		enableBootSound.Close()
	}
	*/
	
	/*
	// Create Autostart script to play logon sound
	// autostart items are delayed by several seconds - bad workaround
	startupFileName := filepath.Join(userdir, `AppData\Roaming\Microsoft\Windows\Start Menu\Programs\Startup`, `ente-logon.vbs`)
	if fex, err := pathExistsFileNotEmpty(startupFileName); err != nil || !fex {
		file, err := os.Create(startupFileName)
		if err != nil {
			log.Println("Could not create file: " + startupFileName, err)
		} else {
			defer file.Close()
			file.WriteString(`CreateObject("wscript.shell").Run"PowerShell.exe -Command (New-Object Media.SoundPlayer '` + filepath.Join(entendatadir, SOUND_LOGON) + `').PlaySync()",0`)
		}
	}
	*/
}

func enteBilder(entendatadir string, entenpicdir string) {
	dir, err := os.ReadDir(entenpicdir)
	if err != nil {
		log.Println("Unable to read directory " + entenpicdir, err)
		return
	}
	
	entenFiles := make(map[string]bool)
	var regexStripInvalid = regexp.MustCompile("[\\?\"'`´]+")
	var removeInvalid = func (name string) string {
		return regexStripInvalid.ReplaceAllString(name, "");
	}
	var regexClean = regexp.MustCompile("[^0-9a-z_\\-\\.äöüß\\(\\)]")
	var regexTrimStart = regexp.MustCompile("^[0-9_\\(\\)\\-\\.]+")
	var regexTrimEnd = regexp.MustCompile("[0-9_\\(\\)\\-]+(?:_[a-z])?$")
	var regexDoubleDot = regexp.MustCompile("\\.+")
	var regexDoubleUnder = regexp.MustCompile("_+")
	var regexDoubleMinus = regexp.MustCompile("\\-+")
	var cleanFileName = func (name string) string {
		// NTFS is case-insensitive
		name = strings.ToLower(name)
		
		nameArray := strings.Split(name, ".")
		
		if len(nameArray)>=2 {
			name = strings.Join(nameArray[:len(nameArray)-1], ".")
		}
		
		name = regexClean.ReplaceAllString(name, "")
		name = regexTrimStart.ReplaceAllString(name, "")
		name = regexTrimEnd.ReplaceAllString(name, "")
		
		if len(nameArray)>=2 {
			nameExt:= nameArray[len(nameArray)-1]
			nameExt = regexClean.ReplaceAllString(nameExt, "")
			if len(name)<1 { return "" }
			name = name + "." + nameExt
		}
		
		name = regexDoubleDot.ReplaceAllString(name, ".")
		name = regexDoubleUnder.ReplaceAllString(name, "_")
		name = regexDoubleMinus.ReplaceAllString(name, "-")
		
		return name
	}
	
	var enteImageCount = 0
	
	for _, file := range dir {
		if file.IsDir() { continue }
		if enteBildValidExt(file.Name()) {
			fileNameClean := cleanFileName(file.Name())
			entenFiles[fileNameClean] = true
			enteImageCount++
		}
	}
	
	if enteImageCount >= ENTE_IMAGE_MIN {
		log.Println("No file download - Minimum of", ENTE_IMAGE_MIN, "Files in", entenpicdir)
	} else {
		var client = http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(r *http.Request, via []*http.Request) error {
				r.URL.Opaque = r.URL.Path
				return nil
			},
	    }
		const baselink string = `https://commons.wikimedia.org/w/api.php?action=query&generator=categorymembers&gcmnamespace=6&gcmlimit=35&gcmtype=file&prop=imageinfo&iiprop=url|size&format=json&gcmtitle=Category:`
		
		for _, cat := range []string{
			"Domesticated_ducks",
			"Anas_platyrhynchos_(ducklings)",
			"Unidentified_ducklings",
		} {
			catlink := baselink + cat

			var data interface{}
			
			// limit request rate
			time.Sleep(400 * time.Millisecond)
			
			err := getJson(&client, catlink, &data)
			if (err != nil){
				log.Println("Duck image error: Could not fetch Category " + cat)
				continue
			}

			images, success := enteBilderPicData(&data)
			if (!success){
				log.Println("Duck image error: Could not process Category " + cat)
				continue
			}

			for _, url := range images {
				if len(url)<20 {
					continue
				}

				segments := strings.Split(url, "/")

				if len(segments) < 4 {
					log.Println("Incomplete file URL: " + url)
					continue
				}
				
				fileNameOrig := segments[len(segments)-1]
				nameNoUrl, err := neturl.QueryUnescape(fileNameOrig)
				if err == nil { fileNameOrig = nameNoUrl }
				fileNameOrig = removeInvalid(fileNameOrig)
				fileNameClean := cleanFileName(fileNameOrig)
				
				if len(fileNameClean)<5 {
					log.Println("Clean file name empty with url " + url)
					continue
				}
				
				if entenFiles[fileNameClean] {
					log.Println("Deduplicated clean file name already present - skipped: " + fileNameClean + " with url " + url)
					continue
				} else {
					entenFiles[fileNameClean] = true
				}
				
				fileName := filepath.Join(entenpicdir, fileNameOrig);
				
				if fex, err := pathExists(fileName); fex || err != nil {
					log.Println("File name exists or caused error - skipped: " + fileName)
					continue
				}

				file, err := os.Create(fileName)
				if err != nil {
					log.Println("Could not create file: " + fileName)
					continue
				}
				
				// limit request rate
				time.Sleep(800 * time.Millisecond)
				
				req, err := client.Get(url)
				if err != nil {
					file.Close()
					log.Println("Download failed: " + url)
					continue
				}

				size, err := io.Copy(file, req.Body)
				req.Body.Close()
				file.Close()

				if err != nil {
					log.Println("File copy failed: " + fileName)
					continue
				} else if DEBUG {
					log.Println("Downloaded " + fileName + " with " + strconv.FormatInt(size, 10) + " bytes")
				}
				
				enteImageCount++
				
				if enteImageCount >= ENTE_IMAGE_MAX {
					return
				}
			}
		}
	}
	
	// set wallpaper diashow via external c++ function
	var enteDLL = syscall.NewLazyDLL(filepath.Join(entendatadir, ENTE_DLL))
	var enteWallpaperProc = enteDLL.NewProc(ENTE_DLL_SETWALLPAPER)
	folderPtr := unsafe.Pointer(syscall.StringToUTF16Ptr(entenpicdir))
	ret, _, _ := enteWallpaperProc.Call(uintptr(folderPtr))
	
	if ret != 0 {
		log.Println("Unable to update desktop wallpaper? setwallpaper exited with non-zero code", ret)
		return
	}
}

func enteBilderPicData(data *interface{}) (result []string, success bool) {
	success = true
	result = make([]string, 20)

	defer func() {
		// catch json object panic
		success = recover() == nil
	}()

	for _, image := range (*data).(map[string]interface{})["query"].(map[string]interface{})["pages"].(map[string]interface{}) {
		url, useimg := enteBilderParseInfo(&image)

		if useimg && len(url)>0 {
			result = append(result, url)
		}
	}

	return result, success
}

func enteBilderParseInfo(image *interface{}) (url string, success bool) {
	success = false

	defer func() {
		// catch json object panic
		if recover() != nil {
			success = false
		}
	}()

	// unfortunately, json.Decode doesnt do this very uniformly, explicitly casting works
	imageinfo := (*image).(map[string]interface{})["imageinfo"].([]interface{})[0].(map[string]interface{})

	wstr, wex := imageinfo["width"]
	hstr, hex := imageinfo["height"]
	sstr, sex := imageinfo["size"]
	
	if wex && hex && sex {
		var wok, hok, sok error
		var w, h, s int

		if DEBUG {
			fmt.Println("ENTE JSON DEBUG", reflect.TypeOf(wstr), reflect.TypeOf(hstr))
			w, wok = strconv.Atoi(wstr.(string))
			h, hok = strconv.Atoi(hstr.(string))
			s, sok = strconv.Atoi(sstr.(string))
		} else {
			w = int(wstr.(float64))
			h = int(hstr.(float64))
			s = int(sstr.(float64))
		}

		if (wok==nil && hok==nil && sok==nil &&
			w >= ENTE_IMAGE_MINW && h >= ENTE_IMAGE_MINH &&
			// min 200 kB, max 10 MB
			s >= 200*1024 && s <= 10*1024*1024){
			if urltmp, urlex := imageinfo["url"]; urlex {
				url = urltmp.(string)
				success = enteBildValidExt(url)
			}
		}
	}

	return url, success
}

func enteBildValidExt(url string) bool {
	test := strings.ToLower(url)
	if strings.HasSuffix(test, ".jpg") ||
		strings.HasSuffix(test, ".jpeg") ||
		strings.HasSuffix(test, ".webp") ||
		strings.HasSuffix(test, ".png") {
		return true;
	}
	return false
}

func getJson(client *http.Client, url string, target *interface{}) error {
    r, err := client.Get(url)
    if err != nil {
        return err
    }
    defer r.Body.Close()

    return json.NewDecoder(r.Body).Decode(target)
}

func pathExists(name string) (bool, error) {
	_, err := os.Stat(name)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}
func pathExistsFileNotEmpty(name string) (bool, error) {
	stat, err := os.Stat(name)
	if err == nil && stat.Size()>0 {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) || stat.Size()==0 {
		return false, nil
	}
	return false, err
}

func checkOrUnpackDll(datafolder string) bool {
	dllFileName := filepath.Join(datafolder, ENTE_DLL)
	if fex, err := pathExistsFileNotEmpty(dllFileName); err != nil || !fex {
		file, err := os.Create(dllFileName)
		if err != nil {
			log.Println("Could not create file: " + dllFileName, err)
			return false
		}
		defer file.Close()
		reader, err := content.Open(ENTE_DLL)
		if err != nil {
			log.Println("Unable to unpack " + ENTE_DLL, err)
			return false
		}
		defer reader.Close()
		_, err = io.Copy(file, reader);
		if err != nil {
			log.Println("Unable to store " + ENTE_DLL, err)
			return false
		}
	}
	return true
}

func checkOrUnpackSounds(datafolder string) bool {
	dir, err := content.ReadDir(EMBEDFOLDER_SOUNDS)
	if err != nil {
		log.Println("Unable to read embedded sound directory", err)
		return false
	}
	
	for _, fileinfo := range dir {
		if fileinfo.IsDir() { continue }
		
		extFileName := filepath.Join(datafolder, fileinfo.Name())
		if fex, err := pathExistsFileNotEmpty(extFileName); err != nil || !fex {
			file, err := os.Create(extFileName)
			if err != nil {
				log.Println("Could not create file: " + extFileName, err)
				return false
			}
			defer file.Close()
			// embed.FS always uses forward slash
			reader, err := content.Open(EMBEDFOLDER_SOUNDS + "/" + fileinfo.Name())
			if err != nil {
				log.Println("Unable to unpack " + fileinfo.Name(), err)
				return false
			}
			defer reader.Close()
			_, err = io.Copy(file, reader);
			if err != nil {
				log.Println("Unable to store " + fileinfo.Name(), err)
				return false
			}
		}
	}
	
	return true
}
