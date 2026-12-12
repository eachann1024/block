package icons

import (
	"sync"

	"block/assets"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

// The page panorama and each small vignette have separate day and night
// paintings. Cache only the images a window actually needs.
var oceanArt = func() map[MascotState][2]func() ui.ImageSource {
	art := make(map[MascotState][2]func() ui.ImageSource)
	for state := range mascotLayers {
		var pair [2]func() ui.ImageSource
		for i, suffix := range []string{".webp", "-dark.webp"} {
			pair[i] = sync.OnceValue(func() ui.ImageSource {
				data, err := assets.Read("ocean/" + string(state) + suffix)
				if err != nil {
					return nil
				}
				img, _ := ui.DecodeImage(data)
				return img
			})
		}
		art[state] = pair
	}
	return art
}()

func OceanImage(state MascotState, dark bool) ui.ImageSource {
	pair, ok := oceanArt[state]
	if !ok {
		return nil
	}
	if dark {
		return pair[1]()
	}
	return pair[0]()
}
