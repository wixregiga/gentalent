package programs

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeSolidPNG(t *testing.T, path string, w, h int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func writeSolidJPEG(t *testing.T, path string, w, h int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
}

func TestPureGoCrownOverlayDrawsCrownOnPNGAndJPEGInputs(t *testing.T) {
	dir := t.TempDir()
	pngSrc := filepath.Join(dir, "source.png")
	jpgSrc := filepath.Join(dir, "source.jpg")
	bg := color.RGBA{R: 0x1A, G: 0x2B, B: 0x4C, A: 0xFF}
	writeSolidPNG(t, pngSrc, 400, 500, bg)
	writeSolidJPEG(t, jpgSrc, 640, 480, bg)

	overlay := NewPureGoCrownOverlay()
	for _, tc := range []struct {
		name string
		src  string
		dst  string
		w    int
		h    int
	}{
		{"png", pngSrc, filepath.Join(dir, "out", "from_png.jpg"), 400, 500},
		{"jpg", jpgSrc, filepath.Join(dir, "out", "from_jpg.jpg"), 640, 480},
	} {
		if err := overlay.Crown(context.Background(), tc.src, tc.dst); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		f, err := os.Open(tc.dst)
		if err != nil {
			t.Fatalf("%s open output: %v", tc.name, err)
		}
		img, format, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("%s decode output: %v", tc.name, err)
		}
		if format != "jpeg" {
			t.Fatalf("%s format = %q, want jpeg", tc.name, format)
		}
		if img.Bounds().Dx() != tc.w || img.Bounds().Dy() != tc.h {
			t.Fatalf("%s size = %dx%d, want %dx%d", tc.name, img.Bounds().Dx(), img.Bounds().Dy(), tc.w, tc.h)
		}
		goldPixels := 0
		for y := 0; y < tc.h/3; y++ {
			for x := tc.w / 4; x < tc.w*3/4; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r>>8 > 190 && g>>8 > 140 && b>>8 < 120 {
					goldPixels++
				}
			}
		}
		if goldPixels < 50 {
			t.Fatalf("%s expected visible golden crown near top-center, found only %d gold pixels", tc.name, goldPixels)
		}
		centerR, centerG, centerB, _ := img.At(tc.w/2, tc.h*2/3).RGBA()
		if centerR>>8 > 60 || centerG>>8 > 75 || centerB>>8 < 45 {
			t.Fatalf("%s lower portrait area was altered: rgb(%d,%d,%d)", tc.name, centerR>>8, centerG>>8, centerB>>8)
		}
	}
}

func TestPureGoCrownOverlayRejectsInvalidInputsAndCanceledContext(t *testing.T) {
	overlay := NewPureGoCrownOverlay()
	dir := t.TempDir()
	dst := filepath.Join(dir, "out.jpg")

	if err := overlay.Crown(context.Background(), "", dst); err == nil {
		t.Error("empty source accepted")
	}
	if err := overlay.Crown(context.Background(), filepath.Join(dir, "missing.jpg"), dst); err == nil {
		t.Error("missing source accepted")
	}
	if err := overlay.Crown(context.Background(), filepath.Join(dir, "missing.jpg"), ""); err == nil {
		t.Error("empty destination accepted")
	}

	src := filepath.Join(dir, "valid.png")
	writeSolidPNG(t, src, 200, 200, color.RGBA{R: 20, G: 30, B: 40, A: 255})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := overlay.Crown(ctx, src, dst); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination created after canceled context: %v", err)
	}
}
