//go:build windows

package systemintegration

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unsafe"

	"block/internal/files"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	winMarkdownUserChoiceKey       = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\.md\UserChoice`
	winMarkdownUserChoiceLatestKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\.md\UserChoiceLatest\ProgId`
	winCurrentVersionKey           = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	winRegisteredApplicationsKey   = `Software\RegisteredApplications`
	winRegisteredAppName           = "Block"
	winCapabilitiesSubkey          = `Software\Block\Capabilities`
	winDefaultMarkdownProgID       = "Block.User.Document"
	winFallbackMarkdownProgID      = "Block.Markdown"

	win11MinBuild = 22000

	winSHCNEAssocChanged = 0x08000000
	winSHCNFIdList       = 0x0000

	// SHOpenWithDialog OPEN_AS_INFO_FLAGS:
	// Allow registering .md as default and pre-check "Always use this app",
	// without OAIF_EXEC so the temporary .md probe file is never opened.
	oaifAllowRegistration = 0x00000001
	oaifRegisterExt       = 0x00000002
	oaifForceRegistration = 0x00000008

	// COM & Shell HRESULT constants.
	winCoInitApartmentThreaded = 0x2
	winCoInitDisableOLE1DDE    = 0x4
	winRPCChangedMode          = 0x80010106
	winHResultCancelled        = 0x800704C7 // HRESULT_FROM_WIN32(ERROR_CANCELLED)

	// AssocQueryStringW constants.
	winAssocFNone       = 0x00000000
	winAssocStrExecPath = 2
)

var (
	winShell32Assoc       = windows.NewLazySystemDLL("shell32.dll")
	winShlwapiAssoc       = windows.NewLazySystemDLL("shlwapi.dll")
	winSHChangeNotifyProc = winShell32Assoc.NewProc("SHChangeNotify")
	winSHOpenWithDialog   = winShell32Assoc.NewProc("SHOpenWithDialog")
	winAssocQueryStringW  = winShlwapiAssoc.NewProc("AssocQueryStringW")
)

type winOpenAsInfo struct {
	file  *uint16
	class *uint16
	flags uint32
}

// windowsBuildNumber returns the real Windows major version and build number,
// preferring RtlGetVersion (immune to compatibility shims) and falling back to
// HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion.
func windowsBuildNumber() (major uint32, build uint32) {
	if ver := windows.RtlGetVersion(); ver != nil && ver.BuildNumber > 0 {
		return ver.MajorVersion, ver.BuildNumber
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, winCurrentVersionKey, registry.QUERY_VALUE)
	if err != nil {
		return 0, 0
	}
	defer k.Close()

	if maj, _, err := k.GetIntegerValue("CurrentMajorVersionNumber"); err == nil && maj > 0 {
		major = uint32(maj)
	}
	if bStr, _, err := k.GetStringValue("CurrentBuildNumber"); err == nil {
		if n, parseErr := strconv.ParseUint(strings.TrimSpace(bStr), 10, 32); parseErr == nil {
			build = uint32(n)
		}
	}
	if major == 0 && build >= 10240 {
		major = 10
	}
	return major, build
}

// isWindows11 reports whether the host OS is Windows 11 (Build >= 22000).
func isWindows11() bool {
	major, build := windowsBuildNumber()
	return major > 10 || (major == 10 && build >= win11MinBuild)
}

func isBlockWindowsProgID(progID string) bool {
	lower := strings.ToLower(strings.TrimSpace(progID))
	if lower == "" {
		return false
	}
	return lower == "block" ||
		strings.HasPrefix(lower, "block.") ||
		lower == `applications\block.exe`
}

func readHKCUString(subkey, valueName string) (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	val, _, err := k.GetStringValue(valueName)
	return val, err
}

func normalizeWindowsPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved != "" {
		p = resolved
	}
	return strings.ToLower(filepath.Clean(p))
}

func currentWindowsExePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
		exe = resolved
	}
	return filepath.Clean(exe), nil
}

func extractWindowsCommandExe(cmd string) string {
	s := strings.TrimSpace(cmd)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		if end := strings.Index(s[1:], `"`); end > 0 {
			return s[1 : 1+end]
		}
	}
	if fields := strings.Fields(s); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

