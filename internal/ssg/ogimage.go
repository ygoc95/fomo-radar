package ssg

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// writeOGImage renders a crisp 1200x630 Swiss Dark OpenGraph card with the geometric cat mark.
func writeOGImage(targetPath string) error {
	const w, h = 1200, 630

	bgCol := color.RGBA{0x0d, 0x0e, 0x10, 0xff}
	surfaceCol := color.RGBA{0x13, 0x15, 0x19, 0xff}
	borderCol := color.RGBA{0x25, 0x29, 0x32, 0xff}
	fgCol := color.RGBA{0xf0, 0xf2, 0xf5, 0xff}
	accentCol := color.RGBA{0xe5, 0x53, 0x3d, 0xff}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{bgCol}, image.Point{}, draw.Src)

	// Inner architectural card surface + 2px hairline frame
	card := image.Rect(48, 48, w-48, h-48)
	draw.Draw(img, card, &image.Uniform{surfaceCol}, image.Point{}, draw.Src)
	drawRectBorder(img, card, 2, borderCol)

	// Top Swiss vermilion signal bar (8px)
	draw.Draw(img, image.Rect(48, 48, w-48, 56), &image.Uniform{accentCol}, image.Point{}, draw.Src)

	// Horizontal Swiss framing rules flanking the centered emblem
	draw.Draw(img, image.Rect(120, h/2-1, 415, h/2+1), &image.Uniform{borderCol}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(w-415, h/2-1, w-120, h/2+1), &image.Uniform{borderCol}, image.Point{}, draw.Src)

	// Geometric Cat Emblem (scaled 8x from 36x36 viewBox, centered at 600, 315)
	const scale = 8.0
	ox := float64(w)/2.0 - 18.0*scale
	oy := float64(h)/2.0 - 18.0*scale

	pts := [][2]float64{
		{6, 27}, {6, 7}, {13, 14}, {23, 14}, {30, 7}, {30, 27}, {25, 32}, {11, 32}, {6, 27},
	}
	for i := 0; i < len(pts)-1; i++ {
		drawThickLine(img,
			ox+pts[i][0]*scale, oy+pts[i][1]*scale,
			ox+pts[i+1][0]*scale, oy+pts[i+1][1]*scale,
			8.5, fgCol,
		)
	}

	// Vermilion cat eyes
	eyeL := image.Rect(int(ox+12*scale), int(oy+18*scale), int(ox+15*scale), int(oy+21.5*scale))
	eyeR := image.Rect(int(ox+21*scale), int(oy+18*scale), int(ox+24*scale), int(oy+21.5*scale))
	draw.Draw(img, eyeL, &image.Uniform{accentCol}, image.Point{}, draw.Src)
	draw.Draw(img, eyeR, &image.Uniform{accentCol}, image.Point{}, draw.Src)

	// Geometric nose triangle
	drawFilledTriangle(img,
		ox+16.5*scale, oy+24.5*scale,
		ox+19.5*scale, oy+24.5*scale,
		ox+18.0*scale, oy+26.5*scale,
		fgCol,
	)

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(targetPath)
	if err != nil {
		return err
	}
	defer f.Close()

	return png.Encode(f, img)
}

func drawRectBorder(img *image.RGBA, r image.Rectangle, thickness int, col color.RGBA) {
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+thickness), &image.Uniform{col}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Min.X, r.Max.Y-thickness, r.Max.X, r.Max.Y), &image.Uniform{col}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+thickness, r.Max.Y), &image.Uniform{col}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Max.X-thickness, r.Min.Y, r.Max.X, r.Max.Y), &image.Uniform{col}, image.Point{}, draw.Src)
}

func drawThickLine(img *image.RGBA, x0, y0, x1, y1, radius float64, col color.RGBA) {
	minX := int(math.Floor(math.Min(x0, x1) - radius - 1))
	maxX := int(math.Ceil(math.Max(x0, x1) + radius + 1))
	minY := int(math.Floor(math.Min(y0, y1) - radius - 1))
	maxY := int(math.Ceil(math.Max(y0, y1) + radius + 1))

	dx, dy := x1-x0, y1-y0
	lenSq := dx*dx + dy*dy

	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			t := 0.0
			if lenSq > 0 {
				t = ((float64(x)-x0)*dx + (float64(y)-y0)*dy) / lenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			px := x0 + t*dx
			py := y0 + t*dy
			dist := math.Hypot(float64(x)-px, float64(y)-py)
			if dist <= radius {
				img.SetRGBA(x, y, col)
			}
		}
	}
}

func drawFilledTriangle(img *image.RGBA, x1, y1, x2, y2, x3, y3 float64, col color.RGBA) {
	minX := int(math.Floor(math.Min(x1, math.Min(x2, x3))))
	maxX := int(math.Ceil(math.Max(x1, math.Max(x2, x3))))
	minY := int(math.Floor(math.Min(y1, math.Min(y2, y3))))
	maxY := int(math.Ceil(math.Max(y1, math.Max(y2, y3))))

	edge := func(ax, ay, bx, by, px, py float64) float64 {
		return (px-ax)*(by-ay) - (py-ay)*(bx-ax)
	}

	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			w1 := edge(x1, y1, x2, y2, px, py)
			w2 := edge(x2, y2, x3, y3, px, py)
			w3 := edge(x3, y3, x1, y1, px, py)
			if (w1 >= 0 && w2 >= 0 && w3 >= 0) || (w1 <= 0 && w2 <= 0 && w3 <= 0) {
				img.SetRGBA(x, y, col)
			}
		}
	}
}
