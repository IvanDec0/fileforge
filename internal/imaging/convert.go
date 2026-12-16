// Package imaging provides the image operations FileForge needs: clone, crop,
// resample, rotate and Gaussian blur. It replaces the unmaintained
// github.com/disintegration/imaging dependency with local code that matches its
// NRGBA/premultiplied-alpha pixel semantics.
package imaging

import (
	"image"
	"image/color"
	"runtime"
	"sync"
)

// Clone returns an NRGBA copy of img with its origin normalized to (0, 0).
func Clone(img image.Image) *image.NRGBA {
	if img == nil {
		return &image.NRGBA{}
	}
	src := newScanner(img)
	dst := image.NewNRGBA(image.Rect(0, 0, src.w, src.h))
	if src.w <= 0 || src.h <= 0 {
		return dst
	}
	rowSize := src.w * 4
	parallel(0, src.h, func(ys <-chan int) {
		for y := range ys {
			offset := y * dst.Stride
			src.scan(0, y, src.w, y+1, dst.Pix[offset:offset+rowSize])
		}
	})
	return dst
}

// Crop cuts out rect from img, intersecting it with the image bounds. The
// result origin is normalized to (0, 0).
func Crop(img image.Image, rect image.Rectangle) *image.NRGBA {
	if img == nil {
		return &image.NRGBA{}
	}
	r := rect.Intersect(img.Bounds()).Sub(img.Bounds().Min)
	if r.Empty() {
		return &image.NRGBA{}
	}
	src := newScanner(img)
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	rowSize := r.Dx() * 4
	parallel(r.Min.Y, r.Max.Y, func(ys <-chan int) {
		for y := range ys {
			offset := (y - r.Min.Y) * dst.Stride
			src.scan(r.Min.X, y, r.Max.X, y+1, dst.Pix[offset:offset+rowSize])
		}
	})
	return dst
}

// toNRGBA returns an NRGBA view of img without copying when img already is an
// *image.NRGBA with its pixel origin matching its bounds.
func toNRGBA(img image.Image) *image.NRGBA {
	if nrgba, ok := img.(*image.NRGBA); ok {
		return &image.NRGBA{
			Pix:    nrgba.Pix,
			Stride: nrgba.Stride,
			Rect:   nrgba.Rect.Sub(nrgba.Rect.Min),
		}
	}
	return Clone(img)
}

type scanner struct {
	image   image.Image
	w, h    int
	palette []color.NRGBA
}

func newScanner(img image.Image) *scanner {
	bounds := img.Bounds()
	s := &scanner{
		image: img,
		w:     bounds.Dx(),
		h:     bounds.Dy(),
	}
	if paletted, ok := img.(*image.Paletted); ok {
		s.palette = make([]color.NRGBA, len(paletted.Palette))
		for i, entry := range paletted.Palette {
			s.palette[i] = color.NRGBAModel.Convert(entry).(color.NRGBA)
		}
	}
	return s
}

