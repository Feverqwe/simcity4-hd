package ui

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"

	"github.com/Feverqwe/simcity4-hd/internal/sc4/dbpf"
	gamefiles "github.com/Feverqwe/simcity4-hd/internal/sc4/game"
	textures "github.com/Feverqwe/simcity4-hd/internal/sc4/texture"
	"github.com/Feverqwe/simcity4-hd/internal/sc4/texturecache"
	"github.com/Feverqwe/simcity4-hd/internal/sc4/upscale"
)

type atlasOptions struct {
	enlargedKey bool
	variant     string
	finish      func([]byte) ([]byte, error)
}

func preparedPNGPath(cache string, scale int, recipe string, source []byte) string {
	key := sha256.New()
	fmt.Fprintf(key, "v1/%s/%d/%s:", upscale.HatCheckpointSHA, scale, recipe)
	key.Write(source)
	return filepath.Join(texturecache.InterfaceCache(cache, scale), fmt.Sprintf("%x.png", key.Sum(nil)))
}

func cachedPreparedPNG(path string, build func() ([]byte, error)) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return data, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	data, err = build()
	if err != nil {
		return nil, err
	}
	err = gamefiles.PublishFile(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
	return data, err
}

func atlasRecipe(id dbpf.ID, widths []int, options atlasOptions, source *image.NRGBA) string {
	recipe := fmt.Sprintf("atlas/%s/%v/false/%t/%s", id, widths, options.enlargedKey, options.variant)
	if textures.AlphaVaries(source) {
		recipe += "/" + upscale.AlphaModelRecipe
	}
	return recipe
}

func renderX4Atlas(cache string, id dbpf.ID, stock []byte, widths []int, infer func([]byte) ([]byte, error)) ([]byte, error) {
	source, err := textures.DecodeRGBA(stock)
	if err != nil {
		return nil, err
	}
	return renderX4AtlasFromSource(cache, id, stock, source, widths, infer)
}

func renderX4AtlasFromSource(cache string, id dbpf.ID, stock []byte, source *image.NRGBA, widths []int, infer func([]byte) ([]byte, error)) ([]byte, error) {
	path := preparedPNGPath(cache, 4, atlasRecipe(id, widths, atlasOptions{}, source), stock)
	data, err := os.ReadFile(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) || infer == nil {
		return data, err
	}
	atlas, err := inferAtlasCells(source, widths, 4, infer)
	if err != nil {
		return nil, err
	}
	return textures.EncodeRGBA(atlas)
}

func preparedUIAtlas(cache string, id dbpf.ID, stock []byte, widths []int, scale int,
	options atlasOptions, infer func([]byte) ([]byte, error)) ([]byte, error) {
	source, err := textures.DecodeRGBA(stock)
	if err != nil {
		return nil, err
	}
	path := preparedPNGPath(cache, scale, atlasRecipe(id, widths, options, source), stock)
	data, err := cachedPreparedPNG(path, func() ([]byte, error) {
		data, err := renderX4AtlasFromSource(cache, id, stock, source, widths, infer)
		if err == nil && scale == 2 {
			data, err = projectUIArtwork(source, data, widths, options.enlargedKey)
		}
		if err == nil && options.finish != nil {
			data, err = options.finish(data)
		}
		return data, err
	})
	if err != nil {
		return nil, err
	}
	// Apply padding to exported pixels after the final projection and masks.
	return padUIAtlas(data, widths, scale)
}

func padUIAtlas(data []byte, widths []int, scale int) ([]byte, error) {
	atlas, err := textures.DecodeRGBA(data)
	if err != nil {
		return nil, err
	}
	changed := false
	x := atlas.Rect.Min.X
	for _, width := range widths {
		right := x + width*scale
		if width <= 0 || right > atlas.Rect.Max.X {
			return nil, errors.New("invalid prepared UI atlas width")
		}
		cell := atlas.SubImage(image.Rect(x, atlas.Rect.Min.Y, right, atlas.Rect.Max.Y)).(*image.NRGBA)
		// Some renderers also use magenta RGB in zero-alpha pixels as a key.
		if !hasColorKey(cell, true) && textures.PadTransparentEdges(cell) {
			changed = true
		}
		x = right
	}
	if x != atlas.Rect.Max.X {
		return nil, errors.New("invalid prepared UI atlas width")
	}
	if changed {
		return textures.EncodeRGBA(atlas)
	}
	return data, nil
}
