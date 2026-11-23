package main

import (
	"image"
	"image/png"
	"os"
	"strconv"
	"testing"
)

// SHOT=/tmp/fw.png go test -run TestRender .
func TestRender(t *testing.T) {
	w := NewWorld(100, 62, 42) // a 100×32 terminal
	w.Finale()
	w.Text("Joyeux Noël")
	frames := 150 // 2.5 s at 60 fps
	if f, err := strconv.Atoi(os.Getenv("FRAMES")); err == nil {
		frames = f
	}
	for i := 0; i < frames; i++ {
		w.Step(1.0 / 60)
		w.Render(1.0 / 60)
	}
	if len(w.ps) == 0 {
		t.Fatal("no particles")
	}
	if out := os.Getenv("SHOT"); out != "" {
		img := &image.RGBA{Pix: w.Pix, Stride: w.W * 4, Rect: image.Rect(0, 0, w.W, w.H)}
		f, _ := os.Create(out)
		defer f.Close()
		png.Encode(f, img)
	}
}
