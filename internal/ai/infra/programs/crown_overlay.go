package programs

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const crownJPEGQuality = 86

type PureGoCrownOverlay struct{}

func NewPureGoCrownOverlay() PureGoCrownOverlay {
	return PureGoCrownOverlay{}
}

func (PureGoCrownOverlay) Crown(ctx context.Context, source, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(source) == "" {
		return errors.New("crown overlay needs a source image path")
	}
	if strings.TrimSpace(destination) == "" {
		return errors.New("crown overlay needs a destination image path")
	}
	decoded, err := decodeImageFile(source)
	if err != nil {
		return fmt.Errorf("decoding source image: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	bounds := decoded.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), decoded, bounds.Min, draw.Src)
	drawGoldenCrown(canvas)
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeJPEGAtomically(destination, canvas, crownJPEGQuality)
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

func writeJPEGAtomically(destination string, img image.Image, quality int) error {
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating output directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".crown-*.jpg")
	if err != nil {
		return fmt.Errorf("creating temporary file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := jpeg.Encode(tmp, img, &jpeg.Options{Quality: quality}); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("encoding JPEG: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temporary file: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf("setting file mode: %w", err)
	}
	if err := os.Rename(tmpPath, destination); err != nil {
		return fmt.Errorf("renaming temporary file: %w", err)
	}
	cleanup = false
	return nil
}

type crownPoint struct {
	x float64
	y float64
}

type crownCircle struct {
	x float64
	y float64
	r float64
}

func drawGoldenCrown(dst *image.RGBA) {
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		return
	}
	crownW := max(20, min(w*22/100, w-8))
	crownH := max(14, min(crownW*62/100, h*28/100))
	crownW = max(20, min(crownW, crownH*180/100))
	x0 := float64(b.Min.X) + float64(w-crownW)/2.0
	y0 := float64(b.Min.Y) + float64(max(2, h*3/100))
	fw := float64(crownW)
	fh := float64(crownH)

	poly := []crownPoint{
		{x0 + 0.08*fw, y0 + 0.24*fh},
		{x0 + 0.30*fw, y0 + 0.56*fh},
		{x0 + 0.50*fw, y0 + 0.12*fh},
		{x0 + 0.70*fw, y0 + 0.56*fh},
		{x0 + 0.92*fw, y0 + 0.24*fh},
		{x0 + 0.85*fw, y0 + 0.92*fh},
		{x0 + 0.15*fw, y0 + 0.92*fh},
	}
	tips := []crownCircle{
		{x: x0 + 0.08*fw, y: y0 + 0.20*fh, r: 0.065 * fw},
		{x: x0 + 0.50*fw, y: y0 + 0.09*fh, r: 0.075 * fw},
		{x: x0 + 0.92*fw, y: y0 + 0.20*fh, r: 0.065 * fw},
	}
	outlinePx := math.Max(1.8, fw*0.028)
	outlineColor := color.RGBA{R: 0x3A, G: 0x2A, B: 0x06, A: 0xFF}
	goldTop := color.RGBA{R: 0xFD, G: 0xDE, B: 0x62, A: 0xFF}
	goldBottom := color.RGBA{R: 0xE5, G: 0xAC, B: 0x24, A: 0xFF}
	bandShade := color.RGBA{R: 0xC9, G: 0x8F, B: 0x16, A: 0xFF}
	ruby := color.RGBA{R: 0xC6, G: 0x28, B: 0x28, A: 0xFF}
	sapphire := color.RGBA{R: 0x1E, G: 0x88, B: 0xE5, A: 0xFF}

	gemR := math.Max(1.5, fw*0.036)
	gems := []struct {
		cx float64
		cy float64
		c  color.RGBA
	}{
		{x0 + 0.32*fw, y0 + 0.81*fh, sapphire},
		{x0 + 0.50*fw, y0 + 0.81*fh, ruby},
		{x0 + 0.68*fw, y0 + 0.81*fh, sapphire},
	}

	pad := int(math.Ceil(outlinePx + 0.1*fw + 2))
	minX := max(b.Min.X, int(math.Floor(x0))-pad)
	maxX := min(b.Max.X-1, int(math.Ceil(x0+fw))+pad)
	minY := max(b.Min.Y, int(math.Floor(y0))-pad)
	maxY := min(b.Max.Y-1, int(math.Ceil(y0+fh))+pad)

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		v := (py - y0) / fh
		baseFill := lerpRGBA(goldTop, goldBottom, clamp01(v))
		if v >= 0.72 && v <= 0.76 {
			baseFill = bandShade
		}
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			sdf := crownSDF(px, py, poly, tips)
			if sdf >= outlinePx+0.5 {
				continue
			}
			fill := baseFill
			for _, g := range gems {
				if math.Hypot(px-g.cx, py-g.cy) <= gemR {
					fill = g.c
					break
				}
			}
			if sdf <= -0.5 {
				dst.SetRGBA(x, y, fill)
			} else if sdf < 0.5 {
				dst.SetRGBA(x, y, lerpRGBA(fill, outlineColor, sdf+0.5))
			} else if sdf <= outlinePx-0.5 {
				dst.SetRGBA(x, y, outlineColor)
			} else {
				alpha := clamp01(outlinePx + 0.5 - sdf)
				bg := dst.RGBAAt(x, y)
				dst.SetRGBA(x, y, lerpRGBA(bg, outlineColor, alpha))
			}
		}
	}
}

func crownSDF(px, py float64, poly []crownPoint, tips []crownCircle) float64 {
	d := polygonSignedDistance(px, py, poly)
	for _, tip := range tips {
		cd := math.Hypot(px-tip.x, py-tip.y) - tip.r
		if cd < d {
			d = cd
		}
	}
	return d
}

func polygonSignedDistance(px, py float64, poly []crownPoint) float64 {
	minDist := math.Inf(1)
	inside := false
	n := len(poly)
	for i := 0; i < n; i++ {
		a := poly[i]
		b := poly[(i+1)%n]
		if d := segmentDistance(px, py, a.x, a.y, b.x, b.y); d < minDist {
			minDist = d
		}
		if (a.y > py) != (b.y > py) {
			intersectX := a.x + (py-a.y)*(b.x-a.x)/(b.y-a.y)
			if px < intersectX {
				inside = !inside
			}
		}
	}
	if inside {
		return -minDist
	}
	return minDist
}

func segmentDistance(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	lengthSq := dx*dx + dy*dy
	if lengthSq == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := clamp01(((px-ax)*dx + (py-ay)*dy) / lengthSq)
	projX := ax + t*dx
	projY := ay + t*dy
	return math.Hypot(px-projX, py-projY)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{
		R: uint8(math.Round(float64(a.R)*(1-t) + float64(b.R)*t)),
		G: uint8(math.Round(float64(a.G)*(1-t) + float64(b.G)*t)),
		B: uint8(math.Round(float64(a.B)*(1-t) + float64(b.B)*t)),
		A: 0xFF,
	}
}
