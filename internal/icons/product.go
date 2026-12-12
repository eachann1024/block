package icons

import (
	"fmt"
	"html"
	"strings"
	"sync"

	"block/assets"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

var productIDs = sync.OnceValue(func() map[string]bool {
	ids := map[string]bool{}
	files, _ := assets.FS.ReadDir("icons")
	for _, file := range files {
		id, _, _ := strings.Cut(file.Name(), ".")
		ids[id] = true
	}
	for file := range inlineIconSVGs {
		id, _, _ := strings.Cut(strings.TrimPrefix(file, "icons/"), ".")
		ids[id] = true
	}
	return ids
})

func IsProductIcon(id string) bool { return productIDs()[id] }

// AssembleLayerSVG accepts paths, never markup supplied by a plugin.
func AssembleLayerSVG(layer string, paths []string) string {
	return productLayerSVG(layerPaths(layer, paths))
}

func layerPaths(layer string, paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		if d := strings.TrimSpace(p); d != "" {
			b.WriteString(`<path d="` + html.EscapeString(d) + `"/>`)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	if layer == "fill" {
		return `<g fill="black" fill-rule="evenodd" stroke="none">` + b.String() + `</g>`
	}
	return `<g fill="none" stroke="black" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">` + b.String() + `</g>`
}

func productLayerSVG(body string) string {
	if body == "" {
		return ""
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">` + body + `</svg>`
}

// CompileProductIcon prepares all geometry before publishing the theme. Keep the
// two accent groups in one layer so DrawStroke and animated controls agree.
func CompileProductIcon(fill, stroke, accent, solid []string) (*theme.ProductIcon, error) {
	var ic theme.ProductIcon
	for _, layer := range []struct {
		dst  **ui.SVG
		body string
	}{
		{&ic.Fill, layerPaths("fill", fill)},
		{&ic.Line, layerPaths("stroke", stroke)},
		{&ic.Accent, layerPaths("stroke", accent) + layerPaths("fill", solid)},
	} {
		if layer.body == "" {
			continue
		}
		svg, err := ui.ParseSVG([]byte(productLayerSVG(layer.body)))
		if err != nil || svg == nil {
			return nil, fmt.Errorf("unusable icon layer")
		}
		*layer.dst = svg
	}
	return &ic, nil
}
