package ui

import (
	"fmt"

	"github.com/Feverqwe/simcity4-hd/internal/sc4/dbpf"
	"github.com/Feverqwe/simcity4-hd/internal/sc4/uiids"
)

const tooltipFrame = 0x14416190

func runtimeChromeEntries(stock uiStock, art uiArtwork) ([]dbpf.Entry, error) {
	instances := [...]uint32{
		tooltipFrame,
		0x14315e60, 0x14315e61, 0x14315e62, // Viewport alert border states.
	}
	entries := make([]dbpf.Entry, 0, len(instances))
	for _, instance := range instances {
		entry, err := runtimeArtwork(stock, art, instance, 1)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func runtimeArtwork(stock uiStock, art uiArtwork, instance uint32, frames int) (dbpf.Entry, error) {
	source := dbpf.ID{Kind: uiImage, Group: uiids.CatalogFrameGroup, Instance: instance}
	target := dbpf.ID{Kind: uiImage, Group: uiids.RuntimeArtworkGroup, Instance: instance}
	if _, exists := stock.index[target]; exists {
		return dbpf.Entry{}, fmt.Errorf("runtime image key collision: %s", target)
	}
	original, err := stock.read(source)
	if err != nil {
		return dbpf.Entry{}, err
	}
	data, err := art.upscale(layoutAtlas{source: source, frames: frames, project: true}, original)
	if err != nil {
		return dbpf.Entry{}, fmt.Errorf("runtime image %s: %w", source, err)
	}

	return dbpf.Entry{ID: target, Data: data}, nil
}
