package world

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	textures "github.com/Feverqwe/simcity4-hd/internal/sc4/texture"
	"github.com/Feverqwe/simcity4-hd/internal/sc4/texturecache"
	"github.com/Feverqwe/simcity4-hd/internal/sc4/upscale"
)

func TestWorldX2BuildKeepsX4Inference(t *testing.T) {
	for _, mipmapped := range []bool{false, true} {
		t.Run(fmt.Sprintf("mipmapped=%t", mipmapped), func(t *testing.T) {
			// An 8×8 BC1 texture with an optional stock mip and an attachment.
			stock := make([]byte, 24+16+32+8)
			copy(stock, "SHPI")
			binary.LittleEndian.PutUint32(stock[8:], 1)
			copy(stock[12:], "G264test")
			binary.LittleEndian.PutUint32(stock[20:], 24)
			stock[24] = textures.BC1
			binary.LittleEndian.PutUint16(stock[28:], 8)
			binary.LittleEndian.PutUint16(stock[30:], 8)
			if mipmapped {
				stock = append(stock, make([]byte, 8)...)
				stock[25] = 16 + 32 + 8
				binary.LittleEndian.PutUint16(stock[38:], 1<<12)
			}
			copy(stock[len(stock)-8:], "sentinel")
			binary.LittleEndian.PutUint32(stock[4:], uint32(len(stock)))

			root := t.TempDir()
			cache := func(scale int) string { return texturecache.ModelCache(root, scale) }
			calls := 0
			infer := func(data []byte) ([]byte, error) {
				source, err := textures.DecodeRGBA(data)
				if err != nil {
					return nil, err
				}
				pixels := image.NewNRGBA(image.Rect(0, 0, source.Rect.Dx()*4, source.Rect.Dy()*4))
				for y := range pixels.Rect.Dy() {
					for x := range pixels.Rect.Dx() {
						pixels.SetNRGBA(x, y, color.NRGBA{R: uint8(x*29 + y*11), G: uint8(x*7 + y*13), B: uint8(x*3 + y*17), A: 255})
					}
				}
				return textures.EncodeRGBA(pixels)
			}
			ctx := context.Background()
			config := upscale.Config{Scale: 4, Tile: 64, Overlap: 16, KeepUpscaledImages: true}
			art := worldArtwork{ctx: ctx, scale: 2, infer: upscale.CachedInference(ctx, root, config, func(data []byte) ([]byte, error) {
				calls++
				return infer(data)
			})}
			x2, err := art.texture(cache, stock, false)
			if err != nil {
				t.Fatal(err)
			}
			// The default build retains FSHs. Exporting this cache should
			// make another build at the same scale possible with no model.
			compiled := t.TempDir()
			config.KeepUpscaledImages = false
			plain, closePlain := worldInference(ctx, compiled, config)
			defer closePlain()
			plain.scale = 2
			plain.infer = upscale.CachedInference(ctx, compiled, config, infer)
			if _, err := plain.texture(plain.modelCache, stock, false); err != nil {
				t.Fatal(err)
			}
			compiledArchive := filepath.Join(t.TempDir(), "compiled.zip")
			if err := texturecache.ExportTextureArchive(ctx, compiled, compiledArchive, nil, texturecache.ArchiveProgress{}); err != nil {
				t.Fatal(err)
			}
			imported := t.TempDir()
			if err := texturecache.ImportTextureArchive(ctx, imported, compiledArchive, texturecache.ArchiveProgress{}); err != nil {
				t.Fatal(err)
			}
			// Remove inference entirely. Passing via a PNG cache hit would
			// hide an FSH export regression.
			plain.cache, plain.infer = imported, nil
			reused, err := plain.texture(plain.modelCache, stock, false)
			if err != nil || !bytes.Equal(reused, x2) {
				t.Fatalf("FSH-only archive could not rebuild the texture: %v", err)
			}
			if _, err := os.Stat(filepath.Join(imported, upscale.InferenceCacheFolder)); !os.IsNotExist(err) {
				t.Fatalf("default build included raw inference images: %v", err)
			}
			config.KeepUpscaledImages = true

			// Compare with the x2 level encoded directly from the model's pixels.
			stockPixels := textures.DecodeBC(stock[40:72], 8, 8, textures.BC1)
			input, err := textures.EncodeRGBA(stockPixels)
			if err != nil {
				t.Fatal(err)
			}
			output, err := infer(input)
			if err != nil {
				t.Fatal(err)
			}
			hd, err := textures.DecodeRGBA(output)
			if err != nil {
				t.Fatal(err)
			}
			wantX2, err := textures.EncodeBC(textures.HalfLanczosRGB(hd), textures.BC1)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(x2[40:40+len(wantX2)], wantX2) {
				t.Fatal("x2 differs from the result encoded from uncompressed model output")
			}
			// Repeating a build at the same scale should reuse its FSH without
			// processing the source pixels or looking up the portable PNG.
			art.infer = nil
			warm, err := art.texture(cache, stock, false)
			if err != nil || !bytes.Equal(warm, x2) {
				t.Fatalf("same-scale rebuild did not reuse its compiled texture: %v", err)
			}
			archive := filepath.Join(t.TempDir(), "textures.zip")
			if err := texturecache.ExportTextureArchive(ctx, root, archive, []string{"world-x2", "original"}, texturecache.ArchiveProgress{}); err != nil {
				t.Fatal(err)
			}
			root = t.TempDir()
			if err := texturecache.ImportTextureArchive(ctx, root, archive, texturecache.ArchiveProgress{}); err != nil {
				t.Fatal(err)
			}
			art.infer = upscale.CachedInference(ctx, root, config, nil)
			art.scale = 4
			x4, err := art.texture(cache, stock, false)
			if err != nil {
				t.Fatalf("x4 must be available without inference after building x2: %v", err)
			}
			for scale, data := range map[int][]byte{2: x2, 4: x4} {
				if err := validateWorldTexture(stock, data, scale); err != nil {
					t.Fatalf("invalid x%d texture: %v", scale, err)
				}
			}
			if mipmapped {
				x4TopBytes := textures.BCLevelBytes(32, 32, textures.BCBlockSize(textures.BC1))
				x2TopBytes := textures.BCLevelBytes(16, 16, textures.BCBlockSize(textures.BC1))
				if !bytes.Equal(x2[40:40+x2TopBytes], x4[40+x4TopBytes:40+x4TopBytes+x2TopBytes]) {
					t.Fatal("the x2 top level differs from the corresponding x4 mip")
				}
			}
			art.scale = 2
			art.infer = nil
			newX2Cache := t.TempDir()
			packed := func(scale int) string {
				if scale == 4 {
					return cache(4)
				}
				return newX2Cache
			}
			fromX4, err := art.texture(packed, stock, false)
			if mipmapped {
				if err != nil || !bytes.Equal(fromX4, x2) {
					t.Fatalf("the packed x4 cache did not supply the identical x2 texture: %v", err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("an x4 texture without an x2 mip must require the model output: %v", err)
			}
			again, err := art.texture(cache, stock, false)
			if err != nil || !bytes.Equal(x2, again) || calls != 1 {
				t.Fatalf("x2 cache replay failed (inference calls: %d): %v", calls, err)
			}
		})
	}
}

func TestWorldTextureUsesModelAlphaAtBothDensities(t *testing.T) {
	for _, format := range []byte{textures.BC1, textures.BC2} {
		t.Run(fmt.Sprintf("format=%x", format), func(t *testing.T) {
			mask := image.NewNRGBA(image.Rect(0, 0, 8, 8))
			for y := 4; y < 8; y++ {
				for x := 4; x < 8; x++ {
					mask.SetNRGBA(x, y, color.NRGBA{R: 220, A: 255})
				}
			}
			payload, err := textures.EncodeBC(mask, format)
			if err != nil {
				t.Fatal(err)
			}
			payload = append(payload, make([]byte, textures.BCBlockSize(format))...)
			stock := make([]byte, 40)
			copy(stock, "SHPI")
			binary.LittleEndian.PutUint32(stock[4:], uint32(len(stock)+len(payload)))
			binary.LittleEndian.PutUint32(stock[8:], 1)
			copy(stock[12:], "G264test")
			binary.LittleEndian.PutUint32(stock[20:], 24)
			stock[24] = format
			binary.LittleEndian.PutUint16(stock[28:], 8)
			binary.LittleEndian.PutUint16(stock[30:], 8)
			binary.LittleEndian.PutUint16(stock[38:], 1<<12)
			stock = append(stock, payload...)
			root := t.TempDir()
			cache := func(scale int) string { return texturecache.ModelCache(root, scale) }
			ctx := context.Background()
			config := upscale.Config{Scale: 4, Tile: 64, Overlap: 16, KeepUpscaledImages: true}
			modelCalls := 0
			infer := upscale.CachedInference(ctx, root, config, func(data []byte) ([]byte, error) {
				modelCalls++
				result := image.NewNRGBA(image.Rect(0, 0, 32, 32))
				if modelCalls == 1 {
					return textures.EncodeRGBA(result)
				}
				input, err := textures.DecodeRGBA(data)
				if err != nil {
					return nil, err
				}
				for y := range 8 {
					for x := range 8 {
						alpha := mask.NRGBAAt(x, y).A
						if expected := (color.NRGBA{R: alpha, G: alpha, B: alpha, A: 255}); input.NRGBAAt(x, y) != expected {
							t.Fatalf("model received incorrect mask input at %d,%d", x, y)
						}
					}
				}
				// Return a gray fringe and emit white even outside the original bounds.
				for y := range 32 {
					for x := range 32 {
						gray := byte(255)
						if x >= 16 && x < 24 {
							gray = 170
							if format == textures.BC1 {
								gray = 68
							}
						}
						result.SetNRGBA(x, y, color.NRGBA{R: gray, G: gray, B: gray, A: 255})
					}
				}
				return textures.EncodeRGBA(result)
			})
			art := worldArtwork{ctx: ctx, infer: infer}
			var topX2 []byte
			for _, scale := range []int{2, 4} {
				art.scale = scale
				packed, err := art.texture(cache, stock, false)
				if err != nil {
					t.Fatal(err)
				}
				result := textures.DecodeBC(packed[40:], 8*scale, 8*scale, format)
				if clear, solid := result.NRGBAAt(0, 0).A, result.NRGBAAt(8*scale-1, 8*scale-1).A; clear != 0 || solid != 255 {
					t.Fatalf("x%d changed clear/solid interiors to %d/%d", scale, clear, solid)
				}
				want := byte(170)
				if format == textures.BC1 {
					want = 0
				}
				if got := result.NRGBAAt(4*scale+1, 5*scale).A; got != want {
					t.Errorf("x%d alpha from model = %d, want %d", scale, got, want)
				}
				block := textures.BCBlockSize(format)
				top := textures.BCLevelBytes(8*scale, 8*scale, block)
				if scale == 2 {
					topX2 = packed[40 : 40+top]
				} else if !bytes.Equal(packed[40+top:40+top+len(topX2)], topX2) {
					t.Fatal("x4 mip differs from the corresponding x2 texture")
				}
			}
			if modelCalls != 2 {
				t.Fatalf("expected one RGB and one alpha inference across both scales, got %d", modelCalls)
			}
		})
	}
}

func TestWorldZeroOffsetMipChain(t *testing.T) {
	// This 8×8 BC1 frame has two mip levels and no attachment offset.
	stock := make([]byte, 32+16+32+16+8)
	copy(stock, "SHPI")
	binary.LittleEndian.PutUint32(stock[4:], uint32(len(stock)))
	binary.LittleEndian.PutUint32(stock[8:], 1)
	copy(stock[12:], "G264test")
	binary.LittleEndian.PutUint32(stock[20:], 32)
	stock[32] = textures.BC1
	binary.LittleEndian.PutUint16(stock[36:], 8)
	binary.LittleEndian.PutUint16(stock[38:], 8)
	binary.LittleEndian.PutUint16(stock[46:], 2<<12)
	copy(stock[80:], "firstMip")
	copy(stock[96:], "lastMip!")

	root := t.TempDir()
	cache := func(scale int) string { return filepath.Join(root, fmt.Sprint(scale)) }
	art := worldArtwork{ctx: context.Background(), scale: 2, infer: func(data []byte) ([]byte, error) {
		return textures.EncodeRGBA(image.NewNRGBA(image.Rect(0, 0, 32, 32)))
	}}
	built := make(map[int][]byte)
	for _, scale := range []int{2, 4} {
		art.scale = scale
		data, err := art.texture(cache, stock, false)
		if err != nil {
			t.Fatal(err)
		}
		built[scale] = data
		frame := int(binary.LittleEndian.Uint32(data[20:]))
		width := 8 * scale
		cursor := frame + 16
		for width > 8 {
			cursor += width * width / 2
			width /= 2
		}
		if data[frame+15]>>4 != byte(2+scale/2) ||
			!bytes.Equal(data[cursor:], stock[48:]) {
			t.Fatalf("x%d did not retain the stock levels at their native mip offsets", scale)
		}

		// Recreate the previous cache payload, with only the largest HD
		// level before the original mip tail.
		top := frame + 16
		end := top + (8*scale)*(8*scale)/2
		legacy := append(bytes.Clone(data[:end]), stock[80:]...)
		legacy[frame+15] = stock[47]
		binary.LittleEndian.PutUint32(legacy[4:], uint32(len(legacy)))
		if err := os.MkdirAll(cache(scale), 0755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(cache(scale), fmt.Sprintf("%x.fsh", sha256.Sum256(stock)))
		if err := os.WriteFile(path, legacy, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	art.infer = nil
	for _, scale := range []int{2, 4} {
		art.scale = scale
		data, err := art.texture(cache, stock, false)
		if err != nil || !bytes.Equal(data, built[scale]) {
			t.Fatalf("legacy x%d cache did not restore the original mips: %v", scale, err)
		}
	}
}
