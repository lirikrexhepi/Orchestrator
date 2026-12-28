//go:build windows

package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"composer/internal/logger"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const (
	wmApp            = 0x8000
	wmInvokeSTA      = wmApp + 1
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wsChild          = 0x40000000
	wsClipChildren   = 0x02000000
	wsClipSiblings   = 0x04000000
	gwlStyle         = ^uintptr(15)
	gwChild          = 5
	gwHwndNext       = 2
	swHide           = 0
	swShowNA         = 8
	swpNoActivate    = 0x0010
	swpNoZOrder      = 0x0004
	swpShowWindow    = 0x0040
	swpHideWindow    = 0x0080
	hwndTop          = uintptr(0)
	coinitApartment  = 0x2
	coWaitDefault    = 0x1
	idleSuspendDelay = 10 * time.Second
)

var (
	wvUser32 = windows.NewLazySystemDLL("user32.dll")
	wvOle32  = windows.NewLazySystemDLL("ole32.dll")

	procWvRegisterClassExW   = wvUser32.NewProc("RegisterClassExW")
	procWvCreateWindowExW    = wvUser32.NewProc("CreateWindowExW")
	procWvDestroyWindow      = wvUser32.NewProc("DestroyWindow")
	procWvShowWindow         = wvUser32.NewProc("ShowWindow")
	procWvSetWindowPos       = wvUser32.NewProc("SetWindowPos")
	procWvGetMessageW        = wvUser32.NewProc("GetMessageW")
	procWvTranslateMessage   = wvUser32.NewProc("TranslateMessage")
	procWvDispatchMessageW   = wvUser32.NewProc("DispatchMessageW")
	procWvPostMessageW       = wvUser32.NewProc("PostMessageW")
	procWvPostQuitMessage    = wvUser32.NewProc("PostQuitMessage")
	procWvDefWindowProcW     = wvUser32.NewProc("DefWindowProcW")
	procWvIsWindow           = wvUser32.NewProc("IsWindow")
	procWvGetWindow          = wvUser32.NewProc("GetWindow")
	procWvSetWindowRgn       = wvUser32.NewProc("SetWindowRgn")
	wvGdi32                  = windows.NewLazySystemDLL("gdi32.dll")
	procWvCreateRectRgn      = wvGdi32.NewProc("CreateRectRgn")
	procWvCombineRgn         = wvGdi32.NewProc("CombineRgn")
	procWvCreateRoundRectRgn = wvGdi32.NewProc("CreateRoundRectRgn")
	procWvDeleteObject       = wvGdi32.NewProc("DeleteObject")
	procWvGetWindowLongPtrW  = wvUser32.NewProc("GetWindowLongPtrW")
	procWvSetWindowLongPtrW  = wvUser32.NewProc("SetWindowLongPtrW")
	procWvGetModuleHandleW   = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
	procWvCoInitializeEx     = wvOle32.NewProc("CoInitializeEx")
	procWvCoUninitialize     = wvOle32.NewProc("CoUninitialize")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  uintptr
	lpszClassName *uint16
	hIconSm       uintptr
}

type wvPoint struct {
	x, y int32
}

type wvMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      wvPoint
}

type wvRect struct {
	Left, Top, Right, Bottom int32
}

// Verified COM vtable slot indices from go-webview2@v1.0.22.
const (
	slotIUnknownQueryInterface = 0
	slotIUnknownAddRef         = 1
	slotIUnknownRelease        = 2

	// ICoreWebView2Environment
	slotEnvCreateCoreWebView2Controller = 3

	// ICoreWebView2Controller
	slotCtrlPutIsVisible                       = 4
	slotCtrlPutBounds                          = 6
	slotCtrlClose                              = 24
	slotCtrlGetCoreWebView2                    = 25
	slotCtrlPutDefaultBackgroundColor          = 27
	slotCtrlPutShouldDetectMonitorScaleChanges = 31
	slotCtrlPutBoundsMode                      = 35

	// ICoreWebView2
	slotWVGetSettings                      = 3
	slotWVGetSource                        = 4
	slotWVNavigate                         = 5
	slotWVAddNavigationStarting            = 7
	slotWVAddSourceChanged                 = 11
	slotWVAddHistoryChanged                = 13
	slotWVAddNavigationCompleted           = 15
	slotWVAddScriptToExecuteOnDocCreated   = 27
	slotWVReload                           = 31
	slotWVCallDevToolsProtocolMethod       = 36
	slotWVGetCanGoBack                     = 38
	slotWVGetCanGoForward                  = 39
	slotWVGoBack                           = 40
	slotWVGoForward                        = 41
	slotWVGetDevToolsProtocolEventReceiver = 42
	slotWVStop                             = 43
	slotWVAddNewWindowRequested            = 44
	slotWVAddDocumentTitleChanged          = 46
	slotWVGetDocumentTitle                 = 48
	slotWVOpenDevToolsWindow               = 51

	// ICoreWebView2Settings2
	slotSettings2GetUserAgent = 21
	slotSettings2PutUserAgent = 22

	// ICoreWebView2_3
	slotWV3TrySuspend     = 68
	slotWV3Resume         = 69
	slotWV3GetIsSuspended = 70

	// ICoreWebView2DevToolsProtocolEventReceiver
	slotReceiverAddDevToolsProtocolEventReceived = 3

	// ICoreWebView2DevToolsProtocolEventReceivedEventArgs
	slotCDPArgsGetParameterObjectAsJson = 3

	// ICoreWebView2NewWindowRequestedEventArgs
	slotNewWindowArgsGetURI             = 3
	slotNewWindowArgsPutHandled         = 6
	slotNewWindowArgsGetIsUserInitiated = 8
	slotNewWindowArgsGetWindowFeatures  = 10

	// ICoreWebView2WindowFeatures
	slotWindowFeaturesGetHasPosition = 3
	slotWindowFeaturesGetHasSize     = 4
)

var (
	iidICoreWebView2_3 = windows.GUID{
		Data1: 0xA0D6DF20,
		Data2: 0x3B92,
		Data3: 0x416D,
		Data4: [8]byte{0xAA, 0x0C, 0x43, 0x7A, 0x9C, 0x72, 0x78, 0x57},
	}
	iidICoreWebView2Settings2 = windows.GUID{
		Data1: 0xEE9A0F68,
		Data2: 0xF46C,
		Data3: 0x4E32,
		Data4: [8]byte{0xAC, 0x23, 0xEF, 0x8C, 0xAC, 0x22, 0x4D, 0x2A},
	}
	iidICoreWebView2Controller2 = windows.GUID{
		Data1: 0xC979903E,
		Data2: 0xD4CA,
		Data3: 0x4228,
		Data4: [8]byte{0x92, 0xEB, 0x47, 0xEE, 0x3F, 0xA9, 0x6E, 0xAB},
	}
	iidICoreWebView2Controller3 = windows.GUID{
		Data1: 0xF9614724,
		Data2: 0x5D2B,
		Data3: 0x41DC,
		Data4: [8]byte{0xAE, 0xF7, 0x73, 0xD6, 0x2B, 0x51, 0x54, 0x3B},
	}
)

// addrPointer reinterprets a native COM/Win32 address held as uintptr into an unsafe.Pointer.
func addrPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func vtableProc(obj uintptr, slot int) uintptr {
	vtbl := *(*uintptr)(addrPointer(obj))
	return *(*uintptr)(unsafe.Add(addrPointer(vtbl), uintptr(slot)*unsafe.Sizeof(uintptr(0))))
}

