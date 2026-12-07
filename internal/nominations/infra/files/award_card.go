package files

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const (
	cardWidth       = 1200
	cardHeight      = 680
	cardMargin      = 28
	cardGap         = 28
	cardJPEGQuality = 86
)

type AwardCardMaker struct{}

func NewAwardCardMaker() AwardCardMaker {
	return AwardCardMaker{}
}

func (AwardCardMaker) ComposeFaceOffCard(firstPhoto, secondPhoto, firstName, secondName, destination string) (string, error) {
	stamp := cardCacheStamp("faceoff-card-v1", []string{firstName, secondName}, firstPhoto, secondPhoto)
	if strings.TrimSpace(destination) != "" && hasValidCache(destination, stamp) {
		return destination, nil
	}
	firstImg := tryDecodeCardImage(firstPhoto)
	secondImg := tryDecodeCardImage(secondPhoto)
	if firstImg == nil && secondImg == nil {
		if strings.TrimSpace(destination) != "" {
			_ = os.Remove(destination)
			_ = os.Remove(cacheStampPath(destination))
		}
		return "", nil
	}
	if strings.TrimSpace(destination) == "" {
		return "", errors.New("face-off card destination is required")
	}

	canvas := image.NewRGBA(image.Rect(0, 0, cardWidth, cardHeight))
	bg := color.RGBA{R: 0x15, G: 0x1E, B: 0x2B, A: 0xFF}
	fillRect(canvas, canvas.Bounds(), bg)

	panelW := (cardWidth - 2*cardMargin - cardGap) / 2
	panelH := cardHeight - 2*cardMargin
	leftRect := image.Rect(cardMargin, cardMargin, cardMargin+panelW, cardMargin+panelH)
	rightRect := image.Rect(cardMargin+panelW+cardGap, cardMargin, cardMargin+2*panelW+cardGap, cardMargin+panelH)

	gold := color.RGBA{R: 0xF5, G: 0xC5, B: 0x42, A: 0xFF}
	goldOutline := color.RGBA{R: 0x3A, G: 0x2A, B: 0x06, A: 0xFF}
	cyan := color.RGBA{R: 0x6E, G: 0xC6, B: 0xE6, A: 0xFF}
	cyanOutline := color.RGBA{R: 0x10, G: 0x28, B: 0x38, A: 0xFF}
	inkDark := color.RGBA{R: 0x15, G: 0x1E, B: 0x2B, A: 0xFF}

	renderContestantPanel(canvas, leftRect, firstImg, firstName, "#1", gold, goldOutline, inkDark)
	renderContestantPanel(canvas, rightRect, secondImg, secondName, "#2", cyan, cyanOutline, inkDark)
	drawVSEmblem(canvas, cardWidth/2, cardHeight/2, gold)

	if err := writeCardJPEGAtomically(destination, canvas, cardJPEGQuality); err != nil {
		return "", err
	}
	if err := writeCacheStampAtomically(destination, stamp); err != nil {
		return "", err
	}
	return destination, nil
}

func (AwardCardMaker) CrownPhoto(source, destination string) (string, error) {
	if strings.TrimSpace(source) == "" {
		return "", nil
	}
	_, sourceOK := fileContentDigest(source)
	stamp := cardCacheStamp("crown-photo-v1", nil, source)
	if sourceOK && strings.TrimSpace(destination) != "" && hasValidCache(destination, stamp) {
		return destination, nil
	}
	if strings.TrimSpace(destination) == "" {
		return "", errors.New("crowned photo destination is required")
	}
	decoded, err := decodeCardImage(source)
	if err != nil {
		_ = os.Remove(destination)
		_ = os.Remove(cacheStampPath(destination))
		return "", fmt.Errorf("decoding source photo: %w", err)
	}
	bounds := decoded.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), decoded, bounds.Min, draw.Src)
	drawAwardCrown(canvas)
	if err := writeCardJPEGAtomically(destination, canvas, cardJPEGQuality); err != nil {
		return "", err
	}
	if err := writeCacheStampAtomically(destination, stamp); err != nil {
		return "", err
	}
	return destination, nil
}

