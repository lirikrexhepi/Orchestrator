package browser

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
)

type AimMark struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Label string  `json:"label,omitempty"`
}

func decodeScreenshot(b64, mimeType string) (*image.RGBA, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	var src image.Image
	if mimeType == "image/png" {
		src, err = png.Decode(bytes.NewReader(raw))
	} else {
		src, err = jpeg.Decode(bytes.NewReader(raw))
	}
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst, nil
}

func encodeScreenshot(img image.Image, mimeType string) (string, error) {
	var out bytes.Buffer
	var err error
	if mimeType == "image/png" {
		err = png.Encode(&out, img)
	} else {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 82})
	}
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

func blendRGBA(dst *image.RGBA, x, y int, c color.RGBA) {
	b := dst.Bounds()
	if x < b.Min.X || y < b.Min.Y || x >= b.Max.X || y >= b.Max.Y {
		return
	}
	cur := dst.RGBAAt(x, y)
	a := uint32(c.A)
	inv := 255 - a
	dst.SetRGBA(x, y, color.RGBA{
		R: uint8((uint32(cur.R)*inv + uint32(c.R)*a) / 255),
		G: uint8((uint32(cur.G)*inv + uint32(c.G)*a) / 255),
		B: uint8((uint32(cur.B)*inv + uint32(c.B)*a) / 255),
		A: 255,
	})
}

func fillDisc(dst *image.RGBA, cx, cy int, r float64, c color.RGBA) {
	ir := int(math.Ceil(r))
	for dy := -ir; dy <= ir; dy++ {
		for dx := -ir; dx <= ir; dx++ {
			if float64(dx*dx+dy*dy) <= r*r {
				blendRGBA(dst, cx+dx, cy+dy, c)
			}
		}
	}
}

func strokeRing(dst *image.RGBA, cx, cy int, r, width float64, c color.RGBA) {
	outer := r + width/2
	inner := r - width/2
	ir := int(math.Ceil(outer))
	for dy := -ir; dy <= ir; dy++ {
		for dx := -ir; dx <= ir; dx++ {
			d := math.Sqrt(float64(dx*dx + dy*dy))
			if d <= outer && d >= inner {
				blendRGBA(dst, cx+dx, cy+dy, c)
			}
		}
	}
}

func strokeLine(dst *image.RGBA, x0, y0, x1, y1 int, width int, c color.RGBA) {
	half := width / 2
	if x0 == x1 {
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		for y := y0; y <= y1; y++ {
			for w := -half; w <= half; w++ {
				blendRGBA(dst, x0+w, y, c)
			}
		}
		return
	}
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	for x := x0; x <= x1; x++ {
		for w := -half; w <= half; w++ {
			blendRGBA(dst, x, y0+w, c)
		}
	}
}

func drawCrosshair(dst *image.RGBA, cx, cy int) {
	outline := color.RGBA{R: 0, G: 0, B: 0, A: 200}
	accent := color.RGBA{R: 255, G: 40, B: 160, A: 255}
	strokeRing(dst, cx, cy, 9, 4, outline)
	strokeRing(dst, cx, cy, 9, 2, accent)
	for _, seg := range [][4]int{{-17, 0, -12, 0}, {12, 0, 17, 0}, {0, -17, 0, -12}, {0, 12, 0, 17}} {
		strokeLine(dst, cx+seg[0], cy+seg[1], cx+seg[2], cy+seg[3], 3, outline)
		strokeLine(dst, cx+seg[0], cy+seg[1], cx+seg[2], cy+seg[3], 1, accent)
	}
	fillDisc(dst, cx, cy, 2, outline)
	fillDisc(dst, cx, cy, 1, accent)
}

