package browser

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
)

func solidPNG(t *testing.T, w, h int, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func decodeTestPNG(t *testing.T, b64 string) *image.RGBA {
	t.Helper()
	img, err := decodeScreenshot(b64, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestDrawAimMarksRespectsZoomRegion(t *testing.T) {
	src := solidPNG(t, 400, 200, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	out, err := DrawAimMarks(src, "image/png", 100, 50, 200, 100, []AimMark{{X: 150, Y: 75, Label: "stair"}})
	if err != nil {
		t.Fatal(err)
	}
	img := decodeTestPNG(t, out)
	ringPx := img.RGBAAt(100+9, 50)
	if ringPx.R == 255 && ringPx.G == 255 && ringPx.B == 255 {
		t.Fatalf("expected crosshair ring at image (109,50) for css (150,75) at 2x zoom, got %v", ringPx)
	}
	far := img.RGBAAt(5, 195)
	if far.R != 255 || far.G != 255 || far.B != 255 {
		t.Fatalf("unexpected paint far from the mark: %v", far)
	}
}

func TestContactSheetLayout(t *testing.T) {
	frames := []string{
		solidPNG(t, 300, 200, color.RGBA{R: 255, A: 255}),
		solidPNG(t, 300, 200, color.RGBA{G: 255, A: 255}),
		solidPNG(t, 300, 200, color.RGBA{B: 255, A: 255}),
	}
	out, w, h, err := ContactSheet(frames, "image/png", nil)
	if err != nil {
		t.Fatal(err)
	}
	if w != 300*2+6 || h != 200*2+6 {
		t.Fatalf("unexpected sheet size %dx%d", w, h)
	}
	img := decodeTestPNG(t, out)
	if c := img.RGBAAt(150, 150); c.R != 255 || c.G != 0 {
		t.Fatalf("frame 1 should be red at its centre, got %v", c)
	}
	if c := img.RGBAAt(306+150, 150); c.G != 255 || c.R != 0 {
		t.Fatalf("frame 2 should be green, got %v", c)
	}
	if c := img.RGBAAt(150, 206+150); c.B != 255 {
		t.Fatalf("frame 3 should be blue, got %v", c)
	}
}

func TestContactSheetCapsSize(t *testing.T) {
	frames := make([]string, 12)
	for i := range frames {
		frames[i] = solidPNG(t, 1600, 1000, color.RGBA{R: 10, G: 10, B: 10, A: 255})
	}
	_, w, h, err := ContactSheet(frames, "image/png", nil)
	if err != nil {
		t.Fatal(err)
	}
	if w > maxContactSheetEdge || h > maxContactSheetEdge {
		t.Fatalf("sheet too large: %dx%d", w, h)
	}
}

func TestUserMarksStoreAndTargets(t *testing.T) {
	mgr := NewManager(t.TempDir())
	mgr.tabs["tab-m"] = &tab{id: "tab-m", subscribers: make(map[chan tabEvent]struct{})}
	if err := mgr.SetUserMarks("missing", []UserMark{{X: 1}}); err != ErrTabNotFound {
		t.Fatalf("expected ErrTabNotFound, got %v", err)
	}
	if err := mgr.SetUserMarks("tab-m", []UserMark{{X: 10, Y: 20}, {Kind: "Box", X: 0, Y: 0, W: 100, H: 50}, {Kind: "line", X: 5, Y: 5, W: 10, H: -5}}); err != nil {
		t.Fatal(err)
	}
	marks := mgr.UserMarks("tab-m")
	if len(marks) != 3 || marks[0].Kind != "pin" || marks[1].Kind != "box" || marks[2].Index != 3 || marks[0].At == 0 {
		t.Fatalf("unexpected normalized marks: %+v", marks)
	}
	if x, y := markTargetPoint(marks[1]); x != 50 || y != 25 {
		t.Fatalf("box target should be its centre, got %v,%v", x, y)
	}
	if x, y := markTargetPoint(marks[2]); x != 15 || y != 0 {
		t.Fatalf("line target should be its end, got %v,%v", x, y)
	}
	_ = mgr.SetUserMarks("tab-m", nil)
	if len(mgr.UserMarks("tab-m")) != 0 {
		t.Fatal("empty list should clear marks")
	}
}
