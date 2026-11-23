package ui

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/Feverqwe/simcity4-hd/internal/sc4/dbpf"
	gamefiles "github.com/Feverqwe/simcity4-hd/internal/sc4/game"
	textures "github.com/Feverqwe/simcity4-hd/internal/sc4/texture"
)

var stockPNGSignature = []byte("\x89PNG\r\n\x1a\n")

type uiStock struct {
	index map[dbpf.ID]gamefiles.ResourceLocation
}

func indexUIStock(stock *dbpf.Archive) uiStock {
	index := make(map[dbpf.ID]gamefiles.ResourceLocation)
	for _, r := range stock.Records {
		if r.ID.Kind == 0 || r.ID.Kind == uiImage || r.ID.Kind == keyConfigType {
			index[r.ID] = gamefiles.ResourceLocation{Archive: stock, Record: r}
		}
	}
	return uiStock{index}
}

func (s uiStock) read(id dbpf.ID) ([]byte, error) {
	r, exists := s.index[id]
	if !exists {
		return nil, fmt.Errorf("stock UI resource %s is missing", id)
	}
	return r.Archive.Read(r.Record)
}

func (s uiStock) isPNG(id dbpf.ID) (bool, error) {
	r, exists := s.index[id]
	if !exists {
		return false, nil
	}
	data, err := r.Archive.Read(r.Record)
	return bytes.HasPrefix(data, stockPNGSignature), err
}

type windowGroup struct {
	group uint32
	ids   []uint32
}

func (s uiStock) windowGroups(scaleStartup bool) ([]windowGroup, error) {
	groups := []windowGroup{
		{0xe74a40b3, []uint32{0xc973b411}},
		{0xe74a40b4, []uint32{0x8a5ab1cb, 0x8a5ab1cc, 0x8a5ab1cf}},
		{0xe74a40b5, []uint32{0xca53f06e, 0xcbc3c2b9, 0x4a160034, 0xcbc905cd, 0xc9930681, 0xaa3acdfe, 0xebd0d36c, 0xebd0d36d}},
		{0xe74a40b6, []uint32{0x2bc90671, 0x898897de, 0xa991ed83, 0x09923283, 0xe9923283, 0xe9949936, 0xe99237ff,
			0x4992f764, 0x899302fc, 0x4bc906b5, 0x2bc9060f, 0x6bc9065a, 0x6bc61f19, 0x2a2aed99}},
		{0xe74a40b7, []uint32{0xea287193, 0xea2871aa, 0x0b72f276, graphicsOptionsLayout, 0x6a553aa4, 0xaa1f1f57}},
		{group: 0xe74a40b8},
		{group: 0xe74a40b9},
		{group: 0xe74a40be},
		{0xe74a40bb, []uint32{0x0a55161d, 0x8a4d0a17, 0x0a8cd184, 0x8a5ab1cd, 0x4a551b4c, 0x0a7df315, 0x4a89b3f2, 0x2a41436b}},
		{0xe74a40bc, []uint32{0xaa356502, 0xaa53e3ea, 0x69e3d347, 0xaaa44448}},
		{0xe74a40ba, []uint32{0x0a243d80}},
		{0xe74a40bd, []uint32{0x49889894, 0x6bb27447, 0xcb95403e, 0xca539340,
			0x4a5a89d4, 0x4a5a89d5, 0x0bbc06b6, 0x4bbc080f, 0x2bb16d50}},
		{0xe74a40bf, []uint32{0x0a2dd355, 0x0a4d0c43, 0x0a5cf71d, 0x2a41436c, 0x4a8cc5ea, 0x4bf325e8,
			0x6a5e73c0, 0x6b704690, 0x8a5ab1ce, 0x8a5ab1d0, 0x8c1a5c9f, 0xabb0120f, 0xabc0ed33, 0xabfaef15,
			0xca4d0b22, 0xca551016, 0xea89b6c3, 0xea8cc3c6, 0xeaaeec1b, 0x0a41be3e, 0x0a41be3f, 0x6a9455c9,
			0xaa5e60d1, 0xca539343, 0xca8cbf0f}},
	}
	if scaleStartup {
		groups = append(groups, windowGroup{0xe74a40c1, []uint32{0xaaaaf3d1, 0x8aa9aa14}})
	}
	queryRoots := []string{" id=0x10000005 ", " id=0x10000006 ", " id=0x4bcb938a "}
	for id := range s.index {
		if id.Kind != 0 || id.Group != layoutID(0).Group {
			continue
		}
		data, err := s.read(id)
		if err != nil {
			return nil, err
		}
		root := legacyRoot.Find(data)
		for i, attr := range queryRoots {
			if bytes.Contains(root, []byte(attr)) {
				groups[5+i].ids = append(groups[5+i].ids, id.Instance)
			}
		}
	}
	for i := range queryRoots {
		if len(groups[5+i].ids) == 0 {
			return nil, fmt.Errorf("no windows found for root %s", queryRoots[i])
		}
		slices.Sort(groups[5+i].ids)
	}
	return groups, nil
}

