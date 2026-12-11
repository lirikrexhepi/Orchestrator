//go:build windows

package browser

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const occlusionFixture = `data:text/html,<html><body style="margin:0;background:%23101012;width:1200px;height:800px">` +
	`<div id="b" style="position:absolute;left:100px;top:100px;width:800px;height:500px;background:%230a0a0a"></div>` +
	`</body></html>`

type occlusionCase struct {
	name      string
	setup     string
	wantFull  bool
	wantHoles int
}

func bundleOcclusion(t *testing.T) string {
	t.Helper()
	frontend, err := filepath.Abs(filepath.Join("..", "..", "desktop", "frontend"))
	if err != nil {
		t.Fatal(err)
	}
	esbuild := filepath.Join(frontend, "node_modules", "esbuild", "bin", "esbuild")
	if _, err := os.Stat(esbuild); err != nil {
		t.Skip("esbuild not installed in desktop/frontend")
	}
	cmd := exec.Command("node", esbuild, filepath.Join(frontend, "src", "components", "browser", "occlusion.ts"), "--bundle", "--format=iife", "--global-name=Occ")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("esbuild: %v", err)
	}
	return string(out)
}

func TestLiveOcclusionScan(t *testing.T) {
	if os.Getenv("ORCH_LIVE_WEBVIEW2") == "" {
		t.Skip("set ORCH_LIVE_WEBVIEW2=1 to run against a real WebView2 runtime")
	}
	bundle := bundleOcclusion(t)
	parent := startLiveParentWindow(t)
	profile, err := os.MkdirTemp("", "orch-live-occlusion-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(profile) }()
	mgr := NewManager(profile)
	mgr.SetParentWindow(parent)
	time.Sleep(300 * time.Millisecond)
	defer mgr.CloseAll()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	info, err := mgr.Open(ctx, "occlusion", occlusionFixture, 1200, 800)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := mgr.SetViewport(info.ID, NativeBounds{X: 0, Y: 0, Width: 1200, Height: 800, ClipX: 0, ClipY: 0, ClipW: 1200, ClipH: 800, Visible: true}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := mgr.Evaluate(ctx, info.ID, bundle+`;window.Occ = Occ; window.__scan = () => JSON.stringify(Occ.scanOcclusion(document.getElementById('b'), {left: 100, top: 100, right: 900, bottom: 600})); window.__reset = () => document.querySelectorAll('.ov').forEach((e) => e.remove()); window.__scan(); 1`); err != nil {
		t.Fatalf("load bundle: %v", err)
	}

	add := func(style, inner string, attrs string) string {
		return `(() => { const d = document.createElement('div'); d.className = 'ov'; d.setAttribute('style', ` + "`" + style + "`" + `); ` + attrs + ` d.innerHTML = ` + "`" + inner + "`" + `; document.body.appendChild(d); return 1; })()`
	}
	cases := []occlusionCase{
		{"nothing over the browser", `1`, false, 0},
		{"transparent full-screen click catcher", add("position:fixed;inset:0;z-index:50", "", ""), false, 0},
		{"painted menu with transparent rows", add("position:absolute;left:300px;top:200px;width:200px;height:150px;background:#222;border-radius:10px;box-shadow:0 8px 24px rgba(0,0,0,.5);z-index:50", "<div style='padding:6px'>Rename</div><div style='padding:6px'>Delete</div>", ""), false, 1},
		{"small tooltip between grid points", add("position:absolute;left:433px;top:206px;width:38px;height:30px;background:#333;z-index:60", "", ""), false, 1},
		{"semi-transparent modal backdrop", add("position:fixed;inset:0;background:rgba(0,0,0,.5);z-index:80", "", ""), true, 0},
		{"underlay pill", add("position:absolute;left:450px;top:540px;width:160px;height:36px;background:#16171a;border-radius:18px;z-index:50", "", "d.setAttribute('data-browser-underlay', '');"), false, 0},
		{"fully transparent painted panel", add("position:absolute;left:300px;top:200px;width:200px;height:150px;background:#222;opacity:0;z-index:50", "", ""), false, 0},
		{"menu inside transparent full-screen portal", add("position:fixed;inset:0;z-index:70", "<div style='position:absolute;left:600px;top:300px;width:180px;height:120px;background:#1b1b1f;border-radius:8px'>Item</div>", ""), false, 1},
		{"frosted glass panel", add("position:absolute;left:200px;top:400px;width:220px;height:90px;backdrop-filter:blur(12px);z-index:50", "", ""), false, 1},
	}
	failures := 0
	for _, c := range cases {
		if _, err := mgr.Evaluate(ctx, info.ID, `window.__reset(); 1`); err != nil {
			t.Fatal(err)
		}
		if _, err := mgr.Evaluate(ctx, info.ID, c.setup); err != nil {
			t.Fatalf("%s setup: %v", c.name, err)
		}
		v, err := mgr.Evaluate(ctx, info.ID, `window.__scan()`)
		if err != nil {
			t.Fatalf("%s scan: %v", c.name, err)
		}
		raw, _ := v.(string)
		var res struct {
			Full  bool `json:"full"`
			Holes []struct {
				Left, Top, Right, Bottom, Radius float64
			} `json:"holes"`
		}
		_ = json.Unmarshal([]byte(raw), &res)
		ok := res.Full == c.wantFull && len(res.Holes) == c.wantHoles
		mark := "ok  "
		if !ok {
			mark = "FAIL"
			failures++
		}
		t.Logf("%s %-44s full=%v holes=%s", mark, c.name, res.Full, raw)
	}
	if failures > 0 {
		t.Errorf("%d occlusion cases failed", failures)
	}
}
