package theme

import (
	"sync"

	"block/assets"
	"github.com/egoist/mygo/ui"
)

// DefaultCodeFontName is the family name of the bundled JetBrains Mono font.
const DefaultCodeFontName = "JetBrains Mono"

// DefaultUIFontName is the in-app brand alias the bundled Geist faces are
// registered under for chrome: sidebar, title bar, menus, settings, and
// buttons. Font files and their OFL notice ship unmodified.
const DefaultUIFontName = "Block UI"

// DefaultEditorFontName is the in-app brand alias the bundled Inter faces are
// registered under for editor body text in the default sans-serif mode.
// Font files and their OFL notice ship unmodified.
const DefaultEditorFontName = "Block Sans"

// Bundled JetBrains Mono v2.304 static weights (SIL Open Font License 1.1).
var builtinCodeFontPaths = []string{
	"fonts/JetBrainsMono-Regular.ttf",
	"fonts/JetBrainsMono-Medium.ttf",
	"fonts/JetBrainsMono-Bold.ttf",
	"fonts/JetBrainsMono-Italic.ttf",
	"fonts/JetBrainsMono-BoldItalic.ttf",
}

// Bundled Geist v1.9.2 static weights (SIL Open Font License 1.1).
// License: assets/fonts/Geist-OFL.txt
var builtinUIFontPaths = []string{
	"fonts/Geist-Regular.ttf",
	"fonts/Geist-Medium.ttf",
	"fonts/Geist-SemiBold.ttf",
	"fonts/Geist-Bold.ttf",
}

// Bundled Inter v4.1 static weights (SIL Open Font License 1.1).
// License: assets/fonts/Inter-OFL.txt
var builtinEditorFontPaths = []string{
	"fonts/Inter-Regular.ttf",
	"fonts/Inter-Medium.ttf",
	"fonts/Inter-SemiBold.ttf",
	"fonts/Inter-Bold.ttf",
	"fonts/Inter-Italic.ttf",
	"fonts/Inter-MediumItalic.ttf",
	"fonts/Inter-SemiBoldItalic.ttf",
	"fonts/Inter-BoldItalic.ttf",
}

var builtinCodeFontsOnce sync.Once

// EnsureBuiltinCodeFonts registers the bundled faces once: Geist for UI
// chrome, Inter for editor body text, and JetBrains Mono for code.
func EnsureBuiltinCodeFonts() {
	builtinCodeFontsOnce.Do(func() {
		registered := registerBuiltinFamily(builtinUIFontPaths, DefaultUIFontName)
		registered = registerBuiltinFamily(builtinEditorFontPaths, DefaultEditorFontName) || registered
		registered = registerBuiltinFamily(builtinCodeFontPaths, DefaultCodeFontName) || registered
		if registered {
			BumpFontEpoch()
		}
	})
}

func registerBuiltinFamily(paths []string, family string) bool {
	registered := false
	for _, rel := range paths {
		data, err := assets.Read(rel)
		if err != nil || len(data) == 0 {
			continue
		}
		if err := ui.RegisterFont(data, family); err == nil {
			registered = true
		}
	}
	return registered
}