func fileContentDigest(path string) (string, bool) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "empty", false
	}
	f, err := os.Open(trimmed)
	if err != nil {
		return "missing", false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "missing", false
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "missing", false
	}
	return fmt.Sprintf("sha256:%x", h.Sum(nil)), true
}

func cardCacheStamp(kind string, labels []string, sources ...string) string {
	h := sha256.New()
	writePart := func(part string) {
		fmt.Fprintf(h, "%d:%s\x00", len(part), part)
	}
	writePart(kind)
	fmt.Fprintf(h, "%d\x00", len(labels))
	for _, label := range labels {
		writePart(label)
	}
	fmt.Fprintf(h, "%d\x00", len(sources))
	for _, source := range sources {
		writePart(strings.TrimSpace(source))
		digest, _ := fileContentDigest(source)
		writePart(digest)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func cacheStampPath(destination string) string {
	return filepath.Join(filepath.Dir(destination), "."+filepath.Base(destination)+".sha256")
}

func hasValidCache(path, wantStamp string) bool {
	if strings.TrimSpace(path) == "" || wantStamp == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return false
	}
	got, err := os.ReadFile(cacheStampPath(path))
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(got)) == wantStamp
}

func writeCacheStampAtomically(destination, stamp string) error {
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating stamp directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".award-card-*.sha256")
	if err != nil {
		return fmt.Errorf("creating stamp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := io.WriteString(tmp, stamp+"\n"); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing stamp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing stamp file: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf("setting stamp mode: %w", err)
	}
	if err := os.Rename(tmpPath, cacheStampPath(destination)); err != nil {
		return fmt.Errorf("renaming stamp file: %w", err)
	}
	cleanup = false
	return nil
}

func tryDecodeCardImage(path string) image.Image {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	img, err := decodeCardImage(path)
	if err != nil {
		return nil
	}
	return img
}

func decodeCardImage(path string) (image.Image, error) {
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

func writeCardJPEGAtomically(destination string, img image.Image, quality int) error {
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating output directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".award-card-*.jpg")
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

func renderContestantPanel(
	canvas *image.RGBA,
	rect image.Rectangle,
	photo image.Image,
	name string,
	badge string,
	accent color.RGBA,
	accentOutline color.RGBA,
	ink color.RGBA,
) {
	if photo != nil {
		drawCoverBilinear(canvas, rect, photo)
	} else {
		drawPlaceholderPanel(canvas, rect, name, accent)
	}

	if label := cleanCardLabel(name); label != "" {
		drawBottomScrim(canvas, rect, 108)
		scale := 3
		maxChars := max(1, (rect.Dx()-40)/(6*scale))
		if len(label) > maxChars {
			label = strings.TrimSpace(label[:max(1, maxChars-1)]) + "."
		}
		textW := pixelTextWidth(label, scale)
		tx := rect.Min.X + (rect.Dx()-textW)/2
		ty := rect.Max.Y - 46
		drawPixelText(canvas, label, tx+2, ty+2, scale, color.RGBA{R: 0x05, G: 0x09, B: 0x10, A: 0xFF})
		drawPixelText(canvas, label, tx, ty, scale, color.RGBA{R: 0xF8, G: 0xFA, B: 0xFC, A: 0xFF})
	}

	badgeRect := image.Rect(rect.Min.X+18, rect.Min.Y+18, rect.Min.X+104, rect.Min.Y+64)
	drawRoundedBox(canvas, badgeRect, 10, accent, accentOutline, 2)
	badgeScale := 4
	bw := pixelTextWidth(badge, badgeScale)
	bh := 7 * badgeScale
	bx := badgeRect.Min.X + (badgeRect.Dx()-bw)/2
	by := badgeRect.Min.Y + (badgeRect.Dy()-bh)/2
	drawPixelText(canvas, badge, bx, by, badgeScale, ink)

	drawRectBorder(canvas, rect, 3, accent)
	inner := rect.Inset(3)
	drawRectBorder(canvas, inner, 1, color.RGBA{R: 0x0B, G: 0x11, B: 0x1A, A: 0xFF})
}

func drawCoverBilinear(dst *image.RGBA, dstRect image.Rectangle, src image.Image) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dw, dh := dstRect.Dx(), dstRect.Dy()
	if sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0 {
		return
	}

	srcRGBA := toRGBA(src)
	var cropX, cropY, cropW, cropH float64
	if float64(sw)/float64(sh) > float64(dw)/float64(dh) {
		cropH = float64(sh)
		cropW = float64(sh) * float64(dw) / float64(dh)
		cropX = (float64(sw) - cropW) / 2.0
		cropY = 0
	} else {
		cropW = float64(sw)
		cropH = float64(sw) * float64(dh) / float64(dw)
		cropX = 0
		cropY = (float64(sh) - cropH) / 2.0
	}

	maxSX := sw - 1
	maxSY := sh - 1
	for y := 0; y < dh; y++ {
		sy := cropY + (float64(y)+0.5)*cropH/float64(dh) - 0.5
		if sy < 0 {
			sy = 0
		} else if sy > float64(maxSY) {
			sy = float64(maxSY)
		}
		y0 := int(math.Floor(sy))
		y1 := min(y0+1, maxSY)
		fy := sy - float64(y0)

		for x := 0; x < dw; x++ {
			sx := cropX + (float64(x)+0.5)*cropW/float64(dw) - 0.5
			if sx < 0 {
				sx = 0
			} else if sx > float64(maxSX) {
				sx = float64(maxSX)
			}
			x0 := int(math.Floor(sx))
			x1 := min(x0+1, maxSX)
			fx := sx - float64(x0)

			c00 := srcRGBA.RGBAAt(x0, y0)
			c10 := srcRGBA.RGBAAt(x1, y0)
			c01 := srcRGBA.RGBAAt(x0, y1)
			c11 := srcRGBA.RGBAAt(x1, y1)

			dst.SetRGBA(dstRect.Min.X+x, dstRect.Min.Y+y, bilerpRGBA(c00, c10, c01, c11, fx, fy))
		}
	}
}

