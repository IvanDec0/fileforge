package imaging

import (
	"image"
	"math"
)

// ResampleFilter describes a separable resampling kernel. A zero Support
// selects nearest-neighbor sampling.
type ResampleFilter struct {
	Support float64
	Kernel  func(float64) float64
}

// NearestNeighbor is a filter-less nearest-neighbor resize.
var NearestNeighbor ResampleFilter

// Lanczos is the 3-lobe Lanczos resampling filter.
var Lanczos = ResampleFilter{
	Support: 3.0,
	Kernel: func(x float64) float64 {
		x = math.Abs(x)
		if x < 3.0 {
			return sinc(x) * sinc(x/3.0)
		}
		return 0
	},
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

type indexWeight struct {
	index  int
	weight float64
}

func precomputeWeights(dstSize, srcSize int, filter ResampleFilter) [][]indexWeight {
	du := float64(srcSize) / float64(dstSize)
	scale := du
	if scale < 1.0 {
		scale = 1.0
	}
	ru := math.Ceil(scale * filter.Support)

	out := make([][]indexWeight, dstSize)
	for v := 0; v < dstSize; v++ {
		fu := (float64(v)+0.5)*du - 0.5

		begin := int(math.Ceil(fu - ru))
		if begin < 0 {
			begin = 0
		}
		end := int(math.Floor(fu + ru))
		if end > srcSize-1 {
			end = srcSize - 1
		}

		row := make([]indexWeight, 0, end-begin+1)
		var sum float64
		for u := begin; u <= end; u++ {
			w := filter.Kernel((float64(u) - fu) / scale)
			if w != 0 {
				sum += w
				row = append(row, indexWeight{index: u, weight: w})
			}
		}
		if sum != 0 {
			for i := range row {
				row[i].weight /= sum
			}
		}
		out[v] = row
	}
	return out
}

// Resize scales img to width x height using filter. When width or height is 0
// the aspect ratio is preserved (minimum 1 pixel).
func Resize(img image.Image, width, height int, filter ResampleFilter) *image.NRGBA {
	dstW, dstH := width, height
	if img == nil || dstW < 0 || dstH < 0 || (dstW == 0 && dstH == 0) {
		return &image.NRGBA{}
	}

	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return &image.NRGBA{}
	}

	if dstW == 0 {
		dstW = int(math.Max(1.0, math.Floor(float64(dstH)*float64(srcW)/float64(srcH)+0.5)))
	}
	if dstH == 0 {
		dstH = int(math.Max(1.0, math.Floor(float64(dstW)*float64(srcH)/float64(srcW)+0.5)))
	}

	if filter.Support <= 0 {
		return resizeNearest(img, dstW, dstH)
	}
	if srcW != dstW && srcH != dstH {
		return resizeVertical(resizeHorizontal(img, dstW, filter), dstH, filter)
	}
	if srcW != dstW {
		return resizeHorizontal(img, dstW, filter)
	}
	if srcH != dstH {
		return resizeVertical(img, dstH, filter)
	}
	return Clone(img)
}

func resizeHorizontal(img image.Image, width int, filter ResampleFilter) *image.NRGBA {
	src := newScanner(img)
	dst := image.NewNRGBA(image.Rect(0, 0, width, src.h))
	weights := precomputeWeights(width, src.w, filter)
	parallel(0, src.h, func(ys <-chan int) {
		scanLine := make([]byte, src.w*4)
		for y := range ys {
			src.scan(0, y, src.w, y+1, scanLine)
			j0 := y * dst.Stride
			for x := range weights {
				var r, g, b, a float64
				for _, w := range weights[x] {
					i := w.index * 4
					s := scanLine[i : i+4 : i+4]
					aw := float64(s[3]) * w.weight
					r += float64(s[0]) * aw
					g += float64(s[1]) * aw
					b += float64(s[2]) * aw
					a += aw
				}
				if a != 0 {
					aInv := 1 / a
					j := j0 + x*4
					d := dst.Pix[j : j+4 : j+4]
					d[0] = clamp(r * aInv)
					d[1] = clamp(g * aInv)
					d[2] = clamp(b * aInv)
					d[3] = clamp(a)
				}
			}
		}
	})
	return dst
}

func resizeVertical(img image.Image, height int, filter ResampleFilter) *image.NRGBA {
	src := newScanner(img)
	dst := image.NewNRGBA(image.Rect(0, 0, src.w, height))
	weights := precomputeWeights(height, src.h, filter)
	parallel(0, src.w, func(xs <-chan int) {
		scanLine := make([]byte, src.h*4)
		for x := range xs {
			src.scan(x, 0, x+1, src.h, scanLine)
			for y := range weights {
				var r, g, b, a float64
				for _, w := range weights[y] {
					i := w.index * 4
					s := scanLine[i : i+4 : i+4]
					aw := float64(s[3]) * w.weight
					r += float64(s[0]) * aw
					g += float64(s[1]) * aw
					b += float64(s[2]) * aw
					a += aw
				}
				if a != 0 {
					aInv := 1 / a
					j := y*dst.Stride + x*4
					d := dst.Pix[j : j+4 : j+4]
					d[0] = clamp(r * aInv)
					d[1] = clamp(g * aInv)
					d[2] = clamp(b * aInv)
					d[3] = clamp(a)
				}
			}
		}
	})
	return dst
}

func resizeNearest(img image.Image, width, height int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	src := toNRGBA(img)
	dx := float64(src.Bounds().Dx()) / float64(width)
	dy := float64(src.Bounds().Dy()) / float64(height)

	parallel(0, height, func(ys <-chan int) {
		for y := range ys {
			srcY := int((float64(y) + 0.5) * dy)
			srcOff0 := srcY * src.Stride
			dstOff := y * dst.Stride
			for x := 0; x < width; x++ {
				srcX := int((float64(x) + 0.5) * dx)
				srcOff := srcOff0 + srcX*4
				copy(dst.Pix[dstOff:dstOff+4], src.Pix[srcOff:srcOff+4])
				dstOff += 4
			}
		}
	})
	return dst
}
