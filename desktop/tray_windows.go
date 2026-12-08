//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"composer/internal/logger"
)

const (
	wmDestroy    = 0x0002
	wmCommand    = 0x0111
	wmUser       = 0x0400
	wmTrayIcon   = wmUser + 42
	wmLButtonUp  = 0x0202
	wmLButtonDbl = 0x0203
	wmRButtonUp  = 0x0205

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString     = 0x00000000
	mfSeparator  = 0x00000800
	tpmRightBtn  = 0x0002
	tpmBottomAl  = 0x0020
	tpmNonotify  = 0x0080
	tpmReturnCmd = 0x0100

	idiApplication = 32512

	trayCmdOpen   = 1001
	trayCmdToggle = 1002
	trayCmdQuit   = 1003
)

var (
	trayUser32            = syscall.NewLazyDLL("user32.dll")
	trayShell32           = syscall.NewLazyDLL("shell32.dll")
	trayKernel32          = syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassExW  = trayUser32.NewProc("RegisterClassExW")
	procCreateWindowExW   = trayUser32.NewProc("CreateWindowExW")
	procDefWindowProcW    = trayUser32.NewProc("DefWindowProcW")
	procGetMessageW       = trayUser32.NewProc("GetMessageW")
	procTranslateMessage  = trayUser32.NewProc("TranslateMessage")
	procDispatchMessageW  = trayUser32.NewProc("DispatchMessageW")
	procPostMessageW      = trayUser32.NewProc("PostMessageW")
	procPostQuitMessage   = trayUser32.NewProc("PostQuitMessage")
	procDestroyWindow     = trayUser32.NewProc("DestroyWindow")
	procCreatePopupMenu   = trayUser32.NewProc("CreatePopupMenu")
	procAppendMenuW       = trayUser32.NewProc("AppendMenuW")
	procTrackPopupMenu    = trayUser32.NewProc("TrackPopupMenu")
	procDestroyMenu       = trayUser32.NewProc("DestroyMenu")
	procSetForegroundWnd  = trayUser32.NewProc("SetForegroundWindow")
	procGetCursorPos      = trayUser32.NewProc("GetCursorPos")
	procLoadIconW         = trayUser32.NewProc("LoadIconW")
	trayProcDestroyIcon   = trayUser32.NewProc("DestroyIcon")
	procShellNotifyIconW  = trayShell32.NewProc("Shell_NotifyIconW")
	procExtractIconExW    = trayShell32.NewProc("ExtractIconExW")
	procGetModuleHandleW  = trayKernel32.NewProc("GetModuleHandleW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     syscall.Handle
	hIcon         syscall.Handle
	hCursor       syscall.Handle
	hbrBackground syscall.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       syscall.Handle
}

type trayPoint struct {
	x, y int32
}

type trayMsg struct {
	hwnd    syscall.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      trayPoint
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             syscall.Handle
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            syscall.Handle
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
}

type systemTray struct {
	app     *App
	mu      sync.Mutex
	hwnd    syscall.Handle
	icon    syscall.Handle
	stopped bool
	done    chan struct{}
}

var (
	activeTrayMu sync.Mutex
	activeTray   *systemTray
)

func (a *App) startTray() {
	if a == nil || a.headless || bindingsBuild {
		return
	}
	t := &systemTray{app: a, done: make(chan struct{})}
	a.tray = t
	activeTrayMu.Lock()
	activeTray = t
	activeTrayMu.Unlock()

	go t.run()
}

func (a *App) stopTray() {
	if a == nil || a.tray == nil {
		return
	}
	a.tray.stop()
	a.tray = nil
}

func (t *systemTray) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("OrchestratorTrayWindowClass")

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(trayWndProc),
		hInstance:     syscall.Handle(hInst),
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0, 0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		logger.Warnf("Tray", "Could not create Windows tray message window")
		return
	}

	hIcon := loadTrayIcon()
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		procDestroyWindow.Call(hwnd)
		if hIcon != 0 {
			trayProcDestroyIcon.Call(uintptr(hIcon))
		}
		return
	}
	t.hwnd = syscall.Handle(hwnd)
	t.icon = hIcon
	t.mu.Unlock()

	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = syscall.Handle(hwnd)
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayIcon
	nid.hIcon = hIcon
	copyUTF16(nid.szTip[:], "Orchestrator")
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))

	var m trayMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	if hIcon != 0 {
		trayProcDestroyIcon.Call(uintptr(hIcon))
	}
}

func (t *systemTray) stop() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.stopped = true
	hwnd := t.hwnd
	t.hwnd = 0
	t.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(uintptr(hwnd), wmDestroy, 0, 0)
		<-t.done
	}
}

func loadTrayIcon() syscall.Handle {
	if exe, err := currentExe(); err == nil && exe != "" {
		exePtr, _ := syscall.UTF16PtrFromString(exe)
		var smallIcon syscall.Handle
		r, _, _ := procExtractIconExW.Call(uintptr(unsafe.Pointer(exePtr)), 0, 0, uintptr(unsafe.Pointer(&smallIcon)), 1)
		if r > 0 && smallIcon != 0 {
			return smallIcon
		}
	}
	icon, _, _ := procLoadIconW.Call(0, idiApplication)
	return syscall.Handle(icon)
}

func copyUTF16(dst []uint16, s string) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	copy(dst, u)
	dst[len(dst)-1] = 0
}

func trayWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmTrayIcon:
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDbl:
			activeTrayMu.Lock()
			t := activeTray
			activeTrayMu.Unlock()
			if t != nil && t.app != nil && t.app.ctx != nil {
				wailsruntime.WindowUnminimise(t.app.ctx)
				wailsruntime.WindowShow(t.app.ctx)
			}
		case wmRButtonUp:
			showTrayMenu(hwnd)
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

func showTrayMenu(hwnd syscall.Handle) {
	activeTrayMu.Lock()
	t := activeTray
	activeTrayMu.Unlock()
	if t == nil || t.app == nil {
		return
	}

	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	appendItem := func(id uintptr, label string) {
		p, _ := syscall.UTF16PtrFromString(label)
		procAppendMenuW.Call(hMenu, mfString, id, uintptr(unsafe.Pointer(p)))
	}

	appendItem(trayCmdOpen, "Open Orchestrator")
	if t.app.bots != nil {
		if t.app.bots.GlobalPaused() {
			appendItem(trayCmdToggle, "Resume All Bots")
		} else {
			appendItem(trayCmdToggle, "Pause All Bots")
		}
	}
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendItem(trayCmdQuit, "Quit Orchestrator")

	var pt trayPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWnd.Call(uintptr(hwnd))
	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		tpmRightBtn|tpmBottomAl|tpmNonotify|tpmReturnCmd,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		uintptr(hwnd),
		0,
	)
	procPostMessageW.Call(uintptr(hwnd), 0, 0, 0)

	switch cmd {
	case trayCmdOpen:
		if t.app.ctx != nil {
			wailsruntime.WindowUnminimise(t.app.ctx)
			wailsruntime.WindowShow(t.app.ctx)
		}
	case trayCmdToggle:
		if t.app.bots != nil {
			t.app.bots.SetGlobalPaused(!t.app.bots.GlobalPaused())
		}
	case trayCmdQuit:
		go t.app.QuitApp()
	}
}