func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	proc := vtableProc(obj, slot)
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, obj)
	all = append(all, args...)
	hr, _, _ := syscall.SyscallN(proc, all...)
	return hr
}

func comAddRef(obj uintptr) {
	if obj != 0 {
		comCall(obj, slotIUnknownAddRef)
	}
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, slotIUnknownRelease)
	}
}

func comQueryInterface(obj uintptr, iid *windows.GUID) uintptr {
	if obj == 0 {
		return 0
	}
	var out uintptr
	hr := comCall(obj, slotIUnknownQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if int32(hr) != 0 {
		return 0
	}
	return out
}

// Static COM handler vtable to avoid allocating per-call syscall callbacks.
type comCallbackVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
	invoke         uintptr
}

type comCallbackObj struct {
	vtbl *comCallbackVtbl
	id   uint64
}

var (
	comHandlerOnce  sync.Once
	comHandlerVtbl  comCallbackVtbl
	comHandlerMu    sync.Mutex
	comHandlerSeq   atomic.Uint64
	comHandlerTable = make(map[uintptr]*comHandlerEntry)
)

type comHandlerEntry struct {
	obj  *comCallbackObj
	refs int32
	once bool
	fn   func(arg1, arg2 uintptr)
}

func initCOMHandlerVtbl() {
	comHandlerOnce.Do(func() {
		comHandlerVtbl = comCallbackVtbl{
			queryInterface: syscall.NewCallback(func(this, _refiid, objPtr uintptr) uintptr {
				if objPtr != 0 {
					*(*uintptr)(addrPointer(objPtr)) = this
				}
				comHandlerMu.Lock()
				if e := comHandlerTable[this]; e != nil {
					e.refs++
				}
				comHandlerMu.Unlock()
				return 0
			}),
			addRef: syscall.NewCallback(func(this uintptr) uintptr {
				comHandlerMu.Lock()
				defer comHandlerMu.Unlock()
				if e := comHandlerTable[this]; e != nil {
					e.refs++
					return uintptr(e.refs)
				}
				return 1
			}),
			release: syscall.NewCallback(func(this uintptr) uintptr {
				comHandlerMu.Lock()
				defer comHandlerMu.Unlock()
				e := comHandlerTable[this]
				if e == nil {
					return 0
				}
				e.refs--
				if e.refs <= 0 {
					delete(comHandlerTable, this)
					return 0
				}
				return uintptr(e.refs)
			}),
			invoke: syscall.NewCallback(func(this, arg1, arg2 uintptr) uintptr {
				var fn func(uintptr, uintptr)
				comHandlerMu.Lock()
				if e := comHandlerTable[this]; e != nil {
					fn = e.fn
					if e.once {
						delete(comHandlerTable, this)
					}
				}
				comHandlerMu.Unlock()
				if fn != nil {
					fn(arg1, arg2)
				}
				return 0
			}),
		}
	})
}

func newCOMCallback(once bool, fn func(arg1, arg2 uintptr)) *comCallbackObj {
	initCOMHandlerVtbl()
	obj := &comCallbackObj{
		vtbl: &comHandlerVtbl,
		id:   comHandlerSeq.Add(1),
	}
	ptr := uintptr(unsafe.Pointer(obj))
	comHandlerMu.Lock()
	comHandlerTable[ptr] = &comHandlerEntry{
		obj:  obj,
		refs: 1,
		once: once,
		fn:   fn,
	}
	comHandlerMu.Unlock()
	return obj
}

func releaseCOMCallback(obj *comCallbackObj) {
	if obj == nil {
		return
	}
	ptr := uintptr(unsafe.Pointer(obj))
	comHandlerMu.Lock()
	delete(comHandlerTable, ptr)
	comHandlerMu.Unlock()
}

type envCompletedAdapter struct {
	fn func(res webviewloader.HRESULT, env *webviewloader.ICoreWebView2Environment)
}

func (a *envCompletedAdapter) EnvironmentCompleted(res webviewloader.HRESULT, createdEnv *webviewloader.ICoreWebView2Environment) webviewloader.HRESULT {
	if a.fn != nil {
		a.fn(res, createdEnv)
	}
	return 0
}

type webview2Host struct {
	mgr         *Manager
	userDataDir string

	mu         sync.Mutex
	parentHWND uintptr
	hostHWND   uintptr
	staReady   chan struct{}
	queueMu    sync.Mutex
	queue      []func()
	envPtr     uintptr
	envLoading bool
	envWaiters []chan error
	tabs       map[*webview2Tab]struct{}
	closed     bool
	hostShown  bool
	hostRect   wvRect
	hostHoles  []NativeRect
}

var (
	wvClassOnce sync.Once
	wvClassPtr  *uint16
)

func ensureHostWindowClass() (*uint16, error) {
	var initErr error
	wvClassOnce.Do(func() {
		name, err := windows.UTF16PtrFromString("OrchestratorWebViewHost")
		if err != nil {
			initErr = err
			return
		}
		hInst, _, _ := procWvGetModuleHandleW.Call(0)
		wndProc := syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
			r, _, _ := procWvDefWindowProcW.Call(hwnd, msg, wParam, lParam)
			return r
		})
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   wndProc,
			hInstance:     hInst,
			lpszClassName: name,
		}
		atom, _, callErr := procWvRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 && !errors.Is(callErr, windows.ERROR_CLASS_ALREADY_EXISTS) {
			initErr = callErr
			return
		}
		wvClassPtr = name
	})
	if initErr != nil {
		return nil, initErr
	}
	return wvClassPtr, nil
}

func newNativeHost(mgr *Manager, profileDir string) nativeHostBackend {
	userData := ""
	if strings.TrimSpace(profileDir) != "" {
		userData = filepath.Join(filepath.Dir(profileDir), "browser-webview2")
	}
	return &webview2Host{
		mgr:         mgr,
		userDataDir: userData,
		tabs:        make(map[*webview2Tab]struct{}),
	}
}

func (h *webview2Host) SetParentWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	if h.parentHWND == hwnd && h.hostHWND != 0 {
		h.mu.Unlock()
		return
	}
	h.parentHWND = hwnd
	alreadyStarted := h.staReady != nil
	if !alreadyStarted {
		h.staReady = make(chan struct{})
	}
	h.mu.Unlock()

	if !alreadyStarted {
		go h.runSTAThread(hwnd)
	}
}

func (h *webview2Host) Available() bool {
	h.mu.Lock()
	parent := h.parentHWND
	closed := h.closed
	h.mu.Unlock()
	if closed || parent == 0 {
		return false
	}
	if alive, _, _ := procWvIsWindow.Call(parent); alive == 0 {
		return false
	}
	_, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	return err == nil
}

