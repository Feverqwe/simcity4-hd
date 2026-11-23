package texture

import (
	"image"
	"image/color"
	"testing"
)

func TestHalfLanczosRGBARejectsHiddenEdgeColor(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 8, 32))
	for y := range source.Rect.Dy() {
		for x := range source.Rect.Dx() {
			pixel := color.NRGBA{R: 210, A: 255}
			if x < 3 {
				pixel = color.NRGBA{B: 255}
			}
			source.SetNRGBA(x, y, pixel)
		}
	}
	straight := HalfLanczosRGB(source)
	RestoreLanczosAlpha(source, straight)
	if edge := straight.NRGBAAt(1, 10); edge.B == 0 || edge.A == 0 || edge.A == 255 {
		t.Fatalf("fixture needs a partially visible edge with blue bleed, got %v", edge)
	}
	weighted := HalfLanczosRGBA(source)
	for y := range weighted.Rect.Dy() {
		for x := range weighted.Rect.Dx() {
			if got, want := weighted.NRGBAAt(x, y).A, straight.NRGBAAt(x, y).A; got != want {
				t.Fatalf("alpha at %d,%d = %d, want %d", x, y, got, want)
			}
		}
	}
	if edge := weighted.NRGBAAt(1, 10); edge.B != 0 || edge.R != 210 {
		t.Fatalf("visible edge inherited hidden RGB: %v", edge)
	}
}
