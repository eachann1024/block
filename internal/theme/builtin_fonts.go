package theme

import (
	"sync"

	"block/assets"
	"github.com/egoist/mygo/ui"
)

// DefaultCodeFontName is the family name of the bundled JetBrains Mono font.
const DefaultCodeFontName = "JetBrains Mono"

// Bundled JetBrains Mono v2.304 static core weights (SIL Open Font License 1.1),
// stored Brotli-compressed under assets/fonts/.
var builtinCodeFontPaths = []string{
	"fonts/JetBrainsMono-Regular.ttf",
	"fonts/JetBrainsMono-Medium.ttf",
	"fonts/JetBrainsMono-Bold.ttf",
	"fonts/JetBrainsMono-Italic.ttf",
}

var builtinCodeFontsOnce sync.Once

// EnsureBuiltinCodeFonts registers the bundled JetBrains Mono faces once for
// code blocks, keycaps, and geometric/arrow symbol coverage.
func EnsureBuiltinCodeFonts() {
	builtinCodeFontsOnce.Do(func() {
		if registerBuiltinFamily(builtinCodeFontPaths, DefaultCodeFontName) {
			BumpFontEpoch()
		}
	})
}

func registerBuiltinFamily(paths []string, family string) bool {
	registered := false
	for _, rel := range paths {
		data, err := assets.ReadFont(rel)
		if err != nil || len(data) == 0 {
			continue
		}
		if err := ui.RegisterFont(data, family); err == nil {
			registered = true
		}
	}
	return registered
}
