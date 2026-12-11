package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestThreeHelperScriptShape(t *testing.T) {
	s := threeHelperInitScript
	if strings.Contains(s, "`") {
		t.Fatal("helper must not contain backticks")
	}
	for _, want := range []string{"__THREE_DEVTOOLS__", "__orchestrator3d", "observe", "pick", "project", "find", "nextFrame", "intersectTriangle", "intersectsBox", "recast"} {
		if !strings.Contains(s, want) {
			t.Fatalf("helper missing %q", want)
		}
	}
	depth := 0
	for _, r := range s {
		switch r {
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			depth--
		}
		if depth < 0 {
			t.Fatal("unbalanced brackets")
		}
	}
	if depth != 0 {
		t.Fatalf("unbalanced brackets: %d", depth)
	}
}

func threeBuildDir() string {
	candidates := []string{os.Getenv("ORCH_THREE_BUILD")}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "..", "..", "desktop", "frontend", "node_modules", "three", "build"))
	}
	candidates = append(candidates, filepath.Join("C:\\", "Users", "PC", "Projects", "project-home", "cfg-PHA-1706", "node_modules", "three", "build"))
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(c, "three.module.js")); err == nil {
			return c
		}
	}
	return ""
}

const threeTestPage = `<!DOCTYPE html><html><head><title>three-test</title>
<style>html,body{margin:0;height:100%;overflow:hidden}canvas{display:block}</style></head><body>
<script type="module">
import * as THREE from '/three/three.module.js';
try {
	const renderer = new THREE.WebGLRenderer({ antialias: false });
	renderer.setSize(window.innerWidth, window.innerHeight);
	document.body.appendChild(renderer.domElement);
	const scene = new THREE.Scene();
	const camera = new THREE.PerspectiveCamera(50, window.innerWidth / window.innerHeight, 0.1, 100);
	camera.position.set(0, 0, 5);
	camera.lookAt(0, 0, 0);
	const box = new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1), new THREE.MeshBasicMaterial({ color: 0xff0000 }));
	box.name = 'TargetBox';
	box.userData.kind = 'stair';
	scene.add(box);
	const side = new THREE.Mesh(new THREE.BoxGeometry(0.5, 0.5, 0.5), new THREE.MeshBasicMaterial({ color: 0x00ff00 }));
	side.name = 'SideBox';
	side.position.set(1.5, 0, 0);
	scene.add(side);
	const loop = () => { renderer.render(scene, camera); requestAnimationFrame(loop); };
	loop();
	window.__threeTestOK = true;
} catch (e) {
	window.__threeTestError = String(e && e.message || e);
}
</script></body></html>`

func TestLiveThreeHelper(t *testing.T) {
	if _, err := FindChromium(); err != nil {
		t.Skipf("no chromium: %v", err)
	}
	dir := threeBuildDir()
	if dir == "" {
		t.Skip("three.js build not found; set ORCH_THREE_BUILD")
	}
	mux := http.NewServeMux()
	mux.Handle("/three/", http.StripPrefix("/three/", http.FileServer(http.Dir(dir))))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(threeTestPage))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	mgr := NewManager(t.TempDir())
	defer mgr.CloseAll()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sess, err := mgr.Open(ctx, "three-thread", srv.URL+"/", 800, 600)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	ready, err := mgr.WaitFor(ctx, sess.ID, `window.__threeTestError || (window.__orchestrator3d && window.__orchestrator3d.ready() && window.__orchestrator3d.info().frames > 2)`, 20*time.Second)
	if err != nil {
		t.Fatalf("helper never saw a frame: %v (last %v)", err, ready)
	}
	if msg, ok := ready.(string); ok {
		t.Skipf("WebGL unavailable in headless chromium: %s", msg)
	}

	proj, err := mgr.Evaluate(ctx, sess.ID, `window.__orchestrator3d.project([0,0,0])`)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	p := proj.(map[string]any)
	if x, y := p["x"].(float64), p["y"].(float64); x < 395 || x > 405 || y < 295 || y > 305 || p["onScreen"] != true {
		t.Fatalf("origin should project to the canvas centre, got %v", p)
	}

	hits, err := mgr.Evaluate(ctx, sess.ID, `window.__orchestrator3d.pick(400, 300)`)
	if err != nil {
		t.Fatalf("pick: %v", err)
	}
	list := hits.([]any)
	if len(list) == 0 {
		t.Fatal("pick at centre returned no hits")
	}
	first := list[0].(map[string]any)
	if first["name"] != "TargetBox" {
		t.Fatalf("expected TargetBox first, got %v", first)
	}
	if pt := first["point"].([]any); pt[2].(float64) < 0.49 || pt[2].(float64) > 0.51 {
		t.Fatalf("expected front face hit at z=0.5, got %v", pt)
	}

	found, err := mgr.Evaluate(ctx, sess.ID, `window.__orchestrator3d.find('stair')`)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if fl := found.([]any); len(fl) != 1 || fl[0].(map[string]any)["name"] != "TargetBox" {
		t.Fatalf("find by userData failed: %v", found)
	}

	nf, err := mgr.Evaluate(ctx, sess.ID, `window.__orchestrator3d.nextFrame(3, 3000)`)
	if err != nil {
		t.Fatalf("nextFrame: %v", err)
	}
	if nf.(map[string]any)["timeout"] == true {
		t.Fatalf("nextFrame timed out: %v", nf)
	}

	snap, err := mgr.Snapshot(ctx, sess.ID)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if _, ok := snap.Bridges["window.__orchestrator3d"]; !ok {
		t.Fatalf("snapshot bridges missing helper: %v", snap.Bridges)
	}

	if err := mgr.SetUserMarks(sess.ID, []UserMark{{Kind: "pin", X: 400, Y: 300}, {Kind: "box", X: 380, Y: 280, W: 40, H: 40}}); err != nil {
		t.Fatalf("set marks: %v", err)
	}
	marks, err := mgr.InspectUserMarks(ctx, sess.ID)
	if err != nil {
		t.Fatalf("inspect marks: %v", err)
	}
	if len(marks) != 2 || marks[1].TargetX != 400 || marks[1].TargetY != 300 {
		t.Fatalf("unexpected marks: %+v", marks)
	}
	if len(marks[0].Hits) == 0 || marks[0].Hits[0]["name"] != "TargetBox" {
		t.Fatalf("mark should resolve to TargetBox, got %+v", marks[0].Hits)
	}
	if marks[0].Element == nil || marks[0].Element.Tag != "canvas" {
		t.Fatalf("mark element should be the canvas, got %+v", marks[0].Element)
	}

	reloadCtx, rc := context.WithTimeout(ctx, 20*time.Second)
	defer rc()
	if err := mgr.Reload(reloadCtx, sess.ID); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, err := mgr.WaitFor(ctx, sess.ID, `window.__orchestrator3d && window.__orchestrator3d.ready()`, 20*time.Second); err != nil {
		t.Fatalf("helper should survive reload: %v", err)
	}
}