// scan converts the relative rectangle (x1, y1)-(x2, y2) of the source image
// into tightly packed NRGBA bytes in dst.
func (s *scanner) scan(x1, y1, x2, y2 int, dst []byte) {
	switch img := s.image.(type) {
	case *image.NRGBA:
		size := (x2 - x1) * 4
		j := 0
		i := y1*img.Stride + x1*4
		for y := y1; y < y2; y++ {
			copy(dst[j:j+size], img.Pix[i:i+size])
			j += size
			i += img.Stride
		}

	case *image.NRGBA64:
		j := 0
		for y := y1; y < y2; y++ {
			i := y*img.Stride + x1*8
			for x := x1; x < x2; x++ {
				s := img.Pix[i : i+8 : i+8]
				d := dst[j : j+4 : j+4]
				d[0] = s[0]
				d[1] = s[2]
				d[2] = s[4]
				d[3] = s[6]
				j += 4
				i += 8
			}
		}

	case *image.RGBA:
		j := 0
		for y := y1; y < y2; y++ {
			i := y*img.Stride + x1*4
			for x := x1; x < x2; x++ {
				d := dst[j : j+4 : j+4]
				a := img.Pix[i+3]
				switch a {
				case 0:
					d[0], d[1], d[2], d[3] = 0, 0, 0, 0
				case 0xff:
					s := img.Pix[i : i+4 : i+4]
					d[0], d[1], d[2], d[3] = s[0], s[1], s[2], a
				default:
					s := img.Pix[i : i+4 : i+4]
					r16 := uint16(s[0])
					g16 := uint16(s[1])
					b16 := uint16(s[2])
					a16 := uint16(a)
					d[0] = uint8(r16 * 0xff / a16)
					d[1] = uint8(g16 * 0xff / a16)
					d[2] = uint8(b16 * 0xff / a16)
					d[3] = a
				}
				j += 4
				i += 4
			}
		}

	case *image.RGBA64:
		j := 0
		for y := y1; y < y2; y++ {
			i := y*img.Stride + x1*8
			for x := x1; x < x2; x++ {
				s := img.Pix[i : i+8 : i+8]
				d := dst[j : j+4 : j+4]
				a := s[6]
				switch a {
				case 0:
					d[0], d[1], d[2] = 0, 0, 0
				case 0xff:
					d[0], d[1], d[2] = s[0], s[2], s[4]
				default:
					r32 := uint32(s[0])<<8 | uint32(s[1])
					g32 := uint32(s[2])<<8 | uint32(s[3])
					b32 := uint32(s[4])<<8 | uint32(s[5])
					a32 := uint32(s[6])<<8 | uint32(s[7])
					d[0] = uint8((r32 * 0xffff / a32) >> 8)
					d[1] = uint8((g32 * 0xffff / a32) >> 8)
					d[2] = uint8((b32 * 0xffff / a32) >> 8)
				}
				d[3] = a
				j += 4
				i += 8
			}
		}

	case *image.Gray:
		j := 0
		for y := y1; y < y2; y++ {
			i := y*img.Stride + x1
			for x := x1; x < x2; x++ {
				c := img.Pix[i]
				d := dst[j : j+4 : j+4]
				d[0], d[1], d[2], d[3] = c, c, c, 0xff
				j += 4
				i++
			}
		}

	case *image.Gray16:
		j := 0
		for y := y1; y < y2; y++ {
			i := y*img.Stride + x1*2
			for x := x1; x < x2; x++ {
				c := img.Pix[i]
				d := dst[j : j+4 : j+4]
				d[0], d[1], d[2], d[3] = c, c, c, 0xff
				j += 4
				i += 2
			}
		}

	case *image.YCbCr:
		j := 0
		min := img.Rect.Min
		for y := y1; y < y2; y++ {
			for x := x1; x < x2; x++ {
				c := img.YCbCrAt(min.X+x, min.Y+y)
				r, g, b := color.YCbCrToRGB(c.Y, c.Cb, c.Cr)
				d := dst[j : j+4 : j+4]
				d[0], d[1], d[2], d[3] = r, g, b, 0xff
				j += 4
			}
		}

	case *image.Paletted:
		j := 0
		for y := y1; y < y2; y++ {
			i := y*img.Stride + x1
			for x := x1; x < x2; x++ {
				var c color.NRGBA
				index := int(img.Pix[i])
				if index < len(s.palette) {
					c = s.palette[index]
				}
				d := dst[j : j+4 : j+4]
				d[0], d[1], d[2], d[3] = c.R, c.G, c.B, c.A
				j += 4
				i++
			}
		}

	default:
		j := 0
		bounds := s.image.Bounds()
		for y := y1; y < y2; y++ {
			for x := x1; x < x2; x++ {
				r16, g16, b16, a16 := s.image.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
				d := dst[j : j+4 : j+4]
				switch a16 {
				case 0xffff:
					d[0] = uint8(r16 >> 8)
					d[1] = uint8(g16 >> 8)
					d[2] = uint8(b16 >> 8)
					d[3] = 0xff
				case 0:
					d[0], d[1], d[2], d[3] = 0, 0, 0, 0
				default:
					d[0] = uint8(((r16 * 0xffff) / a16) >> 8)
					d[1] = uint8(((g16 * 0xffff) / a16) >> 8)
					d[2] = uint8(((b16 * 0xffff) / a16) >> 8)
					d[3] = uint8(a16 >> 8)
				}
				j += 4
			}
		}
	}
}

// parallel processes the range [start, stop) in separate goroutines.
func parallel(start, stop int, fn func(<-chan int)) {
	count := stop - start
	if count < 1 {
		return
	}
	workers := runtime.GOMAXPROCS(0)
	if workers > count {
		workers = count
	}
	jobs := make(chan int, count)
	for i := start; i < stop; i++ {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(jobs)
		}()
	}
	wg.Wait()
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// clamp rounds and clamps x into the 0..255 range.
func clamp(x float64) uint8 {
	v := int64(x + 0.5)
	if v > 255 {
		return 255
	}
	if v > 0 {
		return uint8(v)
	}
	return 0
}

func reversePixels(pix []byte) {
	if len(pix) <= 4 {
		return
	}
	for i, j := 0, len(pix)-4; i < j; i, j = i+4, j-4 {
		a := pix[i : i+4 : i+4]
		b := pix[j : j+4 : j+4]
		a[0], b[0] = b[0], a[0]
		a[1], b[1] = b[1], a[1]
		a[2], b[2] = b[2], a[2]
		a[3], b[3] = b[3], a[3]
	}
}
