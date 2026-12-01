package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/Feverqwe/simcity4-hd/internal/sc4/dbpf"
	textures "github.com/Feverqwe/simcity4-hd/internal/sc4/texture"
	"github.com/Feverqwe/simcity4-hd/internal/sc4/texturecache"
	"github.com/Feverqwe/simcity4-hd/internal/sc4/upscale"
)

func TestPreparedAtlasSkipsResizingOnRepeat(t *testing.T) {
	for _, scale := range []int{2, 4} {
		t.Run(fmt.Sprintf("x%d", scale), func(t *testing.T) {
			ctx := context.Background()
			cache := t.TempDir()
			stock, err := textures.EncodeRGBA(image.NewNRGBA(image.Rect(0, 0, 4, 4)))
			if err != nil {
				t.Fatal(err)
			}
			infer := upscale.CachedInference(ctx, cache, upscale.Config{Scale: 4, Tile: 64, Overlap: 16}, func([]byte) ([]byte, error) {
				return textures.EncodeRGBA(image.NewNRGBA(image.Rect(0, 0, 16, 16)))
			})
			options := atlasOptions{variant: "prepared-output", finish: func(data []byte) ([]byte, error) {
				result, err := textures.DecodeRGBA(data)
				if err != nil {
					return nil, err
				}
				result.SetNRGBA(0, 0, color.NRGBA{G: 250, A: 255})
				return textures.EncodeRGBA(result)
			}}
			id := dbpf.ID{Kind: uiImage, Group: catalogIconGroup, Instance: 123}
			cold, err := preparedUIAtlas(cache, id, stock, []int{4}, scale, options, infer)
			if err != nil {
				t.Fatal(err)
			}
			result, err := textures.DecodeRGBA(cold)
			if err != nil || result.Rect.Size() != image.Pt(scale*4, scale*4) || result.NRGBAAt(0, 0).G != 250 {
				t.Fatalf("prepared artwork has the wrong size or pixels: %v", err)
			}
			options.finish = func([]byte) ([]byte, error) {
				t.Fatal("a repeated build reprocessed the atlas")
				return nil, nil
			}
			warm, err := preparedUIAtlas(cache, id, stock, []int{4}, scale, options, nil)
			if err != nil || !bytes.Equal(cold, warm) {
				t.Fatalf("the warm build did not reuse the finished PNG: %v", err)
			}
			groups, err := texturecache.AvailableExportGroups(ctx, cache)
			if err != nil || len(groups) != 1 || groups[0].ID != fmt.Sprintf("interface-x%d", scale) {
				t.Fatalf("the cache contains unexpected intermediate images: %v (%v)", groups, err)
			}
		})
	}
}

func TestPreparedAtlasPadsTransparentEdgesFromOldCache(t *testing.T) {
	for _, scale := range []int{2, 4} {
		t.Run(fmt.Sprintf("x%d", scale), func(t *testing.T) {
			cache := t.TempDir()
			id := dbpf.ID{Kind: uiImage, Group: catalogIconGroup, Instance: 123}
			widths := []int{6, 6, 6, 6}
			source := image.NewNRGBA(image.Rect(0, 0, 24, 6))
			stock, err := textures.EncodeRGBA(source)
			if err != nil {
				t.Fatal(err)
			}
			art := image.NewNRGBA(image.Rect(0, 0, 24*scale, 6*scale))
			edge := 6*scale - 1
			donor := color.NRGBA{R: 220, G: 160, A: 64}
			art.SetNRGBA(edge, 0, donor)
			art.SetNRGBA(edge-3, 0, color.NRGBA{B: 190, A: 255})
			art.SetNRGBA(12*scale, 0, uiColorKey)
			transparentKey := color.NRGBA{R: 255, B: 255}
			art.SetNRGBA(18*scale, 0, transparentKey)
			art.SetNRGBA(18*scale+1, 0, donor)
			legacy, err := textures.EncodeRGBA(art)
			if err != nil {
				t.Fatal(err)
			}
			options := atlasOptions{}
			path := preparedPNGPath(cache, scale, atlasRecipe(id, widths, options, source), stock)
			if _, err := cachedPreparedPNG(path, func() ([]byte, error) { return legacy, nil }); err != nil {
				t.Fatal(err)
			}
			padded, err := preparedUIAtlas(cache, id, stock, widths, scale, options, nil)
			if err != nil {
				t.Fatal(err)
			}
			result, err := textures.DecodeRGBA(padded)
			if err != nil {
				t.Fatal(err)
			}
			for _, check := range []struct {
				point image.Point
				want  color.NRGBA
			}{
				{image.Pt(edge-1, 0), color.NRGBA{R: 220, G: 160}},
				{image.Pt(edge-2, 0), color.NRGBA{B: 190}},
				{image.Pt(edge, 4), color.NRGBA{R: 220, G: 160}},
				{image.Pt(edge-3, 3), color.NRGBA{B: 190}},
				{image.Pt(edge-3, 4), color.NRGBA{B: 190}},
				{image.Pt(edge-2, 4), color.NRGBA{}},
				{image.Pt(edge+1, 0), color.NRGBA{}},
				{image.Pt(12*scale, 1), color.NRGBA{}},
				{image.Pt(18*scale, 0), transparentKey},
			} {
				if got := result.NRGBAAt(check.point.X, check.point.Y); got != check.want {
					t.Errorf("pixel %v = %v, want %v", check.point, got, check.want)
				}
			}
			for y := range art.Rect.Dy() {
				for x := range art.Rect.Dx() {
					before, after := art.NRGBAAt(x, y), result.NRGBAAt(x, y)
					if before.A != after.A || before.A != 0 && before != after {
						t.Fatalf("visible pixels or alpha changed at (%d, %d): %v -> %v", x, y, before, after)
					}
				}
			}
		})
	}
}

