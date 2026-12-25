package theme

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// ReindeerColors paint the Christmas marker that follows the current menu row.
type ReindeerColors struct {
	Antler ui.Color
	Nose   ui.Color
	Shine  ui.Color
	Hoof   ui.Color
}

// ReindeerColors returns the Light or Dark colors of the Christmas menu marker.
func (p Palette) ReindeerColors() ReindeerColors {
	colors := ReindeerColors{
		Antler: ui.Hex("#7a5a41"),
		Nose:   ui.Hex("#dc3a34"),
		Shine:  ui.Hex("#ffffff"),
		Hoof:   ui.Hex("#a3b7d9"),
	}
	if p.Dark {
		colors.Antler = ui.Hex("#cba788")
		colors.Hoof = ui.Hex("#5f749c")
	}
	return colors
}

// ChristmasSeason reports whether t falls between December 1 and January 6, local time.
func ChristmasSeason(t time.Time) bool {
	_, month, day := t.Local().Date()
	return month == time.December || (month == time.January && day <= 6)
}
