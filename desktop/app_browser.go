package main

import (
	"context"
	"time"

	"composer/internal/browser"
)

// BrowserEndpointInfo holds connection details for the loopback browser WebSocket server.
type BrowserEndpointInfo struct {
	WSURL string `json:"wsUrl"`
	Token string `json:"token"`
}

// BrowserEndpoint returns the local loopback WebSocket URL and auth token.
func (a *App) BrowserEndpoint() BrowserEndpointInfo {
	if a.browserServer == nil {
		return BrowserEndpointInfo{}
	}
	wsURL, token := a.browserServer.Endpoint()
	return BrowserEndpointInfo{
		WSURL: wsURL,
		Token: token,
	}
}

// BrowserOpen opens a new browser tab in headless Chromium.
func (a *App) BrowserOpen(threadID, url string, width, height int) (browser.SessionInfo, error) {
	if a.browsers == nil {
		return browser.SessionInfo{}, browser.ErrBrowserClosed
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	return a.browsers.Open(ctx, threadID, url, width, height)
}

// BrowserClose closes an active browser tab.
func (a *App) BrowserClose(id string) error {
	if a.browsers == nil {
		return nil
	}
	return a.browsers.Close(id)
}

// BrowserListTabs returns open browser tabs belonging to threadID (or all tabs if empty).
func (a *App) BrowserListTabs(threadID string) []browser.SessionInfo {
	if a.browsers == nil {
		return []browser.SessionInfo{}
	}
	return a.browsers.ListTabs(threadID)
}

// BrowserMode reports "native" when embedded OS WebView2 windows are active,
// or "screencast" when falling back to headless Chromium streaming.
func (a *App) BrowserMode() string {
	if a.browsers == nil {
		return "screencast"
	}
	return a.browsers.Mode()
}

// BrowserSetBounds updates the host bounds and visibility of a native browser tab.
func (a *App) BrowserSetBounds(id string, x, y, w, h int, visible bool) error {
	if a.browsers == nil {
		return nil
	}
	return a.browsers.SetBounds(id, x, y, w, h, visible)
}

func (a *App) BrowserSetViewport(id string, x, y, w, h, clipX, clipY, clipW, clipH int, visible bool, holes []browser.NativeRect) error {
	if a.browsers == nil {
		return nil
	}
	return a.browsers.SetViewport(id, browser.NativeBounds{
		X: x, Y: y, Width: w, Height: h,
		ClipX: clipX, ClipY: clipY, ClipW: clipW, ClipH: clipH,
		Holes:   holes,
		Visible: visible,
	})
}

// BrowserHideAll hides any active native browser HWNDs so modal overlays stay unobscured.
func (a *App) BrowserHideAll() error {
	if a.browsers == nil {
		return nil
	}
	return a.browsers.HideAll()
}

// BrowserNavigate navigates an active browser tab to url.
func (a *App) BrowserNavigate(id, url string) error {
	if a.browsers == nil {
		return browser.ErrBrowserClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return a.browsers.Navigate(ctx, id, url)
}

// BrowserBack navigates backward in tab history.
func (a *App) BrowserBack(id string) error {
	if a.browsers == nil {
		return browser.ErrBrowserClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return a.browsers.Back(ctx, id)
}

// BrowserForward navigates forward in tab history.
func (a *App) BrowserForward(id string) error {
	if a.browsers == nil {
		return browser.ErrBrowserClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return a.browsers.Forward(ctx, id)
}

// BrowserReload reloads an active browser tab.
func (a *App) BrowserReload(id string) error {
	if a.browsers == nil {
		return browser.ErrBrowserClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return a.browsers.Reload(ctx, id)
}

// BrowserStop stops pending navigation in a browser tab.
func (a *App) BrowserStop(id string) error {
	if a.browsers == nil {
		return browser.ErrBrowserClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return a.browsers.Stop(ctx, id)
}

// BrowserOpenDevTools opens the native browser DevTools inspector for a tab.
func (a *App) BrowserOpenDevTools(id string) error {
	if a.browsers == nil {
		return browser.ErrBrowserClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return a.browsers.OpenDevTools(ctx, id)
}

// BrowserCaptureSnapshot captures a base64 PNG snapshot of a tab (e.g. for inspect/annotation mode).
func (a *App) BrowserCaptureSnapshot(id string) (string, error) {
	if a.browsers == nil {
		return "", browser.ErrBrowserClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return a.browsers.CaptureScreenshot(ctx, id)
}

// BrowserInspectAt returns DOM element bounds and selector metadata at viewport (x, y) for selection mode.
func (a *App) BrowserInspectAt(id string, x, y float64) (*browser.InspectedElement, error) {
	if a.browsers == nil {
		return nil, browser.ErrBrowserClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return a.browsers.InspectElementAt(ctx, id, x, y)
}