func toRGBA(src image.Image) *image.RGBA {
	if rgba, ok := src.(*image.RGBA); ok && rgba.Bounds().Min == (image.Point{}) {
		return rgba
	}
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Src)
	return out
}

func bilerpRGBA(c00, c10, c01, c11 color.RGBA, fx, fy float64) color.RGBA {
	w00 := (1 - fx) * (1 - fy)
	w10 := fx * (1 - fy)
	w01 := (1 - fx) * fy
	w11 := fx * fy
	return color.RGBA{
		R: uint8(math.Round(float64(c00.R)*w00 + float64(c10.R)*w10 + float64(c01.R)*w01 + float64(c11.R)*w11)),
		G: uint8(math.Round(float64(c00.G)*w00 + float64(c10.G)*w10 + float64(c01.G)*w01 + float64(c11.G)*w11)),
		B: uint8(math.Round(float64(c00.B)*w00 + float64(c10.B)*w10 + float64(c01.B)*w01 + float64(c11.B)*w11)),
		A: 0xFF,
	}
}

func drawPlaceholderPanel(dst *image.RGBA, rect image.Rectangle, name string, accent color.RGBA) {
	top := color.RGBA{R: 0x22, G: 0x30, B: 0x45, A: 0xFF}
	bottom := color.RGBA{R: 0x11, G: 0x19, B: 0x26, A: 0xFF}
	h := float64(max(1, rect.Dy()-1))
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		t := float64(y-rect.Min.Y) / h
		c := lerpCardRGBA(top, bottom, t)
		for x := rect.Min.X; x < rect.Max.X; x++ {
			dst.SetRGBA(x, y, c)
		}
	}

	cx := rect.Min.X + rect.Dx()/2
	cy := rect.Min.Y + rect.Dy()/2 - 14
	ringFill := color.RGBA{R: 0x1A, G: 0x25, B: 0x36, A: 0xFF}
	drawFilledCircle(dst, float64(cx), float64(cy), 74, ringFill, accent, 3)

	glyph := "?"
	if cleaned := cleanCardLabel(name); cleaned != "" {
		glyph = cleaned[:1]
	}
	scale := 10
	gw := pixelTextWidth(glyph, scale)
	gh := 7 * scale
	drawPixelText(dst, glyph, cx-gw/2, cy-gh/2, scale, accent)
}

