//go:build darwin

package media

import (
	"context"
	"errors"
	"image"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type avfCMTime struct {
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

type cgPoint struct {
	X float64
	Y float64
}

type cgSize struct {
	Width  float64
	Height float64
}

type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

const (
	avfCMTimeValid      = 1
	avfCMTimeIndefinite = 16
	avfCMTimeInfinite   = 4 | 8

	cgImageAlphaPremultipliedLast = 1
	cgBitmapByteOrder32Big        = 4 << 12
)

var (
	posterAVFOnce sync.Once
	posterAVFErr  error

	posterMsgCMTime      func(obj objc.ID, s objc.SEL) avfCMTime
	posterMsgSetBool     func(obj objc.ID, s objc.SEL, v bool)
	posterMsgSetCGSize   func(obj objc.ID, s objc.SEL, sz cgSize)
	posterMsgSetCMTime   func(obj objc.ID, s objc.SEL, t avfCMTime)
	posterMsgCopyCGImage func(obj objc.ID, s objc.SEL, requested avfCMTime, actual uintptr, errOut uintptr) uintptr

	posterPoolPush func() uintptr
	posterPoolPop  func(pool uintptr)

	cgImageGetWidth          func(img uintptr) uintptr
	cgImageGetHeight         func(img uintptr) uintptr
	cgImageRelease           func(img uintptr)
	cgColorSpaceCreateName   func(name uintptr) uintptr
	cgColorSpaceCreateDevice func() uintptr
	cgColorSpaceRelease      func(cs uintptr)
	cgBitmapContextCreate    func(data unsafe.Pointer, width, height, bitsPerComponent, bytesPerRow, space uintptr, bitmapInfo uint32) uintptr
	cgContextDrawImage       func(c uintptr, rect cgRect, img uintptr)
	cgContextRelease         func(c uintptr)

	kCGColorSpaceSRGB uintptr

	posterSels sync.Map
)

func (t avfCMTime) duration() (time.Duration, bool) {
	if t.Flags&avfCMTimeValid == 0 || t.Flags&(avfCMTimeIndefinite|avfCMTimeInfinite) != 0 || t.Timescale <= 0 {
		return 0, false
	}
	return time.Duration(float64(t.Value) / float64(t.Timescale) * float64(time.Second)), true
}

func avfCMTimeOf(d time.Duration) avfCMTime {
	return avfCMTime{Value: int64(d), Timescale: int32(time.Second), Flags: avfCMTimeValid}
}

func posterSel(name string) objc.SEL {
	if s, ok := posterSels.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	posterSels.Store(name, s)
	return s
}

func posterSend(obj objc.ID, name string, args ...any) objc.ID {
	return obj.Send(posterSel(name), args...)
}

func posterClass(name string) objc.ID {
	return objc.ID(objc.GetClass(name))
}

func posterCPtr(a uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&a))
}

func posterNSString(s string) objc.ID {
	return posterSend(posterClass("NSString"), "stringWithUTF8String:", s)
}

func loadPosterAVFoundation() error {
	posterAVFOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				posterAVFErr = errors.New("poster: AVFoundation load failed")
			}
		}()

		open := func(path string) uintptr {
			h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
			if err != nil {
				panic(err)
			}
			return h
		}
		sym := func(lib uintptr, name string) uintptr {
			p, err := purego.Dlsym(lib, name)
			if err != nil {
				panic(err)
			}
			return p
		}

		objcLib := open("/usr/lib/libobjc.A.dylib")
		open("/System/Library/Frameworks/Foundation.framework/Foundation")
		open("/System/Library/Frameworks/AVFoundation.framework/AVFoundation")
		open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		cg := open("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")

		msgSend := sym(objcLib, "objc_msgSend")
		msgSendStret := msgSend
		if runtime.GOARCH == "amd64" {
			msgSendStret = sym(objcLib, "objc_msgSend_stret")
		}

		purego.RegisterFunc(&posterMsgCMTime, msgSendStret)
		purego.RegisterFunc(&posterMsgSetBool, msgSend)
		purego.RegisterFunc(&posterMsgSetCGSize, msgSend)
		purego.RegisterFunc(&posterMsgSetCMTime, msgSend)
		purego.RegisterFunc(&posterMsgCopyCGImage, msgSend)

		purego.RegisterLibFunc(&posterPoolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&posterPoolPop, objcLib, "objc_autoreleasePoolPop")

		purego.RegisterLibFunc(&cgImageGetWidth, cg, "CGImageGetWidth")
		purego.RegisterLibFunc(&cgImageGetHeight, cg, "CGImageGetHeight")
		purego.RegisterLibFunc(&cgImageRelease, cg, "CGImageRelease")
		purego.RegisterLibFunc(&cgColorSpaceCreateName, cg, "CGColorSpaceCreateWithName")
		purego.RegisterLibFunc(&cgColorSpaceCreateDevice, cg, "CGColorSpaceCreateDeviceRGB")
		purego.RegisterLibFunc(&cgColorSpaceRelease, cg, "CGColorSpaceRelease")
		purego.RegisterLibFunc(&cgBitmapContextCreate, cg, "CGBitmapContextCreate")
		purego.RegisterLibFunc(&cgContextDrawImage, cg, "CGContextDrawImage")
		purego.RegisterLibFunc(&cgContextRelease, cg, "CGContextRelease")

		if srgbSym, err := purego.Dlsym(cg, "kCGColorSpaceSRGB"); err == nil && srgbSym != 0 {
			kCGColorSpaceSRGB = *(*uintptr)(posterCPtr(srgbSym))
		}

		if posterClass("AVURLAsset") == 0 || posterClass("AVAssetImageGenerator") == 0 {
			panic("AVFoundation classes unavailable")
		}
	})
	return posterAVFErr
}