func buildWindowEntries(stock uiStock, config string, windows bool, art uiArtwork) ([]dbpf.Entry, string, error) {
	textureScale := art.scale
	groups, err := stock.windowGroups(windows)
	if err != nil {
		return nil, "", err
	}
	seen := make(map[dbpf.ID]bool)
	var entries []dbpf.Entry
	for _, group := range groups {
		window := newWindowLayouts(group.group)
		for _, instance := range group.ids {
			id := layoutID(instance)
			data, err := stock.read(id)
			if err != nil {
				return nil, "", err
			}
			switch {
			case instance == playOptionsLayout:
				data, err = keyboardHelpLayout(stock, data)
			case instance == graphicsOptionsLayout:
				data, err = graphicsResolutionLayout(stock, data, !windows)
			}
			if err != nil {
				return nil, "", err
			}
			if err := window.add(instance, data, textureScale, stock.isPNG); err != nil {
				return nil, "", err
			}
		}
		config, err = addLayoutFontAliases(config, window.fonts)
		if err != nil {
			return nil, "", err
		}
		for _, asset := range window.assets {
			if _, exists := stock.index[asset.target]; seen[asset.target] || exists {
				return nil, "", fmt.Errorf("HD atlas key collision: %s", asset.target)
			}
			seen[asset.target] = true
			original, err := stock.read(asset.atlas.source)
			if err != nil {
				return nil, "", err
			}
			var options atlasOptions
			if window.group == 0xe74a40b7 && asset.atlas.source == graphicsComboFrameSource {
				options = atlasOptions{variant: "graphics-combo", finish: func(data []byte) ([]byte, error) {
					return maskGraphicsComboBackdrop(original, data, textureScale)
				}}
			}
			joinID, artScale := asset.target, textureScale
			if asset.atlas.project {
				joinID.Group -= 0x20
				artScale = 2
			}
			if (joinID.Group == 0xe74a40b7 && joinID.Instance == 0xbdd0852c) ||
				(joinID.Group == 0xe74a40b6 && joinID.Instance == 0xa0653af9) {
				// Retain the colors of the thin Add My Sim and Polls borders.
				finish := options.finish
				options.variant += fmt.Sprintf("/stock-edge-rgb-%d", asset.atlas.frames)
				options.finish = func(data []byte) ([]byte, error) {
					if finish != nil {
						var err error
						data, err = finish(data)
						if err != nil {
							return nil, err
						}
					}
					return preserveStockEdgeRGB(original, data, artScale, asset.atlas.frames)
				}
			}
			data, err := art.upscaleAtlas(asset.atlas, original, options)
			if err != nil {
				return nil, "", fmt.Errorf("%s: %w", asset.target, err)
			}
			entries = append(entries, dbpf.Entry{ID: asset.target, Data: data})
		}
		for _, layout := range window.layouts {
			if seen[layout.ID] {
				return nil, "", fmt.Errorf("duplicate HUD layout %s", layout.ID)
			}
			seen[layout.ID] = true
			entries = append(entries, layout)
		}
	}
	return entries, config, nil
}

func preserveStockEdgeRGB(stock, enlarged []byte, scale, frames int) ([]byte, error) {
	source, err := textures.DecodeRGBA(stock)
	if err != nil {
		return nil, err
	}
	art, err := textures.DecodeRGBA(enlarged)
	if err != nil {
		return nil, err
	}
	if art.Rect.Dx() != scale*source.Rect.Dx() || art.Rect.Dy() != scale*source.Rect.Dy() {
		return nil, fmt.Errorf("invalid dimensions for stock edge colors")
	}
	frameWidth := source.Rect.Dx() / frames
	for y := range art.Rect.Dy() {
		for x := range art.Rect.Dx() {
			sx, sy := x/scale, y/scale
			pixel := source.NRGBAAt(sx, sy)
			if pixel.A != 0 && (pixel.A != 255 ||
				sx%frameWidth == 0 || sx%frameWidth == frameWidth-1 ||
				source.NRGBAAt(sx-1, sy).A == 0 || source.NRGBAAt(sx+1, sy).A == 0 ||
				source.NRGBAAt(sx, sy-1).A == 0 || source.NRGBAAt(sx, sy+1).A == 0) {
				start := art.PixOffset(x, y)
				art.Pix[start], art.Pix[start+1], art.Pix[start+2] = pixel.R, pixel.G, pixel.B
			}
		}
	}
	return textures.EncodeRGBA(art)
}