func drawBottomScrim(dst *image.RGBA, rect image.Rectangle, height int) {
	scrimTop := max(rect.Min.Y, rect.Max.Y-height)
	dark := color.RGBA{R: 0x09, G: 0x0F, B: 0x18, A: 0xFF}
	span := float64(max(1, rect.Max.Y-scrimTop))
	for y := scrimTop; y < rect.Max.Y; y++ {
		progress := float64(y-scrimTop) / span
		alpha := progress * progress * 0.82
		for x := rect.Min.X; x < rect.Max.X; x++ {
			bg := dst.RGBAAt(x, y)
			dst.SetRGBA(x, y, lerpCardRGBA(bg, dark, alpha))
		}
	}
}

func drawVSEmblem(dst *image.RGBA, cx, cy int, gold color.RGBA) {
	shadow := color.RGBA{R: 0x07, G: 0x0B, B: 0x12, A: 0xFF}
	fill := color.RGBA{R: 0x0F, G: 0x17, B: 0x2A, A: 0xFF}
	drawSoftCircleShadow(dst, float64(cx), float64(cy), 54, 62, shadow)
	drawFilledCircle(dst, float64(cx), float64(cy), 52, fill, gold, 4)
	drawFilledCircle(dst, float64(cx), float64(cy), 45, fill, color.RGBA{R: 0x33, G: 0x41, B: 0x55, A: 0xFF}, 1.5)

	scale := 5
	tw := pixelTextWidth("VS", scale)
	th := 7 * scale
	tx := cx - tw/2
	ty := cy - th/2
	drawPixelText(dst, "VS", tx+2, ty+2, scale, color.RGBA{R: 0x04, G: 0x07, B: 0x0E, A: 0xFF})
	drawPixelText(dst, "VS", tx, ty, scale, gold)
}

func drawSoftCircleShadow(dst *image.RGBA, cx, cy, innerR, outerR float64, shadow color.RGBA) {
	b := dst.Bounds()
	minX := max(b.Min.X, int(math.Floor(cx-outerR-1)))
	maxX := min(b.Max.X-1, int(math.Ceil(cx+outerR+1)))
	minY := max(b.Min.Y, int(math.Floor(cy-outerR-1)))
	maxY := min(b.Max.Y-1, int(math.Ceil(cy+outerR+1)))
	span := math.Max(1, outerR-innerR)
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			if d < innerR || d > outerR {
				continue
			}
			alpha := (1.0 - (d-innerR)/span) * 0.55
			bg := dst.RGBAAt(x, y)
			dst.SetRGBA(x, y, lerpCardRGBA(bg, shadow, alpha))
		}
	}
}

func drawFilledCircle(dst *image.RGBA, cx, cy, radius float64, fill, stroke color.RGBA, strokeWidth float64) {
	b := dst.Bounds()
	minX := max(b.Min.X, int(math.Floor(cx-radius-2)))
	maxX := min(b.Max.X-1, int(math.Ceil(cx+radius+2)))
	minY := max(b.Min.Y, int(math.Floor(cy-radius-2)))
	maxY := min(b.Max.Y-1, int(math.Ceil(cy+radius+2)))
	inner := radius - strokeWidth

	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			if d >= radius+0.5 {
				continue
			}
			if d <= inner-0.5 {
				dst.SetRGBA(x, y, fill)
			} else if d < inner+0.5 {
				dst.SetRGBA(x, y, lerpCardRGBA(fill, stroke, d-(inner-0.5)))
			} else if d <= radius-0.5 {
				dst.SetRGBA(x, y, stroke)
			} else {
				alpha := clampCard01(radius + 0.5 - d)
				bg := dst.RGBAAt(x, y)
				dst.SetRGBA(x, y, lerpCardRGBA(bg, stroke, alpha))
			}
		}
	}
}

