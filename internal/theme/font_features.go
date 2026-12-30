package theme

import "runtime"

// UIFontFeatures lists the OpenType features every UI chrome root turns on
// (window root, settings, menus, popovers, dialogs, tooltips). On macOS the
// default UI font is the system font (SF Pro): ss06 picks the high-legibility
// forms (slashed zero, open 4, straight 6/9) and ss07 the single-storey a.
// Other platforms keep the font's defaults. The editor body never takes
// these: its fonts give the same tags other meanings.
func UIFontFeatures() []string {
	if runtime.GOOS == "darwin" && ResolvedUIFont() == DefaultUIFontStack() {
		return []string{"ss06", "ss07"}
	}
	return nil
}
