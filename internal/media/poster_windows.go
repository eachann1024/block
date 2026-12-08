//go:build windows

package media

import (
	"context"
	"image"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOLE1DDE    = 0x4

	hresultSOk            = 0x00000000
	hresultSFalse         = 0x00000001
	hresultRPCChangedMode = 0x80010106

	siigbfBiggerSizeOK  = 0x01
	siigbfThumbnailOnly = 0x08

	biRGB        = 0
	dibRGBColors = 0
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var iidIShellItemImageFactory = winGUID{
	Data1: 0xBCC18B79,
	Data2: 0xBA16,
	Data3: 0x442F,
	Data4: [8]byte{0x80, 0xC4, 0x8A, 0x59, 0xC3, 0x0C, 0x46, 0x3B},
}

type shellItemImageFactoryVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	GetImage       uintptr
}

type shellItemImageFactory struct {
	vtbl *shellItemImageFactoryVtbl
}

type winBitmap struct {
	Type       int32
	Width      int32
	Height     int32
	WidthBytes int32
	Planes     uint16
	BitsPixel  uint16
	Bits       uintptr
}

type winBitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type winBitmapInfo struct {
	Header winBitmapInfoHeader
	Colors [1]uint32
}

var (
	ole32DLL   = syscall.NewLazyDLL("ole32.dll")
	shell32DLL = syscall.NewLazyDLL("shell32.dll")
	gdi32DLL   = syscall.NewLazyDLL("gdi32.dll")

	procCoInitializeEx              = ole32DLL.NewProc("CoInitializeEx")
	procCoUninitialize              = ole32DLL.NewProc("CoUninitialize")
	procSHCreateItemFromParsingName = shell32DLL.NewProc("SHCreateItemFromParsingName")
	procCreateCompatibleDC          = gdi32DLL.NewProc("CreateCompatibleDC")
	procDeleteDC                    = gdi32DLL.NewProc("DeleteDC")
	procGetObjectW                  = gdi32DLL.NewProc("GetObjectW")
	procGetDIBits                   = gdi32DLL.NewProc("GetDIBits")
	procDeleteObject                = gdi32DLL.NewProc("DeleteObject")
)

func extractPlatformVideoPoster(ctx context.Context, absPath string) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if img, err := extractPosterWinShell(absPath); err == nil && img != nil {
		return img, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return extractPosterViaFFmpeg(ctx, absPath)
}

func extractPosterWinShell(absPath string) (image.Image, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE)
	hr32 := uint32(hr)
	if hr32 == hresultSOk || hr32 == hresultSFalse {
		defer procCoUninitialize.Call()
	} else if hr32 != hresultRPCChangedMode {
		return nil, ErrNoPoster
	}

	pathUTF16, err := syscall.UTF16PtrFromString(absPath)
	if err != nil {
		return nil, ErrNoPoster
	}

	var factory *shellItemImageFactory
	hr, _, _ = procSHCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(pathUTF16)),
		0,
		uintptr(unsafe.Pointer(&iidIShellItemImageFactory)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if int32(hr) < 0 || factory == nil {
		return nil, ErrNoPoster
	}
	defer syscall.SyscallN(factory.vtbl.Release, uintptr(unsafe.Pointer(factory)))

	var hbm uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		// Win64 ABI passes 8-byte SIZE{cx, cy} in a single 64-bit register (cx in low 32 bits, cy in high 32 bits).
		packedSize := uint64(uint32(posterMaxSide)) | (uint64(uint32(posterMaxSide)) << 32)
		hr, _, _ = syscall.SyscallN(
			factory.vtbl.GetImage,
			uintptr(unsafe.Pointer(factory)),
			uintptr(packedSize),
			uintptr(siigbfThumbnailOnly|siigbfBiggerSizeOK),
			uintptr(unsafe.Pointer(&hbm)),
		)
	} else {
		// Win32 stdcall passes SIZE{cx, cy} as two consecutive 32-bit stack arguments.
		hr, _, _ = syscall.SyscallN(
			factory.vtbl.GetImage,
			uintptr(unsafe.Pointer(factory)),
			uintptr(uint32(posterMaxSide)),
			uintptr(uint32(posterMaxSide)),
			uintptr(siigbfThumbnailOnly|siigbfBiggerSizeOK),
			uintptr(unsafe.Pointer(&hbm)),
		)
	}
	if int32(hr) < 0 || hbm == 0 {
		return nil, ErrNoPoster
	}
	defer procDeleteObject.Call(hbm)

	return hbitmapToNRGBA(hbm)
}

func hbitmapToNRGBA(hbm uintptr) (*image.NRGBA, error) {
	var bm winBitmap
	ret, _, _ := procGetObjectW.Call(hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	if ret == 0 {
		return nil, ErrNoPoster
	}
	w, h := int(bm.Width), int(bm.Height)
	if !ImageSizeOK(w, h) {
		return nil, ErrNoPoster
	}

	hdc, _, _ := procCreateCompatibleDC.Call(0)
	if hdc == 0 {
		return nil, ErrNoPoster
	}
	defer procDeleteDC.Call(hdc)

	var bmi winBitmapInfo
	bmi.Header = winBitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(bmi.Header)),
		Width:       int32(w),
		Height:      -int32(h), // negative height requests top-down DIB
		Planes:      1,
		BitCount:    32,
		Compression: biRGB,
	}

	buf := make([]byte, w*h*4)
	lines, _, _ := procGetDIBits.Call(
		hdc,
		hbm,
		0,
		uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
	)
	runtime.KeepAlive(buf)
	if lines == 0 {
		return nil, ErrNoPoster
	}

	// Convert BGRA to opaque RGBA.
	for i := 0; i < len(buf); i += 4 {
		buf[i], buf[i+2] = buf[i+2], buf[i]
		buf[i+3] = 255
	}

	return &image.NRGBA{
		Pix:    buf,
		Stride: w * 4,
		Rect:   image.Rect(0, 0, w, h),
	}, nil
}