func TestPreparedAtlasUsesModelCoverage(t *testing.T) {
	ctx := context.Background()
	cache := t.TempDir()
	id := dbpf.ID{Kind: uiImage, Group: catalogIconGroup, Instance: 123}
	source := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 1; y < 4; y++ {
		for x := 1; x < 4; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: 230, A: 255})
		}
	}
	stock, err := textures.EncodeRGBA(source)
	if err != nil {
		t.Fatal(err)
	}
	config := upscale.Config{Scale: 4, KeepUpscaledImages: true}
	infer := upscale.CachedInference(ctx, cache, config, func(data []byte) ([]byte, error) {
		input, err := textures.DecodeRGBA(data)
		if err != nil {
			return nil, err
		}
		pixel := color.NRGBA{R: 240, A: 255}
		if input.NRGBAAt(2, 2) == (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
			pixel = color.NRGBA{R: 102, G: 102, B: 102, A: 255}
		}
		result := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for y := range 16 {
			for x := range 16 {
				result.SetNRGBA(x, y, pixel)
			}
		}
		return textures.EncodeRGBA(result)
	})
	for _, scale := range []int{2, 4} {
		data, err := preparedUIAtlas(cache, id, stock, []int{4}, scale, atlasOptions{}, infer)
		if err != nil {
			t.Fatal(err)
		}
		art, err := textures.DecodeRGBA(data)
		if err != nil {
			t.Fatal(err)
		}
		if p := art.NRGBAAt(scale+1, scale+1); p.A < 95 || p.A > 110 || p.R < 235 || p.G != 0 || p.B != 0 {
			t.Errorf("x%d atlas did not combine RGB and model coverage: %v", scale, p)
		}
		if alpha := art.NRGBAAt(0, 0).A; alpha != 0 {
			t.Errorf("x%d atlas gained coverage outside the stock artwork: %d", scale, alpha)
		}
	}
}

func TestTextureArchiveReusesInterfacePNGs(t *testing.T) {
	ctx := context.Background()
	cache := t.TempDir()
	stock, err := textures.EncodeRGBA(image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	if err != nil {
		t.Fatal(err)
	}
	hd := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	hd.SetNRGBA(7, 8, color.NRGBA{R: 200, A: 255})
	id := dbpf.ID{Kind: uiImage, Group: catalogIconGroup, Instance: 123}
	sourceFolder := texturecache.InterfaceCache(cache, 2)
	infer := upscale.CachedInference(ctx, cache, upscale.Config{Scale: 4, Tile: 64, Overlap: 16, KeepUpscaledImages: true}, func([]byte) ([]byte, error) {
		return textures.EncodeRGBA(hd)
	})
	original, err := preparedUIAtlas(cache, id, stock, []int{4}, 2, atlasOptions{}, infer)
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range []string{"texture.fsh", "package.dat", "unrelated.png"} {
		if err := os.WriteFile(filepath.Join(sourceFolder, file), original, 0600); err != nil {
			t.Fatal(err)
		}
	}
	archive := filepath.Join(t.TempDir(), "textures.zip")
	if err := texturecache.ExportTextureArchive(ctx, cache, archive, nil, texturecache.ArchiveProgress{}); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	groups, err := texturecache.AvailableExportGroups(ctx, cache)
	if err != nil || len(groups) != 2 || groups[0].ID != "interface-x2" || groups[1].ID != "original" {
		t.Fatalf("cache inventory didn’t identify the prepared x2 and original images: %v (%v)", groups, err)
	}
	if err := texturecache.ImportTextureArchive(ctx, dest, archive, texturecache.ArchiveProgress{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, upscale.InferenceCacheFolder)); !os.IsNotExist(err) {
		t.Fatalf("the default export included raw model output: %v", err)
	}
	destFolder := texturecache.InterfaceCache(dest, 2)
	entries, err := os.ReadDir(destFolder)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected only the cached atlas, got %v: %v", entries, err)
	}
	imported, err := preparedUIAtlas(dest, id, stock, []int{4}, 2, atlasOptions{}, nil)
	if err != nil || !bytes.Equal(original, imported) {
		t.Fatalf("could not reuse the imported atlas without inference: %v", err)
	}
	originalOnly := filepath.Join(t.TempDir(), "original.zip")
	if err := texturecache.ExportTextureArchive(ctx, cache, originalOnly, []string{"original"}, texturecache.ArchiveProgress{}); err != nil {
		t.Fatal(err)
	}
	onlyOriginalCache := t.TempDir()
	if err := texturecache.ImportTextureArchive(ctx, onlyOriginalCache, originalOnly, texturecache.ArchiveProgress{}); err != nil {
		t.Fatal(err)
	}
	groups, err = texturecache.AvailableExportGroups(ctx, onlyOriginalCache)
	if err != nil || len(groups) != 1 || groups[0].ID != "original" {
		t.Fatalf("exporting only originals yielded %v (%v)", groups, err)
	}
	if err := texturecache.ImportTextureArchive(ctx, dest, archive, texturecache.ArchiveProgress{}); err != nil {
		t.Fatalf("import should also work when the cache is already populated: %v", err)
	}
}