func queryWindowsAssocExecutable(ext string) string {
	extPtr, err := windows.UTF16PtrFromString(ext)
	if err != nil {
		return ""
	}
	verbPtr, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return ""
	}
	var bufLen uint32
	r1, _, _ := winAssocQueryStringW.Call(
		winAssocFNone,
		winAssocStrExecPath,
		uintptr(unsafe.Pointer(extPtr)),
		uintptr(unsafe.Pointer(verbPtr)),
		0,
		uintptr(unsafe.Pointer(&bufLen)),
	)
	if bufLen == 0 || (uint32(r1) != 0 && uint32(r1) != 1) { // S_OK or S_FALSE
		return ""
	}
	buf := make([]uint16, bufLen)
	r1, _, _ = winAssocQueryStringW.Call(
		winAssocFNone,
		winAssocStrExecPath,
		uintptr(unsafe.Pointer(extPtr)),
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bufLen)),
	)
	if int32(r1) < 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// IsDefaultMarkdownApp checks whether Block is currently Windows' default
// handler for .md files. Checks Windows 11 24H2+ UserChoiceLatest\ProgId first,
// then UserChoice\ProgId, and falls back to AssocQueryStringW when no UserChoice
// entry exists yet.
func IsDefaultMarkdownApp() (bool, error) {
	for _, keyPath := range []string{winMarkdownUserChoiceLatestKey, winMarkdownUserChoiceKey} {
		progID, err := readHKCUString(keyPath, "ProgId")
		if err == nil && strings.TrimSpace(progID) != "" {
			return isBlockWindowsProgID(progID), nil
		}
	}

	if assocExe := queryWindowsAssocExecutable(".md"); assocExe != "" {
		if curExe, err := currentWindowsExePath(); err == nil && curExe != "" {
			if normalizeWindowsPath(assocExe) == normalizeWindowsPath(curExe) {
				return true, nil
			}
		}
		if strings.EqualFold(filepath.Base(assocExe), "block.exe") {
			return true, nil
		}
	}
	return false, nil
}