func drawRoundedBox(dst *image.RGBA, rect image.Rectangle, radius float64, fill, stroke color.RGBA, strokeWidth float64) {
	cx := float64(rect.Min.X+rect.Max.X) / 2.0
	cy := float64(rect.Min.Y+rect.Max.Y) / 2.0
	hx := float64(rect.Dx())/2.0 - radius
	hy := float64(rect.Dy())/2.0 - radius

	b := dst.Bounds()
	minX := max(b.Min.X, rect.Min.X-2)
	maxX := min(b.Max.X-1, rect.Max.X+2)
	minY := max(b.Min.Y, rect.Min.Y-2)
	maxY := min(b.Max.Y-1, rect.Max.Y+2)

	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			qx := math.Abs(float64(x)+0.5-cx) - hx
			qy := math.Abs(float64(y)+0.5-cy) - hy
			outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
			inside := math.Min(math.Max(qx, qy), 0)
			sdf := outside + inside - radius
			if sdf >= 0.5 {
				continue
			}
			if sdf <= -strokeWidth-0.5 {
				dst.SetRGBA(x, y, fill)
			} else if sdf < -strokeWidth+0.5 {
				dst.SetRGBA(x, y, lerpCardRGBA(fill, stroke, sdf-(-strokeWidth-0.5)))
			} else if sdf <= -0.5 {
				dst.SetRGBA(x, y, stroke)
			} else {
				alpha := clampCard01(0.5 - sdf)
				bg := dst.RGBAAt(x, y)
				dst.SetRGBA(x, y, lerpCardRGBA(bg, stroke, alpha))
			}
		}
	}
}

func fillRect(dst *image.RGBA, rect image.Rectangle, c color.RGBA) {
	clipped := rect.Intersect(dst.Bounds())
	for y := clipped.Min.Y; y < clipped.Max.Y; y++ {
		for x := clipped.Min.X; x < clipped.Max.X; x++ {
			dst.SetRGBA(x, y, c)
		}
	}
}

func drawRectBorder(dst *image.RGBA, rect image.Rectangle, thickness int, c color.RGBA) {
	fillRect(dst, image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+thickness), c)
	fillRect(dst, image.Rect(rect.Min.X, rect.Max.Y-thickness, rect.Max.X, rect.Max.Y), c)
	fillRect(dst, image.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+thickness, rect.Max.Y), c)
	fillRect(dst, image.Rect(rect.Max.X-thickness, rect.Min.Y, rect.Max.X, rect.Max.Y), c)
}

type awardCrownPoint struct {
	x float64
	y float64
}

type awardCrownCircle struct {
	x float64
	y float64
	r float64
}

func drawAwardCrown(dst *image.RGBA) {
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		return
	}
	crownW := max(20, min(w*20/100, w-8))
	crownH := max(14, min(crownW*62/100, h*28/100))
	crownW = max(20, min(crownW, crownH*180/100))
	x0 := float64(b.Min.X) + float64(w-crownW)/2.0
	y0 := float64(b.Min.Y) + float64(max(2, h*3/100))
	fw := float64(crownW)
	fh := float64(crownH)

	poly := []awardCrownPoint{
		{x0 + 0.08*fw, y0 + 0.24*fh},
		{x0 + 0.30*fw, y0 + 0.56*fh},
		{x0 + 0.50*fw, y0 + 0.12*fh},
		{x0 + 0.70*fw, y0 + 0.56*fh},
		{x0 + 0.92*fw, y0 + 0.24*fh},
		{x0 + 0.85*fw, y0 + 0.92*fh},
		{x0 + 0.15*fw, y0 + 0.92*fh},
	}
	tips := []awardCrownCircle{
		{x: x0 + 0.08*fw, y: y0 + 0.20*fh, r: 0.065 * fw},
		{x: x0 + 0.50*fw, y: y0 + 0.09*fh, r: 0.075 * fw},
		{x: x0 + 0.92*fw, y: y0 + 0.20*fh, r: 0.065 * fw},
	}

	outlinePx := math.Max(1.8, fw*0.028)
	outlineColor := color.RGBA{R: 0x3A, G: 0x2A, B: 0x06, A: 0xFF}
	goldTop := color.RGBA{R: 0xFD, G: 0xDE, B: 0x62, A: 0xFF}
	goldBottom := color.RGBA{R: 0xF5, G: 0xC5, B: 0x42, A: 0xFF}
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
		baseFill := lerpCardRGBA(goldTop, goldBottom, clampCard01(v))
		if v >= 0.72 && v <= 0.76 {
			baseFill = bandShade
		}
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			sdf := awardCrownSDF(px, py, poly, tips)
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
				dst.SetRGBA(x, y, lerpCardRGBA(fill, outlineColor, sdf+0.5))
			} else if sdf <= outlinePx-0.5 {
				dst.SetRGBA(x, y, outlineColor)
			} else {
				alpha := clampCard01(outlinePx + 0.5 - sdf)
				bg := dst.RGBAAt(x, y)
				dst.SetRGBA(x, y, lerpCardRGBA(bg, outlineColor, alpha))
			}
		}
	}
}

