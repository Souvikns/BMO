// Package trayicon draws BMO's menu bar icon, a solid portrait rounded
// rectangle with two eyes cut out of it, and animates the eyes looking left
// and right while BMO is busy. It's a template image: macOS tints it for light and dark
// menu bars using only the alpha channel.
package trayicon

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"time"
)

// Geometry in points on a 22pt square: the menu bar's height, which Wails
// scales tray images to. Drawn at 2× for Retina.
const (
	canvas = 22.0
	scale  = 2.0

	bodyX0, bodyX1 = 3.7, 18.3 // 14.6pt wide
	bodyY0, bodyY1 = 2.5, 19.5 // 17pt tall: a portrait face
	bodyR          = 3.4       // corner radius

	eyeLeftX, eyeRightX = 8.0, 14.0
	eyeY                = 10.0
	eyeR                = 1.7
	travel              = 1.3 // how far the eyes move left or right

	supersample = 4 // per pixel and axis, for smooth edges
)

// look is one left-right glance, as offsets from -1 (left) to 1 (right).
var look = func() []float64 {
	const steps = 16
	out := make([]float64, steps)
	for i := range out {
		out[i] = math.Sin(2 * math.Pi * float64(i) / steps)
	}
	return out
}()

// Frame renders the icon as a PNG with the eyes at offset, from -1 (looking
// left) to 1 (looking right); 0 is the resting frame.
func Frame(offset float64) []byte {
	px := int(canvas * scale)
	img := image.NewNRGBA(image.Rect(0, 0, px, px))
	dx := offset * travel
	for y := range px {
		for x := range px {
			covered := 0
			for sy := range supersample {
				for sx := range supersample {
					fx := (float64(x) + (float64(sx)+0.5)/supersample) / scale
					fy := (float64(y) + (float64(sy)+0.5)/supersample) / scale
					if inBody(fx, fy) && !inEye(fx, fy, eyeLeftX+dx) && !inEye(fx, fy, eyeRightX+dx) {
						covered++
					}
				}
			}
			a := uint8(covered * 255 / (supersample * supersample))
			img.SetNRGBA(x, y, color.NRGBA{A: a})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img) // encoding an in-memory image to a buffer can't fail
	return b.Bytes()
}

// inBody reports whether a point is inside the face's rounded rectangle.
func inBody(x, y float64) bool {
	if x < bodyX0 || x > bodyX1 || y < bodyY0 || y > bodyY1 {
		return false
	}
	// Distance from the nearest corner circle's centre, inside the corner zones.
	cx := math.Max(bodyX0+bodyR-x, math.Max(0, x-(bodyX1-bodyR)))
	cy := math.Max(bodyY0+bodyR-y, math.Max(0, y-(bodyY1-bodyR)))
	return cx*cx+cy*cy <= bodyR*bodyR
}

func inEye(x, y, cx float64) bool {
	dx, dy := x-cx, y-eyeY
	return dx*dx+dy*dy <= eyeR*eyeR
}

// Animate draws the next glance frame on every tick while busy reports true,
// and returns to the resting frame once it's false. set receives each PNG.
// The icon is assumed to start at rest.
func Animate(ctx context.Context, tick <-chan time.Time, busy func() bool, set func([]byte)) {
	frames := make([][]byte, len(look))
	for i, o := range look {
		frames[i] = Frame(o)
	}
	i, resting := 0, true
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
		switch {
		case busy():
			i = (i + 1) % len(frames)
			set(frames[i])
			resting = false
		case !resting:
			i = 0
			set(frames[0])
			resting = true
		}
	}
}
