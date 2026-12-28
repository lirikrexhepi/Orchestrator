package browser

import (
	"context"
	"time"
)

type NativeRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
	R int `json:"r"`
}

type NativeBounds struct {
	X       int
	Y       int
	Width   int
	Height  int
	ClipX   int
	ClipY   int
	ClipW   int
	ClipH   int
	Holes   []NativeRect
	Visible bool
}

func fullClip(x, y, width, height int, visible bool) NativeBounds {
	return NativeBounds{X: x, Y: y, Width: width, Height: height, ClipX: x, ClipY: y, ClipW: width, ClipH: height, Visible: visible}
}

// cdpCaller abstracts Chrome DevTools Protocol RPC transport so browser tabs
// work identically whether backed by WebView2 COM CallDevToolsProtocolMethod or
// headless Chromium's WebSocket CDP client.
type cdpCaller interface {
	Call(ctx context.Context, sessionID, method string, params any, out any) error
	Send(sessionID, method string, params any) error
}

type cdpAsyncSender interface {
	SendAsync(sessionID, method string, params any) error
}

// nativeTabBackend represents a single embedded OS WebView tab (Windows WebView2 child HWND).
type nativeTabBackend interface {
	Caller() cdpCaller
	Navigate(ctx context.Context, url string) error
	Back(ctx context.Context) error
	Forward(ctx context.Context) error
	Reload(ctx context.Context) error
	Stop(ctx context.Context) error
	SetBounds(b NativeBounds) error
	KeepAlive(d time.Duration)
	OpenDevTools(ctx context.Context) error
	EnsureResumed()
	Close() error
}

// nativeHostBackend manages the shared low-RAM native OS WebView environment and child tabs.
type nativeHostBackend interface {
	SetParentWindow(hwnd uintptr)
	Available() bool
	OpenTab(ctx context.Context, t *tab, width, height int) (nativeTabBackend, error)
	HideAll() error
	CloseIdleEnvironment()
	CloseAll()
}
