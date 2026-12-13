//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfDIB        = 8
	gmemMoveable = 0x0002
)

var (
	clipUser32   = windows.NewLazySystemDLL("user32.dll")
	clipKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procClipOpenClipboard     = clipUser32.NewProc("OpenClipboard")
	procClipCloseClipboard    = clipUser32.NewProc("CloseClipboard")
	procClipEmptyClipboard    = clipUser32.NewProc("EmptyClipboard")
	procClipSetClipboardData  = clipUser32.NewProc("SetClipboardData")
	procClipRegFormatW        = clipUser32.NewProc("RegisterClipboardFormatW")
	procClipGlobalAlloc       = clipKernel32.NewProc("GlobalAlloc")
	procClipGlobalLock        = clipKernel32.NewProc("GlobalLock")
	procClipGlobalUnlock      = clipKernel32.NewProc("GlobalUnlock")
	procClipGlobalFree        = clipKernel32.NewProc("GlobalFree")
	procClipRtlMoveMemory     = clipKernel32.NewProc("RtlMoveMemory")
)

func copyImageBytesToClipboard(raw []byte) error {
	if len(raw) == 0 {
		return errors.New("image data is empty")
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}

	var pngBytes []byte
	if format == "png" {
		pngBytes = raw
	} else {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
		pngBytes = buf.Bytes()
	}

	dibBytes := encodeCF_DIB(img)

	pngFormatName, err := windows.UTF16PtrFromString("PNG")
	if err != nil {
		return err
	}
	cfPNG, _, _ := procClipRegFormatW.Call(uintptr(unsafe.Pointer(pngFormatName)))

	opened, _, callErr := procClipOpenClipboard.Call(0)
	if opened == 0 {
		return callErr
	}
	defer procClipCloseClipboard.Call()

	procClipEmptyClipboard.Call()

	if len(dibBytes) > 0 {
		if hDIB, err := allocClipboardBytes(dibBytes); err == nil {
			ret, _, _ := procClipSetClipboardData.Call(cfDIB, hDIB)
			if ret == 0 {
				procClipGlobalFree.Call(hDIB)
			}
		}
	}

	if cfPNG != 0 && len(pngBytes) > 0 {
		if hPNG, err := allocClipboardBytes(pngBytes); err == nil {
			ret, _, _ := procClipSetClipboardData.Call(cfPNG, hPNG)
			if ret == 0 {
				procClipGlobalFree.Call(hPNG)
			}
		}
	}

	return nil
}

func allocClipboardBytes(data []byte) (uintptr, error) {
	if len(data) == 0 {
		return 0, errors.New("empty clipboard buffer")
	}
	hMem, _, err := procClipGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if hMem == 0 {
		return 0, err
	}
	ptr, _, err := procClipGlobalLock.Call(hMem)
	if ptr == 0 {
		procClipGlobalFree.Call(hMem)
		return 0, err
	}
	procClipRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	procClipGlobalUnlock.Call(hMem)
	return hMem, nil
}

func encodeCF_DIB(img image.Image) []byte {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	const headerSize = 40
	pixelSize := w * h * 4
	out := make([]byte, headerSize+pixelSize)

	binary.LittleEndian.PutUint32(out[0:4], headerSize)
	binary.LittleEndian.PutUint32(out[4:8], uint32(w))
	binary.LittleEndian.PutUint32(out[8:12], uint32(h)) // positive height => bottom-up DIB
	binary.LittleEndian.PutUint16(out[12:14], 1)         // biPlanes
	binary.LittleEndian.PutUint16(out[14:16], 32)        // biBitCount
	binary.LittleEndian.PutUint32(out[16:20], 0)         // BI_RGB
	binary.LittleEndian.PutUint32(out[20:24], uint32(pixelSize))

	// Convert non-premultiplied RGBA to bottom-up BGRA scanlines.
	off := headerSize
	for y := b.Max.Y - 1; y >= b.Min.Y; y-- {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a == 0 {
				out[off], out[off+1], out[off+2], out[off+3] = 0, 0, 0, 0
			} else {
				// Un-premultiply 16-bit RGBA into 8-bit BGRA for maximum compatibility.
				r8 := uint8((r * 255) / a)
				g8 := uint8((g * 255) / a)
				b8 := uint8((bl * 255) / a)
				a8 := uint8(a >> 8)
				out[off] = b8
				out[off+1] = g8
				out[off+2] = r8
				out[off+3] = a8
			}
			off += 4
		}
	}
	return out
}

func openInFileExplorer(path string) error {
	cleanPath := filepath.Clean(path)
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: fmt.Sprintf(`explorer.exe /select,"%s"`, cleanPath),
	}
	return cmd.Start()
}
