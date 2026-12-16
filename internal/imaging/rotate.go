package imaging

import (
	"image"
	"image/color"
	"math"
)

// Rotate rotates img counter-clockwise by angle degrees, filling uncovered
// pixels with bgColor.
func Rotate(img image.Image, angle float64, bgColor color.Color) *image.NRGBA {
	if img == nil {
		return &image.NRGBA{}
	}
	angle -= math.Floor(angle/360) * 360

	switch angle {
	case 0:
		return Clone(img)
	case 90:
		return rotate90(img)
	case 180:
		return rotate180(img)
	case 270:
		return rotate270(img)
	}

	src := toNRGBA(img)
	srcW := src.Bounds().Max.X
	srcH := src.Bounds().Max.Y
	dstW, dstH := rotatedSize(srcW, srcH, angle)
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	if dstW <= 0 || dstH <= 0 {
		return dst
	}

	srcXOff := float64(srcW)/2 - 0.5
	srcYOff := float64(srcH)/2 - 0.5
	dstXOff := float64(dstW)/2 - 0.5
	dstYOff := float64(dstH)/2 - 0.5

	if bgColor == nil {
		bgColor = color.Transparent
	}
	bg := color.NRGBAModel.Convert(bgColor).(color.NRGBA)
	sin, cos := math.Sincos(math.Pi * angle / 180)

	parallel(0, dstH, func(ys <-chan int) {
		for dstY := range ys {
			for dstX := 0; dstX < dstW; dstX++ {
				xf, yf := rotatePoint(float64(dstX)-dstXOff, float64(dstY)-dstYOff, sin, cos)
				xf, yf = xf+srcXOff, yf+srcYOff
				interpolatePoint(dst, dstX, dstY, src, xf, yf, bg)
			}
		}
	})
	return dst
}

func rotate90(img image.Image) *image.NRGBA {
	src := newScanner(img)
	dstW, dstH := src.h, src.w
	rowSize := dstW * 4
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	parallel(0, dstH, func(ys <-chan int) {
		line := make([]byte, rowSize)
		for dstY := range ys {
			srcX := dstH - dstY - 1
			src.scan(srcX, 0, srcX+1, src.h, line)
			copy(dst.Pix[dstY*dst.Stride:dstY*dst.Stride+rowSize], line)
		}
	})
	return dst
}

func rotate180(img image.Image) *image.NRGBA {
	src := newScanner(img)
	dst := image.NewNRGBA(image.Rect(0, 0, src.w, src.h))
	rowSize := src.w * 4
	parallel(0, src.h, func(ys <-chan int) {
		line := make([]byte, rowSize)
		for dstY := range ys {
			srcY := src.h - dstY - 1
			src.scan(0, srcY, src.w, srcY+1, line)
			reversePixels(line)
			copy(dst.Pix[dstY*dst.Stride:dstY*dst.Stride+rowSize], line)
		}
	})
	return dst
}

func rotate270(img image.Image) *image.NRGBA {
	src := newScanner(img)
	dstW, dstH := src.h, src.w
	rowSize := dstW * 4
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	parallel(0, dstH, func(ys <-chan int) {
		line := make([]byte, rowSize)
		for dstY := range ys {
			srcX := dstY
			src.scan(srcX, 0, srcX+1, src.h, line)
			reversePixels(line)
			copy(dst.Pix[dstY*dst.Stride:dstY*dst.Stride+rowSize], line)
		}
	})
	return dst
}

func rotatePoint(x, y, sin, cos float64) (float64, float64) {
	return x*cos - y*sin, x*sin + y*cos
}

func rotatedSize(w, h int, angle float64) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	sin, cos := math.Sincos(math.Pi * angle / 180)
	x1, y1 := rotatePoint(float64(w-1), 0, sin, cos)
	x2, y2 := rotatePoint(float64(w-1), float64(h-1), sin, cos)
	x3, y3 := rotatePoint(0, float64(h-1), sin, cos)

	minX := math.Min(x1, math.Min(x2, math.Min(x3, 0)))
	maxX := math.Max(x1, math.Max(x2, math.Max(x3, 0)))
	minY := math.Min(y1, math.Min(y2, math.Min(y3, 0)))
	maxY := math.Max(y1, math.Max(y2, math.Max(y3, 0)))

	newW := maxX - minX + 1
	if newW-math.Floor(newW) > 0.1 {
		newW++
	}
	newH := maxY - minY + 1
	if newH-math.Floor(newH) > 0.1 {
		newH++
	}
	return int(newW), int(newH)
}

func interpolatePoint(dst *image.NRGBA, dstX, dstY int, src *image.NRGBA, xf, yf float64, bg color.NRGBA) {
	j := dstY*dst.Stride + dstX*4
	d := dst.Pix[j : j+4 : j+4]

	x0 := int(math.Floor(xf))
	y0 := int(math.Floor(yf))
	bounds := src.Bounds()
	if !image.Pt(x0, y0).In(image.Rect(bounds.Min.X-1, bounds.Min.Y-1, bounds.Max.X, bounds.Max.Y)) {
		d[0], d[1], d[2], d[3] = bg.R, bg.G, bg.B, bg.A
		return
	}

	xq := xf - float64(x0)
	yq := yf - float64(y0)
	points := [4]image.Point{
		{x0, y0},
		{x0 + 1, y0},
		{x0, y0 + 1},
		{x0 + 1, y0 + 1},
	}
	weights := [4]float64{
		(1 - xq) * (1 - yq),
		xq * (1 - yq),
		(1 - xq) * yq,
		xq * yq,
	}

	var r, g, b, a float64
	for i := 0; i < 4; i++ {
		p := points[i]
		w := weights[i]
		if p.In(bounds) {
			i := p.Y*src.Stride + p.X*4
			s := src.Pix[i : i+4 : i+4]
			wa := float64(s[3]) * w
			r += float64(s[0]) * wa
			g += float64(s[1]) * wa
			b += float64(s[2]) * wa
			a += wa
		} else {
			wa := float64(bg.A) * w
			r += float64(bg.R) * wa
			g += float64(bg.G) * wa
			b += float64(bg.B) * wa
			a += wa
		}
	}
	if a != 0 {
		aInv := 1 / a
		d[0] = clamp(r * aInv)
		d[1] = clamp(g * aInv)
		d[2] = clamp(b * aInv)
		d[3] = clamp(a)
	}
}
