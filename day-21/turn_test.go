package main

import (
	"math"
	"testing"
)

// The wheel used to crash after a few spins: the angle grew, the sector went negative.
func TestWheelAfterManyTurns(t *testing.T) {
	for _, rot := range []float64{0, 1, 2 * math.Pi, 40, 1e3, -1e3, 123456.7} {
		for y := -30.0; y <= 30; y++ {
			for x := -30.0; x <= 30; x++ {
				wheelPixel(x, y, 30, rot, rgb{})
			}
		}
		if a := turn(-math.Pi/2 - rot); a < 0 || a >= 2*math.Pi {
			t.Errorf("turn(%v) = %v", rot, a)
		}
	}
}
