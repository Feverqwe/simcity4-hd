package texture

import (
	"image"
	"slices"
)

const edgePaddingRadius = 4

var edgePaddingOffsets = func() []image.Point {
	var offsets []image.Point
	for x := -edgePaddingRadius; x <= edgePaddingRadius; x++ {
		for y := -edgePaddingRadius; y <= edgePaddingRadius; y++ {
			if distance := x*x + y*y; distance > 0 && distance <= edgePaddingRadius*edgePaddingRadius {
				offsets = append(offsets, image.Pt(x, y))
			}
		}
	}
	slices.SortStableFunc(offsets, func(a, b image.Point) int {
		return a.X*a.X + a.Y*a.Y - b.X*b.X - b.Y*b.Y
	})
	return offsets
}()

// PadTransparentEdges copies the nearest visible RGB into a four-pixel band
// without changing alpha. A subimage limits both sampling and writing.
func PadTransparentEdges(art *image.NRGBA) bool {
	if !hasVisiblePixel(art) {
		return false
	}
	return padTransparentEdges(art, func(x, y int) byte { return art.Pix[art.PixOffset(x, y)+3] })
}

func padTransparentEdges(art *image.NRGBA, alphaAt func(int, int) byte) (changed bool) {
	bounds := art.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			dst := art.PixOffset(x, y)
			if alphaAt(x, y) != 0 {
				continue
			}
			for _, offset := range edgePaddingOffsets {
				neighbor := image.Pt(x, y).Add(offset)
				if !neighbor.In(bounds) {
					continue
				}
				src := art.PixOffset(neighbor.X, neighbor.Y)
				if alphaAt(neighbor.X, neighbor.Y) == 0 {
					continue
				}
				if [3]byte(art.Pix[dst:]) != [3]byte(art.Pix[src:]) {
					copy(art.Pix[dst:dst+3], art.Pix[src:src+3])
					changed = true
				}
				break
			}
		}
	}
	return changed
}

func hasVisiblePixel(art *image.NRGBA) bool {
	for y := range art.Rect.Dy() {
		row := art.Pix[y*art.Stride:][:4*art.Rect.Dx()]
		for alpha := 3; alpha < len(row); alpha += 4 {
			if row[alpha] != 0 {
				return true
			}
		}
	}
	return false
}
