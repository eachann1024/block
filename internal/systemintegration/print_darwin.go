//go:build darwin

package systemintegration

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

var (
	darwinPrintFrameworksOnce sync.Once
	darwinPDFKitLoaded        bool
)

const (
	// PDFPrintScalingMode: kPDFPrintPageScaleDownToFit = 2.
	pdfPrintPageScaleDownToFit int64 = 2
)

func ensureDarwinPrintFrameworks() bool {
	darwinPrintFrameworksOnce.Do(func() {
		_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if _, err := purego.Dlopen("/System/Library/Frameworks/PDFKit.framework/PDFKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err == nil {
			darwinPDFKitLoaded = true
		}
	})
	return darwinPDFKitLoaded
}

// PrintPDF opens the macOS native print dialog for pdfPath via PDFKit on the
// main thread, falling back to Preview.app if native printing is unavailable.
func PrintPDF(pdfPath string) error {
	absPath, err := validatePrintPDFPath(pdfPath)
	if err != nil {
		return err
	}
	if mygo.App.IsReady() {
		var handled bool
		mygo.RunOnMain(func() {
			handled = tryNativeDarwinPrintPDF(absPath)
		})
		if handled {
			return nil
		}
	}
	return openDarwinPreviewFallback(absPath)
}

func validatePrintPDFPath(pdfPath string) (string, error) {
	trimmed := strings.TrimSpace(pdfPath)
	if trimmed == "" {
		return "", errors.New("pdf path cannot be empty")
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("pdf path is a directory")
	}
	return absPath, nil
}

func tryNativeDarwinPrintPDF(absPath string) bool {
	if !ensureDarwinPrintFrameworks() {
		return false
	}

	poolClass := objc.GetClass("NSAutoreleasePool")
	nsStringClass := objc.GetClass("NSString")
	nsURLClass := objc.GetClass("NSURL")
	pdfDocClass := objc.GetClass("PDFDocument")
	nsPrintInfoClass := objc.GetClass("NSPrintInfo")
	if poolClass == 0 || nsStringClass == 0 || nsURLClass == 0 || pdfDocClass == 0 || nsPrintInfoClass == 0 {
		return false
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	pool := objc.Send[objc.ID](objc.ID(poolClass), objc.RegisterName("new"))
	if pool != 0 {
		defer objc.Send[objc.ID](pool, objc.RegisterName("drain"))
	}

	pathStr := objc.Send[objc.ID](objc.ID(nsStringClass), objc.RegisterName("stringWithUTF8String:"), absPath)
	if pathStr == 0 {
		return false
	}
	url := objc.Send[objc.ID](objc.ID(nsURLClass), objc.RegisterName("fileURLWithPath:"), pathStr)
	if url == 0 {
		return false
	}

	allocDoc := objc.Send[objc.ID](objc.ID(pdfDocClass), objc.RegisterName("alloc"))
	if allocDoc == 0 {
		return false
	}
	doc := objc.Send[objc.ID](allocDoc, objc.RegisterName("initWithURL:"), url)
	if doc == 0 {
		return false
	}
	defer objc.Send[objc.ID](doc, objc.RegisterName("release"))

	selPrintOp := objc.RegisterName("printOperationForPrintInfo:scalingMode:autoRotate:")
	if !objc.Send[bool](doc, objc.RegisterName("respondsToSelector:"), selPrintOp) {
		return false
	}

	sharedInfo := objc.Send[objc.ID](objc.ID(nsPrintInfoClass), objc.RegisterName("sharedPrintInfo"))
	if sharedInfo == 0 {
		return false
	}
	printInfo := objc.Send[objc.ID](sharedInfo, objc.RegisterName("copy"))
	if printInfo != 0 {
		defer objc.Send[objc.ID](printInfo, objc.RegisterName("release"))
	} else {
		printInfo = sharedInfo
	}

	op := objc.Send[objc.ID](doc, selPrintOp, printInfo, pdfPrintPageScaleDownToFit, true)
	if op == 0 {
		return false
	}

	selSetPrintPanel := objc.RegisterName("setShowsPrintPanel:")
	if objc.Send[bool](op, objc.RegisterName("respondsToSelector:"), selSetPrintPanel) {
		objc.Send[uintptr](op, selSetPrintPanel, true)
	}
	selSetProgressPanel := objc.RegisterName("setShowsProgressPanel:")
	if objc.Send[bool](op, objc.RegisterName("respondsToSelector:"), selSetProgressPanel) {
		objc.Send[uintptr](op, selSetProgressPanel, true)
	}

	selRunOp := objc.RegisterName("runOperation")
	if !objc.Send[bool](op, objc.RegisterName("respondsToSelector:"), selRunOp) {
		return false
	}
	// runOperation returns true when printed and false when the user cancels;
	// either outcome means the native print dialog was presented successfully.
	_ = objc.Send[bool](op, selRunOp)
	return true
}

func openDarwinPreviewFallback(absPath string) error {
	if err := exec.Command("open", "-a", "Preview", absPath).Run(); err == nil {
		return nil
	}
	return exec.Command("open", absPath).Run()
}
