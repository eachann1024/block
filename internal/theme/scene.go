package theme

import "github.com/egoist/mygo/ui"

// SceneLayer is a bounded, declarative vector track. Shapes use local coordinates
// around (X,Y), or scale to the full strip when Stretch is set.
type SceneLayer struct {
	Kind, Part                    string
	Light, Dark                   ui.Color
	X, Y, Radius, Stroke          float32
	Path                          string
	Points, To                    []float32
	Period, Delay                 float64
	Opacity, EndOpacity           float32
	Stretch, CalmOnly, CalmMotion bool
}