func awardCrownSDF(px, py float64, poly []awardCrownPoint, tips []awardCrownCircle) float64 {
	d := awardPolygonSignedDistance(px, py, poly)
	for _, tip := range tips {
		cd := math.Hypot(px-tip.x, py-tip.y) - tip.r
		if cd < d {
			d = cd
		}
	}
	return d
}

func awardPolygonSignedDistance(px, py float64, poly []awardCrownPoint) float64 {
	minDist := math.Inf(1)
	inside := false
	n := len(poly)
	for i := 0; i < n; i++ {
		a := poly[i]
		b := poly[(i+1)%n]
		if d := awardSegmentDistance(px, py, a.x, a.y, b.x, b.y); d < minDist {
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

func awardSegmentDistance(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	lengthSq := dx*dx + dy*dy
	if lengthSq == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := clampCard01(((px-ax)*dx + (py-ay)*dy) / lengthSq)
	projX := ax + t*dx
	projY := ay + t*dy
	return math.Hypot(px-projX, py-projY)
}

func clampCard01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerpCardRGBA(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{
		R: uint8(math.Round(float64(a.R)*(1-t) + float64(b.R)*t)),
		G: uint8(math.Round(float64(a.G)*(1-t) + float64(b.G)*t)),
		B: uint8(math.Round(float64(a.B)*(1-t) + float64(b.B)*t)),
		A: 0xFF,
	}
}

func cleanCardLabel(text string) string {
	upper := strings.ToUpper(strings.Join(strings.Fields(text), " "))
	var b strings.Builder
	for _, r := range upper {
		if _, ok := pixelFont5x7[r]; ok {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func pixelTextWidth(text string, scale int) int {
	n := len(text)
	if n == 0 {
		return 0
	}
	return (n*6 - 1) * scale
}

func drawPixelText(dst *image.RGBA, text string, x, y, scale int, c color.RGBA) {
	cursorX := x
	for _, r := range strings.ToUpper(text) {
		glyph, ok := pixelFont5x7[r]
		if !ok {
			cursorX += 6 * scale
			continue
		}
		for row := 0; row < 7; row++ {
			bits := glyph[row]
			for col := 0; col < 5; col++ {
				if bits&(1<<(4-col)) != 0 {
					fillRect(dst, image.Rect(
						cursorX+col*scale,
						y+row*scale,
						cursorX+(col+1)*scale,
						y+(row+1)*scale,
					), c)
				}
			}
		}
		cursorX += 6 * scale
	}
}

var pixelFont5x7 = map[rune][7]uint8{
	' ':  {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	'#':  {0x0A, 0x0A, 0x1F, 0x0A, 0x1F, 0x0A, 0x0A},
	'-':  {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'.':  {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	'\'': {0x04, 0x04, 0x08, 0x00, 0x00, 0x00, 0x00},
	'?':  {0x0E, 0x11, 0x01, 0x06, 0x04, 0x00, 0x04},
	'&':  {0x0C, 0x12, 0x14, 0x08, 0x15, 0x12, 0x0D},
	'0':  {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1':  {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2':  {0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
	'3':  {0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
	'4':  {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5':  {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6':  {0x0E, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x0E},
	'7':  {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8':  {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9':  {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x01, 0x0E},
	'A':  {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B':  {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C':  {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D':  {0x1E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x1E},
	'E':  {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F':  {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G':  {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H':  {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I':  {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J':  {0x07, 0x02, 0x02, 0x02, 0x12, 0x12, 0x0C},
	'K':  {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L':  {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M':  {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N':  {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O':  {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P':  {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q':  {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R':  {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S':  {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T':  {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U':  {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V':  {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W':  {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X':  {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y':  {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z':  {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
}
