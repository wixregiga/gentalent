package files_test

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gentalent/internal/nominations/infra/files"
)

func createPNG(t *testing.T, path string, w, h int, c color.RGBA) {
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

func createJPEG(t *testing.T, path string, w, h int, c color.RGBA) {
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

func decodeOutput(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

func TestComposeFaceOffCardRendersBothPhotosAndCachesOutput(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "ada.png")
	second := filepath.Join(dir, "grace.jpg")
	createPNG(t, first, 800, 400, color.RGBA{R: 0xC0, G: 0x30, B: 0x30, A: 0xFF})
	createJPEG(t, second, 400, 900, color.RGBA{R: 0x20, G: 0x80, B: 0xC0, A: 0xFF})

	dest := filepath.Join(dir, "cards", "faceoff_1.jpg")
	maker := files.NewAwardCardMaker()

	got, err := maker.ComposeFaceOffCard(first, second, "Ada Lovelace", "Grace Hopper", dest)
	if err != nil {
		t.Fatal(err)
	}
	if got != dest {
		t.Fatalf("got path %q, want %q", got, dest)
	}
	img := decodeOutput(t, dest)
	if img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 680 {
		t.Fatalf("dimensions = %dx%d, want 1200x680", img.Bounds().Dx(), img.Bounds().Dy())
	}

	leftR, leftG, leftB, _ := img.At(300, 300).RGBA()
	if leftR>>8 < 140 || leftG>>8 > 90 || leftB>>8 > 90 {
		t.Fatalf("left panel color unexpected: rgb(%d,%d,%d)", leftR>>8, leftG>>8, leftB>>8)
	}
	rightR, rightG, rightB, _ := img.At(900, 300).RGBA()
	if rightR>>8 > 90 || rightG>>8 < 100 || rightB>>8 < 140 {
		t.Fatalf("right panel color unexpected: rgb(%d,%d,%d)", rightR>>8, rightG>>8, rightB>>8)
	}

	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(dest, past, past); err != nil {
		t.Fatal(err)
	}
	cached, err := maker.ComposeFaceOffCard(first, second, "Ada Lovelace", "Grace Hopper", dest)
	if err != nil {
		t.Fatalf("cache hit failed: %v", err)
	}
	if cached != dest {
		t.Fatalf("cached path = %q, want %q", cached, dest)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(past) {
		t.Fatalf("expected cache hit without rewriting output file")
	}
}

func TestComposeFaceOffCardHandlesOneMissingPhotoWithPlaceholder(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "ada.png")
	createPNG(t, first, 500, 500, color.RGBA{R: 0x40, G: 0x90, B: 0x40, A: 0xFF})
	dest := filepath.Join(dir, "one_side.jpg")

	maker := files.NewAwardCardMaker()
	got, err := maker.ComposeFaceOffCard(first, filepath.Join(dir, "missing.jpg"), "Ada Lovelace", "Grace Hopper", dest)
	if err != nil {
		t.Fatal(err)
	}
	if got != dest {
		t.Fatalf("got %q, want %q", got, dest)
	}
	img := decodeOutput(t, dest)
	if img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 680 {
		t.Fatalf("dimensions = %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestComposeFaceOffCardReturnsEmptyWhenBothPhotosMissingOrEmpty(t *testing.T) {
	dir := t.TempDir()
	maker := files.NewAwardCardMaker()

	got, err := maker.ComposeFaceOffCard("", "", "Ada Lovelace", "Grace Hopper", filepath.Join(dir, "none.jpg"))
	if err != nil || got != "" {
		t.Fatalf("both empty got (%q, %v), want empty nil", got, err)
	}

	got, err = maker.ComposeFaceOffCard(filepath.Join(dir, "a.jpg"), filepath.Join(dir, "b.jpg"), "Ada", "Grace", filepath.Join(dir, "unreadable.jpg"))
	if err != nil || got != "" {
		t.Fatalf("both unreadable got (%q, %v), want empty nil", got, err)
	}
}

func TestCrownPhotoDrawsGoldenCrownAndCachesOutput(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "winner.png")
	createPNG(t, src, 500, 600, color.RGBA{R: 0x18, G: 0x26, B: 0x3D, A: 0xFF})
	dest := filepath.Join(dir, "crowned", "winner.jpg")

	maker := files.NewAwardCardMaker()
	got, err := maker.CrownPhoto(src, dest)
	if err != nil {
		t.Fatal(err)
	}
	if got != dest {
		t.Fatalf("got %q, want %q", got, dest)
	}
	img := decodeOutput(t, dest)
	if img.Bounds().Dx() != 500 || img.Bounds().Dy() != 600 {
		t.Fatalf("size = %dx%d, want 500x600", img.Bounds().Dx(), img.Bounds().Dy())
	}

	goldPixels := 0
	for y := 0; y < 180; y++ {
		for x := 125; x < 375; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 > 190 && g>>8 > 140 && b>>8 < 120 {
				goldPixels++
			}
		}
	}
	if goldPixels < 50 {
		t.Fatalf("expected golden crown top-center, found only %d gold pixels", goldPixels)
	}

	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(dest, past, past); err != nil {
		t.Fatal(err)
	}
	cached, err := maker.CrownPhoto(src, dest)
	if err != nil || cached != dest {
		t.Fatalf("cache hit got (%q, %v)", cached, err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(past) {
		t.Fatalf("expected CrownPhoto cache hit without rewriting output file")
	}
}

func TestCrownPhotoHandlesEmptyAndMissingSource(t *testing.T) {
	dir := t.TempDir()
	maker := files.NewAwardCardMaker()

	got, err := maker.CrownPhoto("", filepath.Join(dir, "empty.jpg"))
	if err != nil || got != "" {
		t.Fatalf("empty source got (%q, %v), want empty nil", got, err)
	}

	if _, err := maker.CrownPhoto(filepath.Join(dir, "does_not_exist.jpg"), filepath.Join(dir, "out.jpg")); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestComposeFaceOffCardAndCrownPhotoInvalidateCacheWhenSourceChangesEvenWithOlderMtimeOrDeletion(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "ada.png")
	second := filepath.Join(dir, "grace.jpg")
	createPNG(t, first, 400, 400, color.RGBA{R: 0xC0, G: 0x20, B: 0x20, A: 0xFF})
	createJPEG(t, second, 400, 400, color.RGBA{R: 0x20, G: 0x20, B: 0xC0, A: 0xFF})
	dest := filepath.Join(dir, "faceoff.jpg")
	maker := files.NewAwardCardMaker()

	if _, err := maker.ComposeFaceOffCard(first, second, "Ada Lovelace", "Grace Hopper", dest); err != nil {
		t.Fatal(err)
	}
	createPNG(t, first, 400, 400, color.RGBA{R: 0x20, G: 0xC0, B: 0x20, A: 0xFF})
	older := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(first, older, older); err != nil {
		t.Fatal(err)
	}
	if _, err := maker.ComposeFaceOffCard(first, second, "Ada Lovelace", "Grace Hopper", dest); err != nil {
		t.Fatal(err)
	}
	img := decodeOutput(t, dest)
	r, g, b, _ := img.At(300, 300).RGBA()
	if g>>8 < 140 || r>>8 > 90 || b>>8 > 90 {
		t.Fatalf("expected regenerated green left panel even with older source mtime, got rgb(%d,%d,%d)", r>>8, g>>8, b>>8)
	}

	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	got, err := maker.ComposeFaceOffCard(first, second, "Ada Lovelace", "Grace Hopper", dest)
	if err != nil || got != dest {
		t.Fatalf("deleting one source must regenerate with placeholder, got (%q, %v)", got, err)
	}
	oneDeleted := decodeOutput(t, dest)
	pr, pg, pb, _ := oneDeleted.At(120, 120).RGBA()
	if pg>>8 > 100 && pr>>8 < 90 && pb>>8 < 90 {
		t.Fatalf("expected placeholder background after deleting first source, still saw green rgb(%d,%d,%d)", pr>>8, pg>>8, pb>>8)
	}

	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	bothDeleted, err := maker.ComposeFaceOffCard(first, second, "Ada Lovelace", "Grace Hopper", dest)
	if err != nil || bothDeleted != "" {
		t.Fatalf("deleting both sources must invalidate cache and return empty, got (%q, %v)", bothDeleted, err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("stale cached card must be removed when both sources are missing, stat err=%v", err)
	}

	crownSrc := filepath.Join(dir, "champ.png")
	crownDest := filepath.Join(dir, "crowned.jpg")
	createPNG(t, crownSrc, 400, 400, color.RGBA{R: 0xC0, G: 0x20, B: 0x20, A: 0xFF})
	if _, err := maker.CrownPhoto(crownSrc, crownDest); err != nil {
		t.Fatal(err)
	}
	createPNG(t, crownSrc, 400, 400, color.RGBA{R: 0x20, G: 0x20, B: 0xC0, A: 0xFF})
	if err := os.Chtimes(crownSrc, older, older); err != nil {
		t.Fatal(err)
	}
	if _, err := maker.CrownPhoto(crownSrc, crownDest); err != nil {
		t.Fatal(err)
	}
	crowned := decodeOutput(t, crownDest)
	cr, cg, cb, _ := crowned.At(200, 350).RGBA()
	if cb>>8 < 140 || cr>>8 > 90 || cg>>8 > 90 {
		t.Fatalf("expected regenerated blue crowned photo even with older source mtime, got rgb(%d,%d,%d)", cr>>8, cg>>8, cb>>8)
	}

	if err := os.Remove(crownSrc); err != nil {
		t.Fatal(err)
	}
	if got, err := maker.CrownPhoto(crownSrc, crownDest); err == nil || got != "" {
		t.Fatalf("deleting CrownPhoto source must fail rather than serving stale cache, got (%q, %v)", got, err)
	}
}
