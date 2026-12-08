package media

import (
	"image"
	"math"
	"time"
)

const (
	posterSampleCols = 48
	posterSampleRows = 27
)

// scorePosterFrame evaluates visual richness and detects black/white/solid fade-in frames.
func scorePosterFrame(img image.Image) (score float64, uniform bool) {
	if img == nil {
		return 0, true
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return 0, true
	}

	// Sample the central 80% region to avoid 10% letterbox/pillarbox margins.
	marginX := w / 10
	marginY := h / 10
	x0 := b.Min.X + marginX
	y0 := b.Min.Y + marginY
	regionW := w - 2*marginX
	regionH := h - 2*marginY
	if regionW <= 0 {
		x0 = b.Min.X
		regionW = w
	}
	if regionH <= 0 {
		y0 = b.Min.Y
		regionH = h
	}

	cols := min(posterSampleCols, regionW)
	rows := min(posterSampleRows, regionH)
	if cols <= 0 || rows <= 0 {
		return 0, true
	}

	grid := make([]float64, cols*rows)
	var sumY, sumY2 float64
	for ry := 0; ry < rows; ry++ {
		py := y0 + (ry*regionH)/rows
		if py >= b.Max.Y {
			py = b.Max.Y - 1
		}
		for rx := 0; rx < cols; rx++ {
			px := x0 + (rx*regionW)/cols
			if px >= b.Max.X {
				px = b.Max.X - 1
			}
			r16, g16, b16, _ := img.At(px, py).RGBA()
			r := float64(r16 >> 8)
			g := float64(g16 >> 8)
			bl := float64(b16 >> 8)
			y := 0.299*r + 0.587*g + 0.114*bl
			grid[ry*cols+rx] = y
			sumY += y
			sumY2 += y * y
		}
	}

	n := float64(cols * rows)
	meanY := sumY / n
	variance := sumY2/n - meanY*meanY
	if variance < 0 {
		variance = 0
	}
	stdY := math.Sqrt(variance)

	var gradSum float64
	var gradCount int
	for ry := 0; ry < rows; ry++ {
		rowOff := ry * cols
		for rx := 0; rx < cols; rx++ {
			cur := grid[rowOff+rx]
			if rx+1 < cols {
				gradSum += math.Abs(cur - grid[rowOff+rx+1])
				gradCount++
			}
			if ry+1 < rows {
				gradSum += math.Abs(cur - grid[rowOff+cols+rx])
				gradCount++
			}
		}
	}
	edgeEnergy := 0.0
	if gradCount > 0 {
		edgeEnergy = gradSum / float64(gradCount)
	}

	uniform = meanY < 16 || meanY > 245 || stdY < 10
	score = stdY + 0.5*edgeEnergy

	// Slightly penalize near-black or near-white frames.
	if meanY < 24 {
		score *= 0.5 + 0.5*(meanY/24.0)
	} else if meanY > 235 {
		score *= 0.5 + 0.5*((255.0-meanY)/20.0)
	}

	return score, uniform
}

// posterCandidateTimes returns ordered candidate timestamps for frame probing.
// Always starts with 0 so well-lit first frames incur zero extra decoding.
func posterCandidateTimes(duration time.Duration) []time.Duration {
	times := []time.Duration{0}
	if duration <= 0 {
		return times
	}

	const minGap = 80 * time.Millisecond
	appendUnique := func(t time.Duration) {
		if t <= 0 || t >= duration {
			return
		}
		last := times[len(times)-1]
		if t-last < minGap {
			return
		}
		times = append(times, t)
	}

	if duration <= 1200*time.Millisecond {
		appendUnique(duration / 2)
		return times
	}

	firstJump := min(time.Second, duration/10)
	appendUnique(firstJump)
	appendUnique(duration / 4)
	return times
}