func extractPlatformVideoPoster(ctx context.Context, absPath string) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if img, err := extractPosterAVFoundation(ctx, absPath); err == nil && img != nil {
		return img, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return extractPosterViaFFmpeg(ctx, absPath)
}

func extractPosterAVFoundation(ctx context.Context, absPath string) (image.Image, error) {
	if err := loadPosterAVFoundation(); err != nil {
		return nil, err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := posterPoolPush()
	defer posterPoolPop(pool)

	nsPath := posterNSString(absPath)
	if nsPath == 0 {
		return nil, ErrNoPoster
	}
	url := posterSend(posterClass("NSURL"), "fileURLWithPath:", nsPath)
	if url == 0 {
		return nil, ErrNoPoster
	}
	asset := posterSend(posterClass("AVURLAsset"), "URLAssetWithURL:options:", url, objc.ID(0))
	if asset == 0 {
		return nil, ErrNoPoster
	}

	dur, _ := posterMsgCMTime(asset, posterSel("duration")).duration()

	gen := posterSend(posterClass("AVAssetImageGenerator"), "assetImageGeneratorWithAsset:", asset)
	if gen == 0 {
		return nil, ErrNoPoster
	}
	posterMsgSetBool(gen, posterSel("setAppliesPreferredTrackTransform:"), true)
	posterMsgSetCGSize(gen, posterSel("setMaximumSize:"), cgSize{Width: posterMaxSide, Height: posterMaxSide})
	tol := avfCMTimeOf(2 * time.Second)
	posterMsgSetCMTime(gen, posterSel("setRequestedTimeToleranceBefore:"), tol)
	posterMsgSetCMTime(gen, posterSel("setRequestedTimeToleranceAfter:"), tol)

	candidates := posterCandidateTimes(dur)
	var bestImg image.Image
	bestScore := -1.0

	for _, ts := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		iterPool := posterPoolPush()
		cgImg := posterMsgCopyCGImage(gen, posterSel("copyCGImageAtTime:actualTime:error:"), avfCMTimeOf(ts), 0, 0)
		var decoded *image.NRGBA
		if cgImg != 0 {
			decoded = cgImageToNRGBA(cgImg)
			cgImageRelease(cgImg)
		}
		posterPoolPop(iterPool)

		if decoded == nil {
			continue
		}
		score, uniform := scorePosterFrame(decoded)
		if !uniform {
			return decoded, nil
		}
		if bestImg == nil || score > bestScore {
			bestImg = decoded
			bestScore = score
		}
	}

	if bestImg != nil {
		return bestImg, nil
	}
	return nil, ErrNoPoster
}

func cgImageToNRGBA(cgImg uintptr) *image.NRGBA {
	w := int(cgImageGetWidth(cgImg))
	h := int(cgImageGetHeight(cgImg))
	if !ImageSizeOK(w, h) {
		return nil
	}

	var cs uintptr
	if kCGColorSpaceSRGB != 0 {
		cs = cgColorSpaceCreateName(kCGColorSpaceSRGB)
	}
	if cs == 0 {
		cs = cgColorSpaceCreateDevice()
	}
	if cs == 0 {
		return nil
	}
	defer cgColorSpaceRelease(cs)

	stride := w * 4
	pix := make([]byte, stride*h)
	bitmapInfo := uint32(cgImageAlphaPremultipliedLast | cgBitmapByteOrder32Big)
	cgCtx := cgBitmapContextCreate(unsafe.Pointer(&pix[0]), uintptr(w), uintptr(h), 8, uintptr(stride), cs, bitmapInfo)
	if cgCtx == 0 {
		return nil
	}
	defer cgContextRelease(cgCtx)

	cgContextDrawImage(cgCtx, cgRect{
		Origin: cgPoint{X: 0, Y: 0},
		Size:   cgSize{Width: float64(w), Height: float64(h)},
	}, cgImg)
	runtime.KeepAlive(pix)

	for i := 3; i < len(pix); i += 4 {
		pix[i] = 255
	}

	return &image.NRGBA{
		Pix:    pix,
		Stride: stride,
		Rect:   image.Rect(0, 0, w, h),
	}
}
