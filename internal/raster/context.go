// Package raster provides the small 2D drawing surface FileForge needs for
// watermarks and image annotations: solid-colour text via golang.org/x/image/font,
// image compositing, rectangle fills and round-capped strokes. It replaces the
// unmaintained github.com/fogleman/gg dependency without pulling freetype.
package raster

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Context renders onto an RGBA image using a solid fill/stroke colour, a font
// face and a line width.
type Context struct {
	width, height int
	im            *image.RGBA

	color       color.Color
	fillColor   color.Color
	strokeColor color.Color
	lineWidth   float64

	fontFace   font.Face
	fontHeight float64

	path path
}

// NewContext creates a transparent width x height RGBA canvas.
func NewContext(width, height int) *Context {
	return NewContextForRGBA(image.NewRGBA(image.Rect(0, 0, width, height)))
}

// NewContextForImage copies src into an RGBA canvas and prepares a context.
func NewContextForImage(src image.Image) *Context {
	bounds := src.Bounds()
	dst := image.NewRGBA(bounds)
	draw.Draw(dst, bounds, src, bounds.Min, draw.Src)
	return NewContextForRGBA(dst)
}

// NewContextForRGBA draws directly onto im without copying it.
func NewContextForRGBA(im *image.RGBA) *Context {
	size := im.Bounds().Size()
	return &Context{
		width:       size.X,
		height:      size.Y,
		im:          im,
		color:       color.Transparent,
		fillColor:   color.White,
		strokeColor: color.Black,
		lineWidth:   1,
	}
}

// Image returns the rendered RGBA image.
func (c *Context) Image() image.Image { return c.im }

// Width returns the canvas width in pixels.
func (c *Context) Width() int { return c.width }

// Height returns the canvas height in pixels.
func (c *Context) Height() int { return c.height }

// EncodePNG writes the canvas as a PNG.
func (c *Context) EncodePNG(w io.Writer) error { return png.Encode(w, c.im) }

func (c *Context) setFillAndStrokeColor(value color.Color) {
	c.color = value
	c.fillColor = value
	c.strokeColor = value
}

// SetColor sets the current colour for text, fills and strokes.
func (c *Context) SetColor(value color.Color) {
	c.setFillAndStrokeColor(value)
}

// SetRGBA255 sets the current colour from 0..255 channel values.
func (c *Context) SetRGBA255(r, g, b, a int) {
	c.setFillAndStrokeColor(color.NRGBA{uint8(r), uint8(g), uint8(b), uint8(a)})
}

// SetRGB sets the current colour from 0..1 channel values with full alpha.
func (c *Context) SetRGB(r, g, b float64) {
	c.SetRGBA255(int(r*255), int(g*255), int(b*255), 255)
}

// SetLineWidth sets the stroke width in pixels.
func (c *Context) SetLineWidth(width float64) { c.lineWidth = width }

// Clear replaces the whole canvas with the current colour.
func (c *Context) Clear() {
	draw.Draw(c.im, c.im.Bounds(), image.NewUniform(c.color), image.Point{}, draw.Src)
}

// SetFontFace sets the face used by DrawString and MeasureString.
func (c *Context) SetFontFace(face font.Face) {
	c.fontFace = face
	if face != nil {
		c.fontHeight = float64(face.Metrics().Height) / 64
	}
}

// MeasureString returns the rendered width and height of s.
func (c *Context) MeasureString(s string) (float64, float64) {
	if c.fontFace == nil {
		return 0, c.fontHeight
	}
	drawer := &font.Drawer{Face: c.fontFace}
	advance := drawer.MeasureString(s)
	return float64(advance >> 6), c.fontHeight
}

func (c *Context) drawString(s string, x, y float64) {
	if c.fontFace == nil || s == "" {
		return
	}
	drawer := &font.Drawer{
		Dst:  c.im,
		Src:  image.NewUniform(c.color),
		Face: c.fontFace,
		Dot: fixed.Point26_6{
			X: fixed.Int26_6(x * 64),
			Y: fixed.Int26_6(y * 64),
		},
	}
	drawer.DrawString(s)
}

// DrawString draws s with its baseline at (x, y).
func (c *Context) DrawString(s string, x, y float64) {
	c.DrawStringAnchored(s, x, y, 0, 0)
}

// DrawStringAnchored draws s anchored at (x, y) by the 0..1 factors ax/ay.
func (c *Context) DrawStringAnchored(s string, x, y, ax, ay float64) {
	w, h := c.MeasureString(s)
	x -= ax * w
	y += ay * h
	c.drawString(s, x, y)
}

// DrawImage draws im with its top-left corner at (x, y).
func (c *Context) DrawImage(im image.Image, x, y int) {
	c.DrawImageAnchored(im, x, y, 0, 0)
}

// DrawImageAnchored draws im so its ax/ay anchor lands at (x, y).
func (c *Context) DrawImageAnchored(im image.Image, x, y int, ax, ay float64) {
	if im == nil {
		return
	}
	size := im.Bounds().Size()
	x -= int(ax * float64(size.X))
	y -= int(ay * float64(size.Y))
	draw.Draw(c.im, image.Rect(x, y, x+size.X, y+size.Y), im, im.Bounds().Min, draw.Over)
}
