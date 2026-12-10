//go:build darwin

package systemintegration

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

// The app is built with CGO_ENABLED=0, so LaunchServices is reached through
// purego instead of cgo.

const (
	darwinMarkdownUTI       = "net.daringfireball.markdown"
	darwinPublicMarkdownUTI = "public.markdown"

	kCFStringEncodingUTF8 = 0x08000100
	kLSRolesAll           = 0xFFFFFFFF
)

var errDarwinNotInAppBundle = errors.New("current process is not running inside a macOS .app bundle")

var lsAPI struct {
	once sync.Once
	err  error

	strCreate   func(alloc uintptr, cstr *byte, enc uint32) uintptr
	strGetCStr  func(str uintptr, buf *byte, size int, enc uint32) bool
	release     func(ref uintptr)
	mainBundle  func() uintptr
	bundleID    func(bundle uintptr) uintptr
	copyHandler func(uti uintptr, role uint32) uintptr
	setHandler  func(uti uintptr, role uint32, bundleID uintptr) int32
}

func loadLaunchServices() error {
	lsAPI.once.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			lsAPI.err = err
			return
		}
		cs, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			lsAPI.err = err
			return
		}
		defer func() {
			if r := recover(); r != nil {
				lsAPI.err = fmt.Errorf("load LaunchServices: %v", r)
			}
		}()
		purego.RegisterLibFunc(&lsAPI.strCreate, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&lsAPI.strGetCStr, cf, "CFStringGetCString")
		purego.RegisterLibFunc(&lsAPI.release, cf, "CFRelease")
		purego.RegisterLibFunc(&lsAPI.mainBundle, cf, "CFBundleGetMainBundle")
		purego.RegisterLibFunc(&lsAPI.bundleID, cf, "CFBundleGetIdentifier")
		purego.RegisterLibFunc(&lsAPI.copyHandler, cs, "LSCopyDefaultRoleHandlerForContentType")
		purego.RegisterLibFunc(&lsAPI.setHandler, cs, "LSSetDefaultRoleHandlerForContentType")
	})
	return lsAPI.err
}

func cfString(s string) uintptr {
	b := append([]byte(s), 0)
	return lsAPI.strCreate(0, &b[0], kCFStringEncodingUTF8)
}

func goString(ref uintptr) string {
	if ref == 0 {
		return ""
	}
	buf := make([]byte, 1024)
	if !lsAPI.strGetCStr(ref, &buf[0], len(buf), kCFStringEncodingUTF8) {
		return ""
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return strings.TrimSpace(string(buf[:n]))
}

func currentDarwinBundleID() (string, error) {
	if err := loadLaunchServices(); err != nil {
		return "", err
	}
	bundle := lsAPI.mainBundle()
	if bundle == 0 {
		return "", errDarwinNotInAppBundle
	}
	// CFBundleGetIdentifier follows the Get rule: not ours to release.
	id := goString(lsAPI.bundleID(bundle))
	if id == "" {
		return "", errDarwinNotInAppBundle
	}
	return id, nil
}

func defaultDarwinHandlerForUTI(uti string) string {
	ref := cfString(uti)
	if ref == 0 {
		return ""
	}
	defer lsAPI.release(ref)
	handler := lsAPI.copyHandler(ref, kLSRolesAll)
	if handler == 0 {
		return ""
	}
	defer lsAPI.release(handler)
	return goString(handler)
}

func setDarwinHandlerForUTI(uti, bundleID string) error {
	utiRef, idRef := cfString(uti), cfString(bundleID)
	if utiRef != 0 {
		defer lsAPI.release(utiRef)
	}
	if idRef != 0 {
		defer lsAPI.release(idRef)
	}
	if utiRef == 0 || idRef == 0 {
		return fmt.Errorf("set default handler for %s: bad string", uti)
	}
	if status := lsAPI.setHandler(utiRef, kLSRolesAll, idRef); status != 0 {
		return fmt.Errorf("LSSetDefaultRoleHandlerForContentType(%s) failed: OSStatus %d", uti, status)
	}
	return nil
}

// IsDefaultMarkdownApp reports whether this running Block app bundle is the
// default macOS handler for Markdown files.
func IsDefaultMarkdownApp() (bool, error) {
	bundleID, err := currentDarwinBundleID()
	if err != nil {
		return false, err
	}
	handler := defaultDarwinHandlerForUTI(darwinMarkdownUTI)
	return handler != "" && strings.EqualFold(handler, bundleID), nil
}

// ApplyDefaultMarkdownApp sets this running Block app bundle as the default
// macOS handler for Markdown files via LaunchServices.
func ApplyDefaultMarkdownApp() (DefaultMarkdownAppOutcome, error) {
	bundleID, err := currentDarwinBundleID()
	if err != nil {
		return DefaultMarkdownAppApplied, err
	}
	if err := setDarwinHandlerForUTI(darwinMarkdownUTI, bundleID); err != nil {
		return DefaultMarkdownAppApplied, err
	}
	// Best-effort for the secondary public.markdown UTI.
	_ = setDarwinHandlerForUTI(darwinPublicMarkdownUTI, bundleID)
	return DefaultMarkdownAppApplied, nil
}

// SetDefaultMarkdownApp sets this running Block app bundle as the default
// macOS handler for Markdown files via LaunchServices.
func SetDefaultMarkdownApp() error {
	_, err := ApplyDefaultMarkdownApp()
	return err
}
