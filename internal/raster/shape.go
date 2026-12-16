package raster

import (
	"image"
	"image/draw"
	"math"

	xvector "golang.org/x/image/vector"
)

type point struct {
	x, y float64
}

type subpath struct {
	points []point
	closed bool
}

type path struct {
	subpaths   []subpath
	currentSub int
}

func (p *path) clear() {
	p.subpaths = nil
	p.currentSub = -1
}

func (p *path) newSubPath() {
	p.currentSub = -1
}

func (p *path) moveTo(x, y float64) {
	p.subpaths = append(p.subpaths, subpath{points: []point{{x: x, y: y}}})
	p.currentSub = len(p.subpaths) - 1
}

func (p *path) lineTo(x, y float64) {
	if p.currentSub < 0 || p.currentSub >= len(p.subpaths) {
		p.moveTo(x, y)
		return
	}
	p.subpaths[p.currentSub].points = append(p.subpaths[p.currentSub].points, point{x: x, y: y})
}

func (p *path) closePath() {
	if p.currentSub >= 0 && p.currentSub < len(p.subpaths) {
		p.subpaths[p.currentSub].closed = true
	}
}

// MoveTo starts a new subpath at (x, y).
func (c *Context) MoveTo(x, y float64) { c.path.moveTo(x, y) }

// LineTo adds a line segment from the current point to (x, y).
func (c *Context) LineTo(x, y float64) { c.path.lineTo(x, y) }

// ClosePath closes the current subpath.
func (c *Context) ClosePath() { c.path.closePath() }

// NewSubPath ends the current subpath so the next line starts a new one.
func (c *Context) NewSubPath() { c.path.newSubPath() }

// ClearPath discards the current path.
func (c *Context) ClearPath() { c.path.clear() }

// DrawLine sets the path to a single line segment.
func (c *Context) DrawLine(x1, y1, x2, y2 float64) {
	c.path.newSubPath()
	c.path.moveTo(x1, y1)
	c.path.lineTo(x2, y2)
}

// DrawRectangle sets the path to a closed axis-aligned rectangle.
func (c *Context) DrawRectangle(x, y, w, h float64) {
	c.path.newSubPath()
	c.path.moveTo(x, y)
	c.path.lineTo(x+w, y)
	c.path.lineTo(x+w, y+h)
	c.path.lineTo(x, y+h)
	c.path.closePath()
}

type segment struct {
	x1, y1, x2, y2 float64
}

func (c *Context) segments() []segment {
	var segments []segment
	for _, sub := range c.path.subpaths {
		points := sub.points
		if len(points) < 2 {
			continue
		}
		for i := 1; i < len(points); i++ {
			segments = append(segments, segment{
				x1: points[i-1].x, y1: points[i-1].y,
				x2: points[i].x, y2: points[i].y,
			})
		}
		if sub.closed {
			first, last := points[0], points[len(points)-1]
			segments = append(segments, segment{x1: last.x, y1: last.y, x2: first.x, y2: first.y})
		}
	}
	return segments
}

// Fill fills every closed subpath with the current fill colour and clears the
// path. Open subpaths are implicitly closed, matching gg.
func (c *Context) Fill() {
	fillPath := c.path
	c.path.clear()
	if len(fillPath.subpaths) == 0 {
		return
	}
	z := xvector.NewRasterizer(c.width, c.height)
	hasPath := false
	for _, sub := range fillPath.subpaths {
		if len(sub.points) < 2 {
			continue
		}
		first := sub.points[0]
		z.MoveTo(float32(first.x), float32(first.y))
		for _, p := range sub.points[1:] {
			z.LineTo(float32(p.x), float32(p.y))
		}
		z.ClosePath()
		hasPath = true
	}
	if !hasPath {
		return
	}
	z.Draw(c.im, c.im.Bounds(), image.NewUniform(c.fillColor), image.Point{})
}

// Stroke strokes every subpath with round caps and round joins, using the
// current stroke colour and line width, then clears the path.
func (c *Context) Stroke() {
	segments := c.segments()
	c.path.clear()
	if len(segments) == 0 || c.lineWidth <= 0 {
		return
	}
	radius := c.lineWidth / 2
	padding := radius + 1

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, s := range segments {
		minX = math.Min(minX, math.Min(s.x1, s.x2))
		minY = math.Min(minY, math.Min(s.y1, s.y2))
		maxX = math.Max(maxX, math.Max(s.x1, s.x2))
		maxY = math.Max(maxY, math.Max(s.y1, s.y2))
	}
	bounds := image.Rect(
		int(math.Floor(minX-padding)),
		int(math.Floor(minY-padding)),
		int(math.Ceil(maxX+padding)),
		int(math.Ceil(maxY+padding)),
	).Intersect(c.im.Bounds())
	if bounds.Empty() {
		return
	}

	mask := image.NewAlpha(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		cy := float64(y) + 0.5
		row := (y - bounds.Min.Y) * mask.Stride
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			cx := float64(x) + 0.5
			dist := distanceToSegments(cx, cy, segments)
			coverage := radius + 0.5 - dist
			if coverage <= 0 {
				continue
			}
			if coverage > 1 {
				coverage = 1
			}
			mask.Pix[row+x-bounds.Min.X] = uint8(math.Round(coverage * 255))
		}
	}
	draw.DrawMask(c.im, bounds, image.NewUniform(c.strokeColor), image.Point{}, mask, image.Point{}, draw.Over)
}

func distanceToSegments(px, py float64, segments []segment) float64 {
	best := math.Inf(1)
	for _, s := range segments {
		dx := s.x2 - s.x1
		dy := s.y2 - s.y1
		lengthSquared := dx*dx + dy*dy
		var t float64
		if lengthSquared > 0 {
			t = ((px-s.x1)*dx + (py-s.y1)*dy) / lengthSquared
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		qx := s.x1 + t*dx
		qy := s.y1 + t*dy
		dist := math.Hypot(px-qx, py-qy)
		if dist < best {
			best = dist
		}
	}
	return best
}