func DrawAimMarks(b64, mimeType string, originX, originY, cssWidth, cssHeight float64, marks []AimMark) (string, error) {
	if len(marks) == 0 {
		return b64, nil
	}
	dst, err := decodeScreenshot(b64, mimeType)
	if err != nil {
		return b64, err
	}
	imgW := float64(dst.Bounds().Dx())
	imgH := float64(dst.Bounds().Dy())
	if cssWidth <= 0 {
		cssWidth = imgW
	}
	if cssHeight <= 0 {
		cssHeight = imgH
	}
	sx := imgW / cssWidth
	sy := imgH / cssHeight
	bg := color.RGBA{R: 15, G: 15, B: 18, A: 220}
	fg := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for i, mk := range marks {
		px := int(math.Round((mk.X - originX) * sx))
		py := int(math.Round((mk.Y - originY) * sy))
		drawCrosshair(dst, px, py)
		label := strings.TrimSpace(mk.Label)
		if label == "" {
			label = fmt.Sprintf("%d", i+1)
		}
		drawText(dst, px+14, py+10, label, bg, fg)
	}
	return encodeScreenshot(dst, mimeType)
}

func downscale(src *image.RGBA, w, h int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if w >= sw && h >= sh {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	fx := float64(sw) / float64(w)
	fy := float64(sh) / float64(h)
	for y := 0; y < h; y++ {
		y0 := int(float64(y) * fy)
		y1 := int(float64(y+1) * fy)
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0 := int(float64(x) * fx)
			x1 := int(float64(x+1) * fx)
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, n uint32
			for yy := y0; yy < y1 && yy < sh; yy++ {
				off := src.PixOffset(x0, yy)
				for xx := x0; xx < x1 && xx < sw; xx++ {
					r += uint32(src.Pix[off])
					g += uint32(src.Pix[off+1])
					b += uint32(src.Pix[off+2])
					off += 4
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			o := dst.PixOffset(x, y)
			dst.Pix[o] = uint8(r / n)
			dst.Pix[o+1] = uint8(g / n)
			dst.Pix[o+2] = uint8(b / n)
			dst.Pix[o+3] = 255
		}
	}
	return dst
}

const maxContactSheetEdge = 2000

func ContactSheet(frames []string, mimeType string, labels []string) (string, int, int, error) {
	if len(frames) == 0 {
		return "", 0, 0, fmt.Errorf("no frames")
	}
	imgs := make([]*image.RGBA, 0, len(frames))
	for _, f := range frames {
		img, err := decodeScreenshot(f, mimeType)
		if err != nil {
			return "", 0, 0, err
		}
		imgs = append(imgs, img)
	}
	n := len(imgs)
	cols := int(math.Ceil(math.Sqrt(float64(n))))
	if n == 2 {
		cols = 2
	}
	rows := int(math.Ceil(float64(n) / float64(cols)))
	fw := imgs[0].Bounds().Dx()
	fh := imgs[0].Bounds().Dy()
	gap := 6
	tileW := fw
	if tileW*cols+gap*(cols-1) > maxContactSheetEdge {
		tileW = (maxContactSheetEdge - gap*(cols-1)) / cols
	}
	tileH := int(math.Round(float64(fh) * float64(tileW) / float64(fw)))
	if tileH*rows+gap*(rows-1) > maxContactSheetEdge {
		tileH = (maxContactSheetEdge - gap*(rows-1)) / rows
		tileW = int(math.Round(float64(fw) * float64(tileH) / float64(fh)))
	}
	if tileW < 1 || tileH < 1 {
		return "", 0, 0, fmt.Errorf("frames too small")
	}
	sheetW := tileW*cols + gap*(cols-1)
	sheetH := tileH*rows + gap*(rows-1)
	sheet := image.NewRGBA(image.Rect(0, 0, sheetW, sheetH))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{C: color.RGBA{R: 10, G: 10, B: 12, A: 255}}, image.Point{}, draw.Src)
	bg := color.RGBA{R: 15, G: 15, B: 18, A: 220}
	fg := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for i, img := range imgs {
		col := i % cols
		row := i / cols
		x := col * (tileW + gap)
		y := row * (tileH + gap)
		tile := downscale(img, tileW, tileH)
		draw.Draw(sheet, image.Rect(x, y, x+tileW, y+tileH), tile, tile.Bounds().Min, draw.Src)
		label := fmt.Sprintf("%d", i+1)
		if i < len(labels) && strings.TrimSpace(labels[i]) != "" {
			label = labels[i]
		}
		drawText(sheet, x+4, y+4, label, bg, fg)
	}
	data, err := encodeScreenshot(sheet, mimeType)
	if err != nil {
		return "", 0, 0, err
	}
	return data, sheetW, sheetH, nil
}

var letterGlyphs = map[rune][5]uint8{
	'A': {0b010, 0b101, 0b111, 0b101, 0b101},
	'B': {0b110, 0b101, 0b110, 0b101, 0b110},
	'C': {0b011, 0b100, 0b100, 0b100, 0b011},
	'D': {0b110, 0b101, 0b101, 0b101, 0b110},
	'E': {0b111, 0b100, 0b110, 0b100, 0b111},
	'F': {0b111, 0b100, 0b110, 0b100, 0b100},
	'G': {0b011, 0b100, 0b101, 0b101, 0b011},
	'H': {0b101, 0b101, 0b111, 0b101, 0b101},
	'I': {0b111, 0b010, 0b010, 0b010, 0b111},
	'J': {0b001, 0b001, 0b001, 0b101, 0b010},
	'K': {0b101, 0b101, 0b110, 0b101, 0b101},
	'L': {0b100, 0b100, 0b100, 0b100, 0b111},
	'M': {0b101, 0b111, 0b111, 0b101, 0b101},
	'N': {0b110, 0b101, 0b101, 0b101, 0b101},
	'O': {0b010, 0b101, 0b101, 0b101, 0b010},
	'P': {0b110, 0b101, 0b110, 0b100, 0b100},
	'Q': {0b010, 0b101, 0b101, 0b110, 0b011},
	'R': {0b110, 0b101, 0b110, 0b101, 0b101},
	'S': {0b011, 0b100, 0b010, 0b001, 0b110},
	'T': {0b111, 0b010, 0b010, 0b010, 0b010},
	'U': {0b101, 0b101, 0b101, 0b101, 0b111},
	'V': {0b101, 0b101, 0b101, 0b101, 0b010},
	'W': {0b101, 0b101, 0b111, 0b111, 0b101},
	'X': {0b101, 0b101, 0b010, 0b101, 0b101},
	'Y': {0b101, 0b101, 0b010, 0b010, 0b010},
	'Z': {0b111, 0b001, 0b010, 0b100, 0b111},
	'-': {0b000, 0b000, 0b111, 0b000, 0b000},
	'.': {0b000, 0b000, 0b000, 0b000, 0b010},
	':': {0b000, 0b010, 0b000, 0b010, 0b000},
	'#': {0b101, 0b111, 0b101, 0b111, 0b101},
	'/': {0b001, 0b001, 0b010, 0b100, 0b100},
	'(': {0b010, 0b100, 0b100, 0b100, 0b010},
	')': {0b010, 0b001, 0b001, 0b001, 0b010},
}

func glyphFor(ch rune) ([5]uint8, bool) {
	if g, ok := digitGlyphs[ch]; ok {
		return g, true
	}
	up := []rune(strings.ToUpper(string(ch)))
	if len(up) == 1 {
		if g, ok := letterGlyphs[up[0]]; ok {
			return g, true
		}
	}
	return [5]uint8{}, false
}

func drawText(dst *image.RGBA, x, y int, text string, bg, fg color.RGBA) {
	runes := []rune(text)
	if len(runes) > 24 {
		runes = append(runes[:23], '.')
	}
	const px = 2
	w := len(runes)*4*px + 4
	h := 5*px + 6
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			blendRGBA(dst, x+dx, y+dy, bg)
		}
	}
	cx := x + 3
	cy := y + 3
	for _, ch := range runes {
		if glyph, ok := glyphFor(ch); ok {
			for row := 0; row < 5; row++ {
				for col := 0; col < 3; col++ {
					if glyph[row]&(1<<(2-col)) == 0 {
						continue
					}
					for sy := 0; sy < px; sy++ {
						for sx := 0; sx < px; sx++ {
							blendRGBA(dst, cx+col*px+sx, cy+row*px+sy, fg)
						}
					}
				}
			}
		}
		cx += 4 * px
	}
}
