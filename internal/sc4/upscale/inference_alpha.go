package upscale

import (
	"image"
	"image/color"
)

// An opaque grayscale input sends coverage through the model's RGB path.
func alphaModelInput(source *image.NRGBA) *image.NRGBA {
	mask := image.NewNRGBA(source.Bounds())
	for y := range source.Rect.Dy() {
		for x := range source.Rect.Dx() {
			alpha := source.NRGBAAt(x, y).A
			mask.SetNRGBA(x, y, color.NRGBA{R: alpha, G: alpha, B: alpha, A: 255})
		}
	}
	return mask
}

func applyModelAlpha(art, source, coverage *image.NRGBA, scale int) {
	var bounds image.Rectangle
	for y := range source.Rect.Dy() {
		for x := range source.Rect.Dx() {
			if source.NRGBAAt(x, y).A != 0 {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	// Match the Sims 3 artwork pass: honor the original bounds and limit
	// the model to the stock coverage range in each 3×3 neighborhood.
	for y := range source.Rect.Dy() {
		for x := range source.Rect.Dx() {
			var low, high byte
			if image.Pt(x, y).In(bounds) {
				low = 255
				for sy := max(0, y-1); sy < min(source.Rect.Dy(), y+2); sy++ {
					for sx := max(0, x-1); sx < min(source.Rect.Dx(), x+2); sx++ {
						alpha := source.NRGBAAt(sx, sy).A
						low, high = min(low, alpha), max(high, alpha)
					}
				}
			}
			for dy := range scale {
				for dx := range scale {
					px, py := x*scale+dx, y*scale+dy
					alpha := low
					if low != high {
						pixel := coverage.NRGBAAt(px, py)
						luminance, _, _ := color.RGBToYCbCr(pixel.R, pixel.G, pixel.B)
						alpha = min(high, max(low, luminance))
					}
					art.Pix[art.PixOffset(px, py)+3] = alpha
				}
			}
		}
	}
}