func windowsMarkdownAssocExtensions() []string {
	seen := make(map[string]struct{}, 12)
	add := func(ext string) {
		e := strings.ToLower(strings.TrimSpace(ext))
		if e == "" {
			return
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		if strings.Count(e, ".") != 1 {
			return
		}
		seen[e] = struct{}{}
	}
	for _, ext := range []string{".md", ".markdown", ".mdown", ".mkd", ".mkdn", ".mdwn", ".mdx"} {
		add(ext)
	}
	for _, ext := range files.MarkdownExtensions() {
		add(ext)
	}
	out := make([]string, 0, len(seen))
	for ext := range seen {
		out = append(out, ext)
	}
	sort.Strings(out)
	return out
}

func findExistingWindowsBlockProgID(root registry.Key, prefix, normExe string) string {
	clsKey, err := registry.OpenKey(root, `Software\Classes`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return ""
	}
	names, _ := clsKey.ReadSubKeyNames(-1)
	clsKey.Close()
	sort.Strings(names)

	// Prefer the canonical per-user ProgID if present under HKCU.
	checkOrder := make([]string, 0, len(names)+1)
	if root == registry.CURRENT_USER {
		checkOrder = append(checkOrder, winDefaultMarkdownProgID)
	}
	for _, name := range names {
		if !strings.HasPrefix(name, prefix) || name == winDefaultMarkdownProgID {
			continue
		}
		checkOrder = append(checkOrder, name)
	}
	for _, name := range checkOrder {
		k, err := registry.OpenKey(root, `Software\Classes\`+name+`\shell\open\command`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		cmd, _, err := k.GetStringValue("")
		k.Close()
		if err == nil && normalizeWindowsPath(extractWindowsCommandExe(cmd)) == normExe {
			return name
		}
	}
	return ""
}

func isHKCUProgIDAvailableForExe(progID, normExe string) bool {
	cmd, err := readHKCUString(`Software\Classes\`+progID+`\shell\open\command`, "")
	if err != nil || strings.TrimSpace(cmd) == "" {
		return true
	}
	cmdExe := extractWindowsCommandExe(cmd)
	if cmdExe == "" || normalizeWindowsPath(cmdExe) == normExe {
		return true
	}
	if _, statErr := os.Stat(cmdExe); errors.Is(statErr, os.ErrNotExist) {
		return true
	}
	return false
}

func writeHKCUString(subkey, name, value string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, subkey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("registry create HKCU\\%s: %w", subkey, err)
	}
	defer k.Close()
	if err := k.SetStringValue(name, value); err != nil {
		return fmt.Errorf("registry write HKCU\\%s\\%s: %w", subkey, name, err)
	}
	return nil
}

func notifyWindowsAssocChanged() {
	_, _, _ = winSHChangeNotifyProc.Call(
		uintptr(winSHCNEAssocChanged),
		uintptr(winSHCNFIdList),
		0,
		0,
	)
}

// ensureWindowsMarkdownRegistration ensures Block's ProgID, OpenWithProgids,
// Capabilities\FileAssociations, and RegisteredApplications entries are written
// under HKCU so Windows 10/11 Default Apps settings and the Open With picker
// reliably list Block for Markdown extensions.
func ensureWindowsMarkdownRegistration() error {
	exePath, err := currentWindowsExePath()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	normExe := normalizeWindowsPath(exePath)
	openCmd := fmt.Sprintf(`"%s" "%%1"`, exePath)
	iconVal := fmt.Sprintf(`"%s",0`, exePath)

	progID := findExistingWindowsBlockProgID(registry.CURRENT_USER, "Block.", normExe)
	useExistingHKLM := false
	if progID == "" {
		if hklmProgID := findExistingWindowsBlockProgID(registry.LOCAL_MACHINE, "Block.Machine.", normExe); hklmProgID != "" {
			progID = hklmProgID
			useExistingHKLM = true
		}
	}
	if progID == "" {
		if isHKCUProgIDAvailableForExe(winDefaultMarkdownProgID, normExe) {
			progID = winDefaultMarkdownProgID
		} else {
			progID = winFallbackMarkdownProgID
		}
	}

	if !useExistingHKLM {
		progRoot := `Software\Classes\` + progID
		if err := writeHKCUString(progRoot, "", "Block Document"); err != nil {
			return err
		}
		if err := writeHKCUString(progRoot, "FriendlyTypeName", "Block Document"); err != nil {
			return err
		}
		if err := writeHKCUString(progRoot+`\DefaultIcon`, "", iconVal); err != nil {
			return err
		}
		if err := writeHKCUString(progRoot+`\Application`, "ApplicationName", winRegisteredAppName); err != nil {
			return err
		}
		_ = writeHKCUString(progRoot+`\Application`, "ApplicationDescription", "Block Markdown Editor")
		_ = writeHKCUString(progRoot+`\Application`, "ApplicationIcon", iconVal)
		_ = writeHKCUString(progRoot+`\shell\open`, "FriendlyAppName", winRegisteredAppName)
		if err := writeHKCUString(progRoot+`\shell\open\command`, "", openCmd); err != nil {
			return err
		}
	}

	if err := writeHKCUString(winCapabilitiesSubkey, "ApplicationName", winRegisteredAppName); err != nil {
		return err
	}
	if err := writeHKCUString(winCapabilitiesSubkey, "ApplicationDescription", "Block Markdown Editor"); err != nil {
		return err
	}
	_ = writeHKCUString(winCapabilitiesSubkey, "ApplicationIcon", iconVal)

	fileAssocKey := winCapabilitiesSubkey + `\FileAssociations`
	for _, ext := range windowsMarkdownAssocExtensions() {
		if err := writeHKCUString(`Software\Classes\`+ext+`\OpenWithProgids`, progID, ""); err != nil {
			return err
		}
		if err := writeHKCUString(fileAssocKey, ext, progID); err != nil {
			return err
		}
	}

	if err := writeHKCUString(winRegisteredApplicationsKey, winRegisteredAppName, winCapabilitiesSubkey); err != nil {
		return err
	}

	notifyWindowsAssocChanged()
	return nil
}

// openDefaultAppsWindows11 opens Block's own Default Apps settings page on
// Windows 11 via ms-settings:defaultapps?registeredAppUser=<AppName>, falling
// back to the top-level Default Apps page if the deep link fails.
func openDefaultAppsWindows11() (DefaultMarkdownAppOutcome, error) {
	deepURI := "ms-settings:defaultapps?registeredAppUser=" + url.QueryEscape(winRegisteredAppName)
	if err := openWindowsSettingsURI(deepURI); err == nil {
		return DefaultMarkdownAppOpenedWin11Settings, nil
	}
	if err := openWindowsSettingsURI("ms-settings:defaultapps"); err != nil {
		return DefaultMarkdownAppOpenedSystemSettings, err
	}
	return DefaultMarkdownAppOpenedSystemSettings, nil
}

// openWithDialogWindows10 invokes the native Windows "How do you want to open
// this .md file?" picker with "Always use this app" pre-selected so Windows 10
// users can set Block as the default for .md in a single step without digging
// through the Settings -> Choose default apps by file type list.
func openWithDialogWindows10() (DefaultMarkdownAppOutcome, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	coRes, _, _ := coInitializeEx.Call(0, uintptr(winCoInitApartmentThreaded|winCoInitDisableOLE1DDE))
	if int32(coRes) >= 0 {
		defer coUninitialize.Call()
	} else if uint32(coRes) != winRPCChangedMode {
		return DefaultMarkdownAppOpenedSystemSettings, fmt.Errorf("CoInitializeEx failed: HRESULT 0x%08x", uint32(coRes))
	}

	tmpFile, err := os.CreateTemp("", "block-default-*.md")
	if err != nil {
		return DefaultMarkdownAppOpenedSystemSettings, fmt.Errorf("create temp markdown file: %w", err)
	}
	tmpPath := tmpFile.Name()
	_, _ = tmpFile.WriteString("# Block\n")
	_ = tmpFile.Close()
	defer os.Remove(tmpPath)

	filePtr, err := windows.UTF16PtrFromString(tmpPath)
	if err != nil {
		return DefaultMarkdownAppOpenedSystemSettings, err
	}

	info := winOpenAsInfo{
		file:  filePtr,
		class: nil,
		flags: oaifAllowRegistration | oaifRegisterExt | oaifForceRegistration,
	}

	r1, _, _ := winSHOpenWithDialog.Call(0, uintptr(unsafe.Pointer(&info)))
	hr := uint32(r1)
	if hr == 0 {
		notifyWindowsAssocChanged()
		return DefaultMarkdownAppApplied, nil
	}
	if hr == winHResultCancelled {
		return DefaultMarkdownAppCancelled, nil
	}
	return DefaultMarkdownAppOpenedSystemSettings, fmt.Errorf("SHOpenWithDialog failed: HRESULT 0x%08x", hr)
}

// openDefaultAppsWindows10 triggers the Windows 10 native Open With / default
// picker for .md files first, falling back to ms-settings:defaultapps if the
// dialog is unavailable or blocked by policy.
func openDefaultAppsWindows10() (DefaultMarkdownAppOutcome, error) {
	outcome, err := openWithDialogWindows10()
	if err == nil {
		return outcome, nil
	}
	if openErr := openWindowsSettingsURI("ms-settings:defaultapps"); openErr == nil {
		return DefaultMarkdownAppOpenedSystemSettings, nil
	} else {
		return DefaultMarkdownAppOpenedSystemSettings, fmt.Errorf("%v; fallback settings failed: %w", err, openErr)
	}
}

// ApplyDefaultMarkdownApp registers Block's Markdown capabilities and opens the
// appropriate Windows 11 or Windows 10 default-application flow.
func ApplyDefaultMarkdownApp() (DefaultMarkdownAppOutcome, error) {
	regErr := ensureWindowsMarkdownRegistration()
	var (
		outcome DefaultMarkdownAppOutcome
		err     error
	)
	if isWindows11() {
		outcome, err = openDefaultAppsWindows11()
	} else {
		outcome, err = openDefaultAppsWindows10()
	}
	if err != nil && regErr != nil {
		return outcome, fmt.Errorf("register app capabilities: %v; %w", regErr, err)
	}
	return outcome, err
}

// SetDefaultMarkdownApp opens the Windows 10/11 default Markdown association flow.
func SetDefaultMarkdownApp() error {
	_, err := ApplyDefaultMarkdownApp()
	return err
}