func (h *webview2Host) runSTAThread(parentHWND uintptr) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procWvCoInitializeEx.Call(0, coinitApartment)
	coInited := int32(hr) >= 0
	if coInited {
		defer procWvCoUninitialize.Call()
	}

	className, err := ensureHostWindowClass()
	var hostHWND uintptr
	if err == nil && className != nil {
		hInst, _, _ := procWvGetModuleHandleW.Call(0)
		hostHWND, _, _ = procWvCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			0,
			wsChild|wsClipChildren|wsClipSiblings,
			0, 0, 1, 1,
			parentHWND,
			0,
			hInst,
			0,
		)
	}

	h.mu.Lock()
	h.hostHWND = hostHWND
	readyCh := h.staReady
	h.mu.Unlock()
	close(readyCh)
	if hostHWND != 0 {
		clipSiblingWindows(parentHWND)
	}

	if hostHWND == 0 {
		logger.Warnf("BrowserWebView2", "failed to create child host HWND")
		return
	}

	var m wvMsg
	for {
		ret, _, _ := procWvGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if m.message == wmInvokeSTA {
			h.drainQueue()
			continue
		}
		procWvTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procWvDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (h *webview2Host) waitSTA(ctx context.Context) (uintptr, error) {
	h.mu.Lock()
	ready := h.staReady
	closed := h.closed
	h.mu.Unlock()
	if closed || ready == nil {
		return 0, errors.New("webview2 host has no parent window")
	}
	select {
	case <-ready:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	h.mu.Lock()
	hwnd := h.hostHWND
	h.mu.Unlock()
	if hwnd == 0 {
		return 0, errors.New("webview2 host window unavailable")
	}
	return hwnd, nil
}

func (h *webview2Host) postSTA(fn func()) error {
	h.mu.Lock()
	hwnd := h.hostHWND
	closed := h.closed
	h.mu.Unlock()
	if closed || hwnd == 0 {
		return ErrBrowserClosed
	}
	h.queueMu.Lock()
	h.queue = append(h.queue, fn)
	h.queueMu.Unlock()
	ok, _, _ := procWvPostMessageW.Call(hwnd, wmInvokeSTA, 0, 0)
	if ok == 0 {
		return errors.New("PostMessageW to WebView2 STA failed")
	}
	return nil
}

func (h *webview2Host) runSyncSTA(ctx context.Context, fn func() error) error {
	if _, err := h.waitSTA(ctx); err != nil {
		return err
	}
	done := make(chan error, 1)
	if err := h.postSTA(func() {
		done <- fn()
	}); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *webview2Host) drainQueue() {
	for {
		h.queueMu.Lock()
		if len(h.queue) == 0 {
			h.queueMu.Unlock()
			return
		}
		batch := h.queue
		h.queue = nil
		h.queueMu.Unlock()

		for _, fn := range batch {
			if fn != nil {
				fn()
			}
		}
	}
}

func (h *webview2Host) ensureEnvironment(ctx context.Context) (uintptr, error) {
	if _, err := h.waitSTA(ctx); err != nil {
		return 0, err
	}

	h.mu.Lock()
	if h.envPtr != 0 {
		env := h.envPtr
		h.mu.Unlock()
		return env, nil
	}
	waitCh := make(chan error, 1)
	h.envWaiters = append(h.envWaiters, waitCh)
	startCreate := !h.envLoading
	h.envLoading = true
	userData := h.userDataDir
	h.mu.Unlock()

	if startCreate {
		_ = h.postSTA(func() {
			var adapter *envCompletedAdapter
			adapter = &envCompletedAdapter{
				fn: func(res webviewloader.HRESULT, createdEnv *webviewloader.ICoreWebView2Environment) {
					var err error
					env := uintptr(unsafe.Pointer(createdEnv))
					if int32(res) != 0 || env == 0 {
						err = fmt.Errorf("CreateCoreWebView2EnvironmentWithOptions failed: 0x%08x", uint32(res))
					} else {
						comAddRef(env)
					}
					h.mu.Lock()
					if err == nil {
						h.envPtr = env
					}
					h.envLoading = false
					waiters := h.envWaiters
					h.envWaiters = nil
					h.mu.Unlock()
					for _, w := range waiters {
						w <- err
					}
				},
			}
			loaderErr := webviewloader.CreateCoreWebView2EnvironmentWithOptions(
				adapter,
				webviewloader.WithUserDataFolder(userData),
				webviewloader.WithAdditionalBrowserArguments(backgroundThrottleArgs),
			)
			if loaderErr != nil {
				h.mu.Lock()
				h.envLoading = false
				waiters := h.envWaiters
				h.envWaiters = nil
				h.mu.Unlock()
				for _, w := range waiters {
					w <- loaderErr
				}
			}
		})
	}

	select {
	case err := <-waitCh:
		if err != nil {
			return 0, err
		}
		h.mu.Lock()
		env := h.envPtr
		h.mu.Unlock()
		if env == 0 {
			return 0, errors.New("WebView2 environment initialization returned nil")
		}
		return env, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func (h *webview2Host) OpenTab(ctx context.Context, t *tab, width, height int) (nativeTabBackend, error) {
	env, err := h.ensureEnvironment(ctx)
	if err != nil {
		return nil, err
	}
	hostHWND, err := h.waitSTA(ctx)
	if err != nil {
		return nil, err
	}

	wt := &webview2Tab{
		host:      h,
		tab:       t,
		width:     width,
		height:    height,
		visible:   false,
		pendingCB: make([]*comCallbackObj, 0, 8),
	}

	ready := make(chan error, 1)
	if err := h.postSTA(func() {
		var handler *comCallbackObj
		handler = newCOMCallback(true, func(res uintptr, controllerPtr uintptr) {
			if int32(res) != 0 || controllerPtr == 0 {
				ready <- fmt.Errorf("CreateCoreWebView2Controller failed: 0x%08x", uint32(res))
				return
			}
			comAddRef(controllerPtr)
			wt.ctrlPtr = controllerPtr

			var wvPtr uintptr
			hr := comCall(controllerPtr, slotCtrlGetCoreWebView2, uintptr(unsafe.Pointer(&wvPtr)))
			if int32(hr) != 0 || wvPtr == 0 {
				ready <- fmt.Errorf("GetCoreWebView2 failed: 0x%08x", uint32(hr))
				return
			}
			wt.wvPtr = wvPtr
			wt.wv3Ptr = comQueryInterface(wvPtr, &iidICoreWebView2_3)
			ensureCleanWebView2UserAgent(wvPtr)

			// Match dark theme background cleanly and avoid white flash before load.
			if ctrl2 := comQueryInterface(controllerPtr, &iidICoreWebView2Controller2); ctrl2 != 0 {
				// BGRA little-endian: A=255, R=10, G=10, B=12 -> 0xFF0A0A0C
				_ = comCall(ctrl2, slotCtrlPutDefaultBackgroundColor, uintptr(0xFF0A0A0C))
				comRelease(ctrl2)
			}
			if ctrl3 := comQueryInterface(controllerPtr, &iidICoreWebView2Controller3); ctrl3 != 0 {
				// Use raw physical pixel coordinates matching window.devicePixelRatio scaling.
				_ = comCall(ctrl3, slotCtrlPutBoundsMode, 0)
				_ = comCall(ctrl3, slotCtrlPutShouldDetectMonitorScaleChanges, 0)
				comRelease(ctrl3)
			}

			bounds := wvRect{Left: 0, Top: 0, Right: int32(width), Bottom: int32(height)}
			_ = comCall(controllerPtr, slotCtrlPutBounds, uintptr(unsafe.Pointer(&bounds)))
			_ = comCall(controllerPtr, slotCtrlPutIsVisible, 0)

			wt.attachListeners()
			ready <- nil
		})
		hr := comCall(env, slotEnvCreateCoreWebView2Controller, hostHWND, uintptr(unsafe.Pointer(handler)))
		if int32(hr) != 0 {
			releaseCOMCallback(handler)
			ready <- fmt.Errorf("CreateCoreWebView2Controller call failed: 0x%08x", uint32(hr))
		}
	}); err != nil {
		return nil, err
	}

	select {
	case err := <-ready:
		if err != nil {
			_ = wt.Close()
			return nil, err
		}
	case <-ctx.Done():
		_ = wt.Close()
		return nil, ctx.Err()
	}

	h.mu.Lock()
	h.tabs[wt] = struct{}{}
	h.mu.Unlock()

	// Inject stealth script and enable Runtime/Network events asynchronously/best-effort.
	_ = wt.addStealthScript(ctx)
	caller := wt.Caller()
	_ = caller.Call(ctx, "", "Page.enable", nil, nil)
	_ = caller.Call(ctx, "", "Runtime.enable", nil, nil)
	_ = caller.Call(ctx, "", "Network.enable", nil, nil)
	return wt, nil
}

const backgroundThrottleArgs = "--disable-features=CalculateNativeWinOcclusion --disable-background-timer-throttling --disable-renderer-backgrounding --disable-backgrounding-occluded-windows --disable-blink-features=AutomationControlled"

func cleanWebView2UserAgent(ua string) (string, bool) {
	cleaned := strings.TrimSpace(ua)
	if cleaned == "" || !strings.Contains(cleaned, "Chrome/") {
		return desktopChromeUserAgent, true
	}
	orig := cleaned
	cleaned = strings.ReplaceAll(cleaned, "; wv)", ")")
	cleaned = strings.ReplaceAll(cleaned, "; wv;", ";")
	cleaned = strings.ReplaceAll(cleaned, "; wv", "")
	cleaned = strings.ReplaceAll(cleaned, " WebView", "")
	if strings.Contains(strings.ToLower(cleaned), "webview") {
		return desktopChromeUserAgent, true
	}
	return cleaned, cleaned != orig
}

func ensureCleanWebView2UserAgent(wvPtr uintptr) {
	if wvPtr == 0 {
		return
	}
	var settingsPtr uintptr
	if int32(comCall(wvPtr, slotWVGetSettings, uintptr(unsafe.Pointer(&settingsPtr)))) != 0 || settingsPtr == 0 {
		return
	}
	defer comRelease(settingsPtr)

	settings2 := comQueryInterface(settingsPtr, &iidICoreWebView2Settings2)
	if settings2 == 0 {
		return
	}
	defer comRelease(settings2)

	var uaU16 *uint16
	currentUA := ""
	if int32(comCall(settings2, slotSettings2GetUserAgent, uintptr(unsafe.Pointer(&uaU16)))) == 0 && uaU16 != nil {
		currentUA = windows.UTF16PtrToString(uaU16)
		windows.CoTaskMemFree(unsafe.Pointer(uaU16))
	}
	nextUA, changed := cleanWebView2UserAgent(currentUA)
	if changed {
		if p, err := windows.UTF16PtrFromString(nextUA); err == nil {
			_ = comCall(settings2, slotSettings2PutUserAgent, uintptr(unsafe.Pointer(p)))
		}
	}
}

func shouldAllowPopupWindow(targetURL string, isUserInitiated, hasPopupFeatures bool) bool {
	if isUserInitiated && hasPopupFeatures {
		return true
	}
	trimmed := strings.TrimSpace(targetURL)
	if trimmed == "" {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(u.Path)
	rawQuery := strings.ToLower(u.RawQuery)

	switch {
	case host == "accounts.google.com",
		host == "accounts.youtube.com",
		host == "myaccount.google.com",
		host == "login.microsoftonline.com",
		host == "login.live.com",
		host == "account.microsoft.com",
		host == "appleid.apple.com",
		host == "id.twitch.tv",
		host == "auth0.com",
		strings.HasSuffix(host, ".auth0.com"),
		strings.HasSuffix(host, ".okta.com"),
		strings.HasSuffix(host, ".clerk.accounts.dev"),
		strings.Contains(host, "clerk."):
		return true
	case host == "g.co" && strings.HasPrefix(path, "/sc"):
		return true
	case host == "github.com" && (strings.HasPrefix(path, "/login") || strings.HasPrefix(path, "/sessions")):
		return true
	case host == "discord.com" && strings.HasPrefix(path, "/oauth2"):
		return true
	case host == "slack.com" && strings.HasPrefix(path, "/oauth"):
		return true
	}

	combined := path + "?" + rawQuery
	for _, token := range []string{"oauth", "signin", "sign-in", "sign_in", "authorize", "/auth/", "/saml", "/oidc"} {
		if strings.Contains(combined, token) {
			return true
		}
	}
	return false
}

func clipSiblingWindows(parentHWND uintptr) {
	if parentHWND == 0 {
		return
	}
	child, _, _ := procWvGetWindow.Call(parentHWND, gwChild)
	for i := 0; child != 0 && i < 64; i++ {
		style, _, _ := procWvGetWindowLongPtrW.Call(child, gwlStyle)
		if style&wsClipSiblings == 0 {
			_, _, _ = procWvSetWindowLongPtrW.Call(child, gwlStyle, style|wsClipSiblings)
		}
		child, _, _ = procWvGetWindow.Call(child, gwHwndNext)
	}
}

func (h *webview2Host) layoutOnSTA() {
	h.mu.Lock()
	hostHWND := h.hostHWND
	tabs := make([]*webview2Tab, 0, len(h.tabs))
	for wt := range h.tabs {
		tabs = append(tabs, wt)
	}
	h.mu.Unlock()
	if hostHWND == 0 {
		return
	}

	now := time.Now()
	var fg *webview2Tab
	var hostRect wvRect
	var holes []NativeRect
	for _, wt := range tabs {
		wt.mu.Lock()
		if wt.visible && !wt.closed && wt.clipW > 0 && wt.clipH > 0 {
			fg = wt
			hostRect = wvRect{Left: int32(wt.clipX), Top: int32(wt.clipY), Right: int32(wt.clipX + wt.clipW), Bottom: int32(wt.clipY + wt.clipH)}
			holes = append([]NativeRect(nil), wt.holes...)
			wt.mu.Unlock()
			break
		}
		wt.mu.Unlock()
	}

	for _, wt := range tabs {
		wt.mu.Lock()
		if wt.closed || wt.ctrlPtr == 0 {
			wt.mu.Unlock()
			continue
		}
		w := wt.width
		if w < minViewportWidth {
			w = defaultViewportWidth
		}
		hgt := wt.height
		if hgt < minViewportHeight {
			hgt = defaultViewportHeight
		}
		var bounds wvRect
		show := false
		switch {
		case wt == fg:
			left := int32(wt.x - wt.clipX)
			top := int32(wt.y - wt.clipY)
			bounds = wvRect{Left: left, Top: top, Right: left + int32(w), Bottom: top + int32(hgt)}
			show = true
		case now.Before(wt.keepAliveUntil):
			bounds = wvRect{Left: -int32(w) - 64, Top: 0, Right: -64, Bottom: int32(hgt)}
			show = true
		}
		ctrl := wt.ctrlPtr
		boundsChanged := show && (!wt.applied || wt.appliedBounds != bounds)
		visChanged := !wt.applied || wt.appliedVisible != show
		wt.applied = true
		if show {
			wt.appliedBounds = bounds
		}
		wt.appliedVisible = show
		if !show {
			wt.scheduleSuspendLocked()
		}
		wt.mu.Unlock()

		if show {
			wt.ensureResumedOnSTA()
		}
		if boundsChanged {
			comCall(ctrl, slotCtrlPutBounds, uintptr(unsafe.Pointer(&bounds)))
		}
		if visChanged {
			if show {
				comCall(ctrl, slotCtrlPutIsVisible, 1)
			} else {
				comCall(ctrl, slotCtrlPutIsVisible, 0)
			}
		}
	}

	h.mu.Lock()
	wasShown := h.hostShown
	prevRect := h.hostRect
	prevHoles := h.hostHoles
	parentHWND := h.parentHWND
	if fg != nil {
		h.hostShown = true
		h.hostRect = hostRect
		h.hostHoles = holes
	} else {
		h.hostShown = false
	}
	h.mu.Unlock()

	if fg == nil {
		if wasShown {
			_, _, _ = procWvShowWindow.Call(hostHWND, swHide)
		}
		return
	}
	rectChanged := !wasShown || prevRect != hostRect
	holesChanged := rectChanged || !sameRects(prevHoles, holes)
	if holesChanged && (len(holes) > 0 || len(prevHoles) > 0) {
		applyHostRegion(hostHWND, hostRect, holes)
	}
	if !rectChanged {
		return
	}
	if !wasShown {
		clipSiblingWindows(parentHWND)
	}
	_, _, _ = procWvSetWindowPos.Call(
		hostHWND,
		hwndTop,
		uintptr(hostRect.Left),
		uintptr(hostRect.Top),
		uintptr(hostRect.Right-hostRect.Left),
		uintptr(hostRect.Bottom-hostRect.Top),
		swpShowWindow|swpNoActivate,
	)
}

const rgnDiff = 4

func sameRects(a, b []NativeRect) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func applyHostRegion(hostHWND uintptr, hostRect wvRect, holes []NativeRect) {
	if len(holes) == 0 {
		_, _, _ = procWvSetWindowRgn.Call(hostHWND, 0, 1)
		return
	}
	w := hostRect.Right - hostRect.Left
	hgt := hostRect.Bottom - hostRect.Top
	rgn, _, _ := procWvCreateRectRgn.Call(0, 0, uintptr(w), uintptr(hgt))
	if rgn == 0 {
		return
	}
	for _, hole := range holes {
		left := int32(hole.X) - hostRect.Left
		top := int32(hole.Y) - hostRect.Top
		var hr uintptr
		if hole.R > 0 {
			d := uintptr(2 * hole.R)
			hr, _, _ = procWvCreateRoundRectRgn.Call(uintptr(left), uintptr(top), uintptr(left+int32(hole.W)+1), uintptr(top+int32(hole.H)+1), d, d)
		} else {
			hr, _, _ = procWvCreateRectRgn.Call(uintptr(left), uintptr(top), uintptr(left+int32(hole.W)), uintptr(top+int32(hole.H)))
		}
		if hr == 0 {
			continue
		}
		_, _, _ = procWvCombineRgn.Call(rgn, rgn, hr, rgnDiff)
		_, _, _ = procWvDeleteObject.Call(hr)
	}
	ret, _, _ := procWvSetWindowRgn.Call(hostHWND, rgn, 1)
	if ret == 0 {
		_, _, _ = procWvDeleteObject.Call(rgn)
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (h *webview2Host) HideAll() error {
	h.mu.Lock()
	list := make([]*webview2Tab, 0, len(h.tabs))
	for wt := range h.tabs {
		list = append(list, wt)
	}
	hostHWND := h.hostHWND
	h.mu.Unlock()
	if hostHWND == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return h.runSyncSTA(ctx, func() error {
		for _, wt := range list {
			wt.mu.Lock()
			wt.visible = false
			wt.mu.Unlock()
		}
		h.layoutOnSTA()
		return nil
	})
}

func (h *webview2Host) CloseIdleEnvironment() {
	h.mu.Lock()
	if len(h.tabs) > 0 || h.envPtr == 0 {
		h.mu.Unlock()
		return
	}
	env := h.envPtr
	h.envPtr = 0
	hostHWND := h.hostHWND
	h.hostShown = false
	h.mu.Unlock()

	if hostHWND != 0 {
		_ = h.postSTA(func() {
			comRelease(env)
			_, _, _ = procWvShowWindow.Call(hostHWND, swHide)
		})
	} else {
		comRelease(env)
	}
}

func (h *webview2Host) CloseAll() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	tabs := make([]*webview2Tab, 0, len(h.tabs))
	for wt := range h.tabs {
		tabs = append(tabs, wt)
	}
	h.tabs = make(map[*webview2Tab]struct{})
	env := h.envPtr
	h.envPtr = 0
	hwnd := h.hostHWND
	h.hostHWND = 0
	h.mu.Unlock()

	if hwnd != 0 {
		h.queueMu.Lock()
		h.queue = append(h.queue, func() {
			for _, wt := range tabs {
				wt.closeOnSTA()
			}
			if env != 0 {
				comRelease(env)
			}
			_, _, _ = procWvDestroyWindow.Call(hwnd)
			_, _, _ = procWvPostQuitMessage.Call(0)
		})
		h.queueMu.Unlock()
		_, _, _ = procWvPostMessageW.Call(hwnd, wmInvokeSTA, 0, 0)
	}
}

type webview2Tab struct {
	host    *webview2Host
	tab     *tab
	ctrlPtr uintptr
	wvPtr   uintptr
	wv3Ptr  uintptr

	mu             sync.Mutex
	x, y           int
	width          int
	height         int
	clipX, clipY   int
	clipW, clipH   int
	holes          []NativeRect
	visible        bool
	keepAliveUntil time.Time
	keepAliveTimer *time.Timer
	applied        bool
	appliedBounds  wvRect
	appliedVisible bool
	suspended      bool
	suspendTimer   *time.Timer
	pendingCB      []*comCallbackObj
	closed         bool
}

func (wt *webview2Tab) registerHandler(obj *comCallbackObj) {
	wt.mu.Lock()
	wt.pendingCB = append(wt.pendingCB, obj)
	wt.mu.Unlock()
}

func (wt *webview2Tab) attachListeners() {
	// NavigationStarting -> set loading=true
	navStart := newCOMCallback(false, func(_, _ uintptr) {
		wt.tab.mu.Lock()
		wt.tab.loading = true
		wt.tab.mu.Unlock()
		wt.syncNavMeta()
	})
	var tok int64
	if int32(comCall(wt.wvPtr, slotWVAddNavigationStarting, uintptr(unsafe.Pointer(navStart)), uintptr(unsafe.Pointer(&tok)))) == 0 {
		wt.registerHandler(navStart)
	} else {
		releaseCOMCallback(navStart)
	}

	// SourceChanged -> update URL
	srcChanged := newCOMCallback(false, func(_, _ uintptr) {
		wt.syncNavMeta()
	})
	if int32(comCall(wt.wvPtr, slotWVAddSourceChanged, uintptr(unsafe.Pointer(srcChanged)), uintptr(unsafe.Pointer(&tok)))) == 0 {
		wt.registerHandler(srcChanged)
	} else {
		releaseCOMCallback(srcChanged)
	}

	// HistoryChanged -> update canGoBack/canGoForward
	histChanged := newCOMCallback(false, func(_, _ uintptr) {
		wt.syncNavMeta()
	})
	if int32(comCall(wt.wvPtr, slotWVAddHistoryChanged, uintptr(unsafe.Pointer(histChanged)), uintptr(unsafe.Pointer(&tok)))) == 0 {
		wt.registerHandler(histChanged)
	} else {
		releaseCOMCallback(histChanged)
	}

	// DocumentTitleChanged -> update Title
	titleChanged := newCOMCallback(false, func(_, _ uintptr) {
		wt.syncNavMeta()
	})
	if int32(comCall(wt.wvPtr, slotWVAddDocumentTitleChanged, uintptr(unsafe.Pointer(titleChanged)), uintptr(unsafe.Pointer(&tok)))) == 0 {
		wt.registerHandler(titleChanged)
	} else {
		releaseCOMCallback(titleChanged)
	}

	// NavigationCompleted -> set loading=false & refresh metadata
	navDone := newCOMCallback(false, func(_, _ uintptr) {
		wt.tab.mu.Lock()
		wt.tab.loading = false
		wt.tab.mu.Unlock()
		wt.syncNavMeta()
		go wt.host.mgr.refreshTabFavicon(wt.tab)
	})
	if int32(comCall(wt.wvPtr, slotWVAddNavigationCompleted, uintptr(unsafe.Pointer(navDone)), uintptr(unsafe.Pointer(&tok)))) == 0 {
		wt.registerHandler(navDone)
	} else {
		releaseCOMCallback(navDone)
	}

	// NewWindowRequested -> allow genuine OAuth/auth and user-initiated popup windows
	// to open natively (preserving window.opener and cookie jar), while keeping regular
	// _blank links inside the same tab.
	newWin := newCOMCallback(false, func(_, args uintptr) {
		if args == 0 {
			return
		}
		var targetURL string
		var u16 *uint16
		if int32(comCall(args, slotNewWindowArgsGetURI, uintptr(unsafe.Pointer(&u16)))) == 0 && u16 != nil {
			targetURL = windows.UTF16PtrToString(u16)
			windows.CoTaskMemFree(unsafe.Pointer(u16))
		}
		var userInit int32
		_ = comCall(args, slotNewWindowArgsGetIsUserInitiated, uintptr(unsafe.Pointer(&userInit)))
		hasPopupFeatures := false
		var wfPtr uintptr
		if int32(comCall(args, slotNewWindowArgsGetWindowFeatures, uintptr(unsafe.Pointer(&wfPtr)))) == 0 && wfPtr != 0 {
			var hasPos, hasSize int32
			_ = comCall(wfPtr, slotWindowFeaturesGetHasPosition, uintptr(unsafe.Pointer(&hasPos)))
			_ = comCall(wfPtr, slotWindowFeaturesGetHasSize, uintptr(unsafe.Pointer(&hasSize)))
			hasPopupFeatures = hasPos != 0 || hasSize != 0
			comRelease(wfPtr)
		}
		if shouldAllowPopupWindow(targetURL, userInit != 0, hasPopupFeatures) {
			return
		}
		comCall(args, slotNewWindowArgsPutHandled, 1)
		if targetURL != "" && wt.wvPtr != 0 {
			if p, err := windows.UTF16PtrFromString(targetURL); err == nil {
				comCall(wt.wvPtr, slotWVNavigate, uintptr(unsafe.Pointer(p)))
			}
		}
	})
	if int32(comCall(wt.wvPtr, slotWVAddNewWindowRequested, uintptr(unsafe.Pointer(newWin)), uintptr(unsafe.Pointer(&tok)))) == 0 {
		wt.registerHandler(newWin)
	} else {
		releaseCOMCallback(newWin)
	}

	// CDP event streams for ConsoleLogs, Network diagnostics, and load-state parity
	for _, evName := range []string{
		"Runtime.consoleAPICalled",
		"Runtime.exceptionThrown",
		"Network.requestWillBeSent",
		"Network.responseReceived",
		"Network.loadingFinished",
		"Network.loadingFailed",
		"Page.domContentEventFired",
		"Page.loadEventFired",
		"Page.frameStoppedLoading",
		"Page.screencastFrame",
		"Page.javascriptDialogOpening",
		"Page.javascriptDialogClosed",
		"Page.fileChooserOpened",
		"Browser.downloadWillBegin",
		"Browser.downloadProgress",
		"Page.downloadWillBegin",
		"Page.downloadProgress",
	} {
		name := evName
		evU16, err := windows.UTF16PtrFromString(name)
		if err != nil {
			continue
		}
		var recv uintptr
		if int32(comCall(wt.wvPtr, slotWVGetDevToolsProtocolEventReceiver, uintptr(unsafe.Pointer(evU16)), uintptr(unsafe.Pointer(&recv)))) != 0 || recv == 0 {
			continue
		}
		cb := newCOMCallback(false, func(_, args uintptr) {
			if args == 0 {
				return
			}
			var jsonU16 *uint16
			if int32(comCall(args, slotCDPArgsGetParameterObjectAsJson, uintptr(unsafe.Pointer(&jsonU16)))) == 0 && jsonU16 != nil {
				raw := windows.UTF16PtrToString(jsonU16)
				windows.CoTaskMemFree(unsafe.Pointer(jsonU16))
				wt.host.mgr.handleTabCDPEvent(wt.tab, name, json.RawMessage(raw))
			}
		})
		if int32(comCall(recv, slotReceiverAddDevToolsProtocolEventReceived, uintptr(unsafe.Pointer(cb)), uintptr(unsafe.Pointer(&tok)))) == 0 {
			wt.registerHandler(cb)
		} else {
			releaseCOMCallback(cb)
		}
		comRelease(recv)
	}
}

func (wt *webview2Tab) syncNavMeta() {
	if wt.wvPtr == 0 {
		return
	}
	var srcU16 *uint16
	url := ""
	if int32(comCall(wt.wvPtr, slotWVGetSource, uintptr(unsafe.Pointer(&srcU16)))) == 0 && srcU16 != nil {
		url = windows.UTF16PtrToString(srcU16)
		windows.CoTaskMemFree(unsafe.Pointer(srcU16))
	}
	var titleU16 *uint16
	title := ""
	if int32(comCall(wt.wvPtr, slotWVGetDocumentTitle, uintptr(unsafe.Pointer(&titleU16)))) == 0 && titleU16 != nil {
		title = windows.UTF16PtrToString(titleU16)
		windows.CoTaskMemFree(unsafe.Pointer(titleU16))
	}
	var canBack, canFwd int32
	_ = comCall(wt.wvPtr, slotWVGetCanGoBack, uintptr(unsafe.Pointer(&canBack)))
	_ = comCall(wt.wvPtr, slotWVGetCanGoForward, uintptr(unsafe.Pointer(&canFwd)))

	wt.tab.mu.Lock()
	if url != "" {
		wt.tab.url = url
	}
	if title != "" {
		wt.tab.title = title
	}
	wt.tab.canGoBack = canBack != 0
	wt.tab.canGoForward = canFwd != 0
	wt.tab.mu.Unlock()
	wt.host.mgr.broadcastState(wt.tab)
}

func (wt *webview2Tab) addStealthScript(ctx context.Context) error {
	return wt.host.runSyncSTA(ctx, func() error {
		if wt.wvPtr == 0 {
			return nil
		}
		u16, err := windows.UTF16PtrFromString(stealthInitScript)
		if err != nil {
			return err
		}
		cb := newCOMCallback(true, func(_, _ uintptr) {})
		hr := comCall(wt.wvPtr, slotWVAddScriptToExecuteOnDocCreated, uintptr(unsafe.Pointer(u16)), uintptr(unsafe.Pointer(cb)))
		if int32(hr) != 0 {
			releaseCOMCallback(cb)
		}
		return nil
	})
}

func (wt *webview2Tab) ensureResumedOnSTA() {
	wt.mu.Lock()
	if wt.suspendTimer != nil {
		wt.suspendTimer.Stop()
		wt.suspendTimer = nil
	}
	wasSuspended := wt.suspended
	wt.suspended = false
	wv3 := wt.wv3Ptr
	wt.mu.Unlock()
	if wv3 == 0 {
		return
	}
	if !wasSuspended {
		var isSusp int32
		if int32(comCall(wv3, slotWV3GetIsSuspended, uintptr(unsafe.Pointer(&isSusp)))) == 0 && isSusp != 0 {
			wasSuspended = true
		}
	}
	if wasSuspended {
		comCall(wv3, slotWV3Resume)
	}
}

func (wt *webview2Tab) scheduleSuspendLocked() {
	if wt.wv3Ptr == 0 || wt.closed || wt.suspended || wt.suspendTimer != nil {
		return
	}
	wt.suspendTimer = time.AfterFunc(idleSuspendDelay, func() {
		wt.mu.Lock()
		wt.suspendTimer = nil
		shouldSuspend := !wt.visible && !wt.closed && !wt.suspended && wt.wv3Ptr != 0 && !time.Now().Before(wt.keepAliveUntil)
		wt.mu.Unlock()
		if !shouldSuspend {
			return
		}
		_ = wt.host.postSTA(func() {
			wt.mu.Lock()
			if wt.visible || wt.closed || wt.suspended || wt.wv3Ptr == 0 || time.Now().Before(wt.keepAliveUntil) {
				wt.mu.Unlock()
				return
			}
			wv3 := wt.wv3Ptr
			wt.mu.Unlock()

			cb := newCOMCallback(true, func(res uintptr, isSuccess uintptr) {
				if int32(res) == 0 && isSuccess != 0 {
					wt.mu.Lock()
					stillHidden := !wt.visible && !wt.closed && !time.Now().Before(wt.keepAliveUntil)
					if stillHidden {
						wt.suspended = true
					}
					curWV3 := wt.wv3Ptr
					wt.mu.Unlock()
					if !stillHidden && curWV3 != 0 {
						comCall(curWV3, slotWV3Resume)
					}
				}
			})
			hr := comCall(wv3, slotWV3TrySuspend, uintptr(unsafe.Pointer(cb)))
			if int32(hr) != 0 {
				releaseCOMCallback(cb)
			}
		})
	})
}

func (wt *webview2Tab) EnsureResumed() {
	wt.mu.Lock()
	needResume := wt.suspended || wt.suspendTimer != nil
	wt.mu.Unlock()
	if !needResume {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = wt.host.runSyncSTA(ctx, func() error {
		wt.ensureResumedOnSTA()
		return nil
	})
}

func (wt *webview2Tab) Caller() cdpCaller {
	return &webview2CDPCaller{wt: wt}
}

func (wt *webview2Tab) Navigate(ctx context.Context, url string) error {
	return wt.host.runSyncSTA(ctx, func() error {
		wt.ensureResumedOnSTA()
		if wt.wvPtr == 0 {
			return ErrBrowserClosed
		}
		u16, err := windows.UTF16PtrFromString(url)
		if err != nil {
			return err
		}
		hr := comCall(wt.wvPtr, slotWVNavigate, uintptr(unsafe.Pointer(u16)))
		if int32(hr) != 0 {
			return fmt.Errorf("WebView2 Navigate failed: 0x%08x", uint32(hr))
		}
		return nil
	})
}

func (wt *webview2Tab) Back(ctx context.Context) error {
	return wt.host.runSyncSTA(ctx, func() error {
		wt.ensureResumedOnSTA()
		if wt.wvPtr == 0 {
			return ErrBrowserClosed
		}
		comCall(wt.wvPtr, slotWVGoBack)
		return nil
	})
}

func (wt *webview2Tab) Forward(ctx context.Context) error {
	return wt.host.runSyncSTA(ctx, func() error {
		wt.ensureResumedOnSTA()
		if wt.wvPtr == 0 {
			return ErrBrowserClosed
		}
		comCall(wt.wvPtr, slotWVGoForward)
		return nil
	})
}

func (wt *webview2Tab) Reload(ctx context.Context) error {
	return wt.host.runSyncSTA(ctx, func() error {
		wt.ensureResumedOnSTA()
		if wt.wvPtr == 0 {
			return ErrBrowserClosed
		}
		hr := comCall(wt.wvPtr, slotWVReload)
		if int32(hr) != 0 {
			return fmt.Errorf("WebView2 Reload failed: 0x%08x", uint32(hr))
		}
		return nil
	})
}

func (wt *webview2Tab) Stop(ctx context.Context) error {
	return wt.host.runSyncSTA(ctx, func() error {
		if wt.wvPtr == 0 {
			return ErrBrowserClosed
		}
		comCall(wt.wvPtr, slotWVStop)
		return nil
	})
}

func (wt *webview2Tab) SetBounds(b NativeBounds) error {
	if b.ClipW < 0 {
		b.ClipW = 0
	}
	if b.ClipH < 0 {
		b.ClipH = 0
	}
	wt.mu.Lock()
	nextW := wt.width
	if nextW < minViewportWidth {
		nextW = defaultViewportWidth
	}
	nextH := wt.height
	if nextH < minViewportHeight {
		nextH = defaultViewportHeight
	}
	if b.Visible && b.Width >= minViewportWidth && b.Height >= minViewportHeight {
		nextW = clamp(b.Width, minViewportWidth, 7680)
		nextH = clamp(b.Height, minViewportHeight, 4320)
	}
	unchanged := wt.applied && wt.x == b.X && wt.y == b.Y && wt.width == nextW && wt.height == nextH &&
		wt.clipX == b.ClipX && wt.clipY == b.ClipY && wt.clipW == b.ClipW && wt.clipH == b.ClipH && wt.visible == b.Visible &&
		sameRects(wt.holes, b.Holes)
	wt.mu.Unlock()
	if unchanged {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return wt.host.runSyncSTA(ctx, func() error {
		if wt.closed || wt.ctrlPtr == 0 {
			return nil
		}
		wt.mu.Lock()
		wasShowing := wt.visible && wt.applied && wt.appliedVisible
		if wasShowing && !b.Visible {
			wt.extendKeepAliveLocked(hiddenGraceKeepAlive)
		}
		wt.holes = append([]NativeRect(nil), b.Holes...)
		wt.x = b.X
		wt.y = b.Y
		wt.width = nextW
		wt.height = nextH
		wt.clipX = b.ClipX
		wt.clipY = b.ClipY
		wt.clipW = b.ClipW
		wt.clipH = b.ClipH
		wt.visible = b.Visible
		wt.mu.Unlock()

		if b.Visible {
			wt.host.mu.Lock()
			for other := range wt.host.tabs {
				if other == wt {
					continue
				}
				other.mu.Lock()
				other.visible = false
				other.mu.Unlock()
			}
			wt.host.mu.Unlock()
		}
		wt.host.layoutOnSTA()
		return nil
	})
}

const hiddenGraceKeepAlive = 3 * time.Second

func (wt *webview2Tab) extendKeepAliveLocked(d time.Duration) {
	until := time.Now().Add(d)
	if until.Before(wt.keepAliveUntil) {
		return
	}
	wt.keepAliveUntil = until
	if wt.suspendTimer != nil {
		wt.suspendTimer.Stop()
		wt.suspendTimer = nil
	}
	if wt.keepAliveTimer != nil {
		wt.keepAliveTimer.Stop()
	}
	wt.keepAliveTimer = time.AfterFunc(d+50*time.Millisecond, func() {
		_ = wt.host.postSTA(wt.host.layoutOnSTA)
	})
}

func (wt *webview2Tab) KeepAlive(d time.Duration) {
	until := time.Now().Add(d)
	wt.mu.Lock()
	if wt.closed {
		wt.mu.Unlock()
		return
	}
	wasAlive := time.Now().Before(wt.keepAliveUntil)
	wt.keepAliveUntil = until
	if wt.suspendTimer != nil {
		wt.suspendTimer.Stop()
		wt.suspendTimer = nil
	}
	if wt.keepAliveTimer != nil {
		wt.keepAliveTimer.Stop()
	}
	wt.keepAliveTimer = time.AfterFunc(d+50*time.Millisecond, func() {
		_ = wt.host.postSTA(wt.host.layoutOnSTA)
	})
	wt.mu.Unlock()
	if !wasAlive {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = wt.host.runSyncSTA(ctx, func() error {
			wt.host.layoutOnSTA()
			return nil
		})
	}
}

func (wt *webview2Tab) OpenDevTools(ctx context.Context) error {
	return wt.host.runSyncSTA(ctx, func() error {
		wt.ensureResumedOnSTA()
		if wt.wvPtr == 0 {
			return ErrBrowserClosed
		}
		hr := comCall(wt.wvPtr, slotWVOpenDevToolsWindow)
		if int32(hr) != 0 {
			return fmt.Errorf("OpenDevToolsWindow failed: 0x%08x", uint32(hr))
		}
		return nil
	})
}

func (wt *webview2Tab) closeOnSTA() {
	wt.mu.Lock()
	if wt.closed {
		wt.mu.Unlock()
		return
	}
	wt.closed = true
	wt.visible = false
	if wt.suspendTimer != nil {
		wt.suspendTimer.Stop()
		wt.suspendTimer = nil
	}
	if wt.keepAliveTimer != nil {
		wt.keepAliveTimer.Stop()
		wt.keepAliveTimer = nil
	}
	cbs := wt.pendingCB
	wt.pendingCB = nil
	ctrl := wt.ctrlPtr
	wv3 := wt.wv3Ptr
	wv := wt.wvPtr
	wt.ctrlPtr = 0
	wt.wv3Ptr = 0
	wt.wvPtr = 0
	wt.mu.Unlock()

	for _, cb := range cbs {
		releaseCOMCallback(cb)
	}
	if ctrl != 0 {
		comCall(ctrl, slotCtrlClose)
		comRelease(ctrl)
	}
	if wv3 != 0 {
		comRelease(wv3)
	}
	if wv != 0 {
		comRelease(wv)
	}
}

func (wt *webview2Tab) Close() error {
	wt.host.mu.Lock()
	delete(wt.host.tabs, wt)
	remaining := len(wt.host.tabs)
	wt.host.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = wt.host.runSyncSTA(ctx, func() error {
		wt.closeOnSTA()
		wt.host.layoutOnSTA()
		return nil
	})
	if remaining == 0 {
		time.AfterFunc(60*time.Second, func() {
			wt.host.CloseIdleEnvironment()
		})
	}
	return nil
}

type webview2CDPCaller struct {
	wt *webview2Tab
}

func (c *webview2CDPCaller) Call(ctx context.Context, _ string, method string, params any, out any) error {
	if c.wt == nil {
		return ErrBrowserClosed
	}

	paramsJSON := "{}"
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		if len(b) > 0 && string(b) != "null" {
			paramsJSON = string(b)
		}
	}

	type callResult struct {
		raw string
		err error
	}
	resCh := make(chan callResult, 1)

	if err := c.wt.host.postSTA(func() {
		c.wt.ensureResumedOnSTA()
		if c.wt.wvPtr == 0 {
			resCh <- callResult{err: ErrBrowserClosed}
			return
		}
		mU16, err := windows.UTF16PtrFromString(method)
		if err != nil {
			resCh <- callResult{err: err}
			return
		}
		pU16, err := windows.UTF16PtrFromString(paramsJSON)
		if err != nil {
			resCh <- callResult{err: err}
			return
		}
		cb := newCOMCallback(true, func(hrCode uintptr, returnJSONPtr uintptr) {
			if int32(hrCode) != 0 {
				resCh <- callResult{err: fmt.Errorf("CDP %s failed: 0x%08x", method, uint32(hrCode))}
				return
			}
			raw := ""
			if returnJSONPtr != 0 {
				raw = windows.UTF16PtrToString((*uint16)(addrPointer(returnJSONPtr)))
			}
			resCh <- callResult{raw: raw}
		})
		hr := comCall(c.wt.wvPtr, slotWVCallDevToolsProtocolMethod, uintptr(unsafe.Pointer(mU16)), uintptr(unsafe.Pointer(pU16)), uintptr(unsafe.Pointer(cb)))
		if int32(hr) != 0 {
			releaseCOMCallback(cb)
			resCh <- callResult{err: fmt.Errorf("CallDevToolsProtocolMethod(%s) failed: 0x%08x", method, uint32(hr))}
		}
	}); err != nil {
		return err
	}

	select {
	case r := <-resCh:
		if r.err != nil {
			return r.err
		}
		if out != nil && strings.TrimSpace(r.raw) != "" && r.raw != "null" {
			if err := json.Unmarshal([]byte(r.raw), out); err != nil {
				return fmt.Errorf("decode CDP %s result: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *webview2CDPCaller) Send(sessionID, method string, params any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return c.Call(ctx, sessionID, method, params, nil)
}

func (c *webview2CDPCaller) SendAsync(_ string, method string, params any) error {
	if c.wt == nil {
		return ErrBrowserClosed
	}
	paramsJSON := "{}"
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		paramsJSON = string(b)
	}
	return c.wt.host.postSTA(func() {
		c.wt.mu.Lock()
		closed := c.wt.closed || c.wt.wvPtr == 0
		wvPtr := c.wt.wvPtr
		c.wt.mu.Unlock()
		if closed {
			return
		}
		mU16, err := windows.UTF16PtrFromString(method)
		if err != nil {
			return
		}
		pU16, err := windows.UTF16PtrFromString(paramsJSON)
		if err != nil {
			return
		}
		cb := newCOMCallback(true, func(_, _ uintptr) {})
		hr := comCall(wvPtr, slotWVCallDevToolsProtocolMethod, uintptr(unsafe.Pointer(mU16)), uintptr(unsafe.Pointer(pU16)), uintptr(unsafe.Pointer(cb)))
		if int32(hr) != 0 {
			releaseCOMCallback(cb)
		}
	})
}

func (wt *webview2Tab) Suspended() bool {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.suspended && !wt.closed
}
