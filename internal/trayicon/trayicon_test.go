package trayicon

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"sync/atomic"
	"testing"
	"time"
)

func decode(t *testing.T, b []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func alpha(img image.Image, xPt, yPt float64) uint32 {
	_, _, _, a := img.At(int(xPt*scale), int(yPt*scale)).RGBA()
	return a >> 8
}

func TestFrameShape(t *testing.T) {
	img := decode(t, Frame(0))
	if b := img.Bounds(); b.Dx() != 44 || b.Dy() != 44 {
		t.Fatalf("size = %v, want 44×44 (22pt at 2×)", b)
	}
	solid := map[string][2]float64{
		"above the eyes": {11, 5},
		"between eyes":   {11, eyeY},
		"below the eyes": {11, 16},
	}
	for name, p := range solid {
		if a := alpha(img, p[0], p[1]); a != 255 {
			t.Errorf("%s should be solid, alpha = %d", name, a)
		}
	}
	clear := map[string][2]float64{
		"left eye":  {eyeLeftX, eyeY},
		"right eye": {eyeRightX, eyeY},
		"outside":   {1, 11},
	}
	for name, p := range clear {
		if a := alpha(img, p[0], p[1]); a != 0 {
			t.Errorf("%s should be clear, alpha = %d", name, a)
		}
	}
}

func TestFrameMovesTheEyes(t *testing.T) {
	left := decode(t, Frame(-1))
	right := decode(t, Frame(1))
	// Looking left, the eye's hole moves left and covers the right edge of where it rests.
	if alpha(left, eyeLeftX-travel, eyeY) != 0 || alpha(left, eyeLeftX+eyeR*0.9, eyeY) != 255 {
		t.Error("eyes don't look left")
	}
	if alpha(right, eyeRightX+travel, eyeY) != 0 || alpha(right, eyeRightX-eyeR*0.9, eyeY) != 255 {
		t.Error("eyes don't look right")
	}
	// The eyes stay inside the face at full travel.
	if eyeLeftX-travel-eyeR <= bodyX0+0.5 || eyeRightX+travel+eyeR >= bodyX1-0.5 {
		t.Error("eyes reach the edge at full travel")
	}
}

func TestAnimate(t *testing.T) {
	tick := make(chan time.Time)
	frames := make(chan []byte, 100)
	var busy atomic.Bool
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		Animate(ctx, tick, busy.Load, func(b []byte) { frames <- b })
		close(done)
	}()

	tick <- time.Time{} // idle and already at rest: nothing to draw
	select {
	case <-frames:
		t.Fatal("drew while idle")
	case <-time.After(20 * time.Millisecond):
	}

	busy.Store(true)
	seen := map[string]bool{}
	for range len(look) {
		tick <- time.Time{}
		seen[string(<-frames)] = true
	}
	if len(seen) < 3 {
		t.Errorf("only %d distinct frames while busy", len(seen))
	}

	busy.Store(false)
	tick <- time.Time{}
	if got := <-frames; !bytes.Equal(got, Frame(0)) {
		t.Error("going idle should return to the resting frame")
	}
	cancel()
	<-done
}
