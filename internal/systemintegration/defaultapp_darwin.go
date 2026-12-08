//go:build darwin

package systemintegration

/*
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <CoreServices/CoreServices.h>
#include <stdlib.h>

#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"

static char* copyCFStringUTF8(CFStringRef str) {
	if (str == NULL) {
		return NULL;
	}
	CFIndex len = CFStringGetLength(str);
	CFIndex maxSize = CFStringGetMaximumSizeForEncoding(len, kCFStringEncodingUTF8) + 1;
	char *buf = (char*)malloc((size_t)maxSize);
	if (buf == NULL) {
		return NULL;
	}
	if (!CFStringGetCString(str, buf, maxSize, kCFStringEncodingUTF8)) {
		free(buf);
		return NULL;
	}
	return buf;
}

static char* blockCurrentBundleID(void) {
	CFBundleRef bundle = CFBundleGetMainBundle();
	if (bundle == NULL) {
		return NULL;
	}
	CFStringRef id = CFBundleGetIdentifier(bundle);
	return copyCFStringUTF8(id);
}

static char* blockDefaultHandlerForUTI(const char *uti) {
	if (uti == NULL) {
		return NULL;
	}
	CFStringRef cfUTI = CFStringCreateWithCString(kCFAllocatorDefault, uti, kCFStringEncodingUTF8);
	if (cfUTI == NULL) {
		return NULL;
	}
	CFStringRef handler = LSCopyDefaultRoleHandlerForContentType(cfUTI, kLSRolesAll);
	CFRelease(cfUTI);
	if (handler == NULL) {
		return NULL;
	}
	char *res = copyCFStringUTF8(handler);
	CFRelease(handler);
	return res;
}

static OSStatus blockSetDefaultHandlerForUTI(const char *uti, const char *bundleID) {
	if (uti == NULL || bundleID == NULL) {
		return paramErr;
	}
	CFStringRef cfUTI = CFStringCreateWithCString(kCFAllocatorDefault, uti, kCFStringEncodingUTF8);
	CFStringRef cfBundleID = CFStringCreateWithCString(kCFAllocatorDefault, bundleID, kCFStringEncodingUTF8);
	if (cfUTI == NULL || cfBundleID == NULL) {
		if (cfUTI != NULL) CFRelease(cfUTI);
		if (cfBundleID != NULL) CFRelease(cfBundleID);
		return paramErr;
	}
	OSStatus status = LSSetDefaultRoleHandlerForContentType(cfUTI, kLSRolesAll, cfBundleID);
	CFRelease(cfUTI);
	CFRelease(cfBundleID);
	return status;
}

#pragma clang diagnostic pop
*/
import "C"

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"
)

const (
	darwinMarkdownUTI       = "net.daringfireball.markdown"
	darwinPublicMarkdownUTI = "public.markdown"
)

var errDarwinNotInAppBundle = errors.New("current process is not running inside a macOS .app bundle")

func currentDarwinBundleID() (string, error) {
	cID := C.blockCurrentBundleID()
	if cID == nil {
		return "", errDarwinNotInAppBundle
	}
	defer C.free(unsafe.Pointer(cID))
	id := strings.TrimSpace(C.GoString(cID))
	if id == "" {
		return "", errDarwinNotInAppBundle
	}
	return id, nil
}

func defaultDarwinHandlerForUTI(uti string) string {
	cUTI := C.CString(uti)
	defer C.free(unsafe.Pointer(cUTI))
	cHandler := C.blockDefaultHandlerForUTI(cUTI)
	if cHandler == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cHandler))
	return strings.TrimSpace(C.GoString(cHandler))
}

func setDarwinHandlerForUTI(uti, bundleID string) error {
	cUTI := C.CString(uti)
	defer C.free(unsafe.Pointer(cUTI))
	cBundleID := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cBundleID))
	status := C.blockSetDefaultHandlerForUTI(cUTI, cBundleID)
	if status != 0 {
		return fmt.Errorf("LSSetDefaultRoleHandlerForContentType(%s) failed: OSStatus %d", uti, int(status))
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
	if handler == "" {
		return false, nil
	}
	return strings.EqualFold(handler, bundleID), nil
}

// SetDefaultMarkdownApp sets this running Block app bundle as the default
// macOS handler for Markdown files via LaunchServices.
func SetDefaultMarkdownApp() error {
	bundleID, err := currentDarwinBundleID()
	if err != nil {
		return err
	}
	if err := setDarwinHandlerForUTI(darwinMarkdownUTI, bundleID); err != nil {
		return err
	}
	// Best-effort for the secondary public.markdown UTI.
	_ = setDarwinHandlerForUTI(darwinPublicMarkdownUTI, bundleID)
	return nil
}
