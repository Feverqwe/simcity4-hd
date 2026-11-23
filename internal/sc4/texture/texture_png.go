package texture

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
)

func DecodeRGBA(data []byte) (*image.NRGBA, error) {
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if rgba, ok := source.(*image.NRGBA); ok {
		return rgba, nil
	}
	result := image.NewNRGBA(source.Bounds())
	draw.Draw(result, result.Bounds(), source, source.Bounds().Min, draw.Src)
	return result, nil
}

func AlphaVaries(art *image.NRGBA) bool {
	if art.Rect.Empty() {
		return false
	}
	first := art.Pix[3]
	for y := range art.Rect.Dy() {
		row := art.Pix[y*art.Stride:][:4*art.Rect.Dx()]
		for i := 3; i < len(row); i += 4 {
			if row[i] != first {
				return true
			}
		}
	}
	return false
}

type rgbaPNG struct{ *image.NRGBA }

func (rgbaPNG) Opaque() bool { return false }

func EncodeRGBA(image *image.NRGBA) ([]byte, error) {
	var result bytes.Buffer
	err := png.Encode(&result, rgbaPNG{image})
	return result.Bytes(), err
}
