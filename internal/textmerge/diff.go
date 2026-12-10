// Package textmerge merges two edited copies of one text against their common
// ancestor, the way an external disk change is folded into unsaved editor text.
package textmerge

import "time"

// run is a stretch of n equal tokens at a[a] and b[b].
type run struct{ a, b, n int }

// diffInts returns the equal runs of a Myers diff of a and b, in order. When
// the deadline passes, the parts not yet compared count as replaced.
func diffInts(a, b []int, deadline time.Time) []run {
	var out []run
	diffRange(a, b, 0, 0, deadline, &out)
	return out
}

func diffRange(a, b []int, aOff, bOff int, deadline time.Time, out *[]run) {
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	if p > 0 {
		*out = append(*out, run{aOff, bOff, p})
	}
	a, b = a[p:], b[p:]
	aOff, bOff = aOff+p, bOff+p
	s := 0
	for s < len(a) && s < len(b) && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	tail := run{aOff + len(a) - s, bOff + len(b) - s, s}
	a, b = a[:len(a)-s], b[:len(b)-s]
	if len(a) > 0 && len(b) > 0 {
		if x, y, ok := bisect(a, b, deadline); ok {
			diffRange(a[:x], b[:y], aOff, bOff, deadline, out)
			diffRange(a[x:], b[y:], aOff+x, bOff+y, deadline, out)
		}
	}
	if s > 0 {
		*out = append(*out, tail)
	}
}

// bisect finds the middle snake of a and b in linear space.
func bisect(a, b []int, deadline time.Time) (int, int, bool) {
	n, m := len(a), len(b)
	maxD := (n + m + 1) / 2
	vOff := maxD
	vLen := 2*maxD + 2
	v1 := make([]int, vLen)
	v2 := make([]int, vLen)
	for i := range v1 {
		v1[i], v2[i] = -1, -1
	}
	v1[vOff+1], v2[vOff+1] = 0, 0
	delta := n - m
	front := delta%2 != 0
	k1start, k1end, k2start, k2end := 0, 0, 0, 0
	for d := 0; d < maxD; d++ {
		if d&15 == 15 && time.Now().After(deadline) {
			return 0, 0, false
		}
		for k1 := -d + k1start; k1 <= d-k1end; k1 += 2 {
			k1Off := vOff + k1
			var x1 int
			if k1 == -d || (k1 != d && v1[k1Off-1] < v1[k1Off+1]) {
				x1 = v1[k1Off+1]
			} else {
				x1 = v1[k1Off-1] + 1
			}
			y1 := x1 - k1
			for x1 < n && y1 < m && a[x1] == b[y1] {
				x1++
				y1++
			}
			v1[k1Off] = x1
			if x1 > n {
				k1end += 2
			} else if y1 > m {
				k1start += 2
			} else if front {
				k2Off := vOff + delta - k1
				if k2Off >= 0 && k2Off < vLen && v2[k2Off] != -1 && x1 >= n-v2[k2Off] {
					return x1, y1, true
				}
			}
		}
		for k2 := -d + k2start; k2 <= d-k2end; k2 += 2 {
			k2Off := vOff + k2
			var x2 int
			if k2 == -d || (k2 != d && v2[k2Off-1] < v2[k2Off+1]) {
				x2 = v2[k2Off+1]
			} else {
				x2 = v2[k2Off-1] + 1
			}
			y2 := x2 - k2
			for x2 < n && y2 < m && a[n-x2-1] == b[m-y2-1] {
				x2++
				y2++
			}
			v2[k2Off] = x2
			if x2 > n {
				k2end += 2
			} else if y2 > m {
				k2start += 2
			} else if !front {
				k1Off := vOff + delta - k2
				if k1Off >= 0 && k1Off < vLen && v1[k1Off] != -1 {
					x1 := v1[k1Off]
					y1 := vOff + x1 - k1Off
					if x1 >= n-x2 {
						return x1, y1, true
					}
				}
			}
		}
	}
	return 0, 0, false
}

// cleanupSemantic drops short equal runs that sit between larger edits on
// both sides, so unrelated rewrites do not get stitched together through
// coincidental shared characters. prefA and prefB hold cumulative token
// sizes (len = tokens+1).
func cleanupSemantic(runs []run, prefA, prefB []int) []run {
	if len(runs) < 3 {
		return runs
	}
	lenA, lenB := len(prefA)-1, len(prefB)-1
	sum := func(p []int, from, to int) int { return p[to] - p[from] }
	gap := func(rs []run, k int) (del, ins int) {
		// gap before rs[k] (k may equal len(rs) for the tail gap)
		a0, b0 := 0, 0
		if k > 0 {
			a0, b0 = rs[k-1].a+rs[k-1].n, rs[k-1].b+rs[k-1].n
		}
		a1, b1 := lenA, lenB
		if k < len(rs) {
			a1, b1 = rs[k].a, rs[k].b
		}
		return sum(prefA, a0, a1), sum(prefB, b0, b1)
	}
	for changed := true; changed; {
		changed = false
		for k := 1; k < len(runs)-1; k++ {
			r := runs[k]
			w := sum(prefA, r.a, r.a+r.n)
			d1, i1 := gap(runs, k)
			d2, i2 := gap(runs, k+1)
			if (d1 > 0 || i1 > 0) && (d2 > 0 || i2 > 0) && w <= max(d1, i1) && w <= max(d2, i2) {
				runs = append(runs[:k], runs[k+1:]...)
				changed = true
				k--
			}
		}
	}
	return runs
}

// chunk is one piece of a three-way comparison: either stable (all three
// sides equal) or a region that changed on at least one side.
type chunk struct {
	stable         bool
	o0, o1         int
	a0, a1, b0, b1 int
}

// diff3 splits base o into chunks against sides a and b, given each side's
// equal runs with o.
func diff3(nO, nA, nB int, runsA, runsB []run) []chunk {
	matchA := make([]int, nO)
	matchB := make([]int, nO)
	for i := range matchA {
		matchA[i], matchB[i] = -1, -1
	}
	for _, r := range runsA {
		for t := 0; t < r.n; t++ {
			matchA[r.a+t] = r.b + t
		}
	}
	for _, r := range runsB {
		for t := 0; t < r.n; t++ {
			matchB[r.a+t] = r.b + t
		}
	}
	var out []chunk
	i, j, k := 0, 0, 0
	for {
		s := i
		for i < nO && matchA[i] == j && matchB[i] == k {
			i, j, k = i+1, j+1, k+1
		}
		if i > s {
			out = append(out, chunk{stable: true, o0: s, o1: i, a0: j - (i - s), a1: j, b0: k - (i - s), b1: k})
		}
		o := i
		for o < nO && (matchA[o] < 0 || matchB[o] < 0) {
			o++
		}
		ja, kb := nA, nB
		if o < nO {
			ja, kb = matchA[o], matchB[o]
		}
		if o == i && ja == j && kb == k {
			if i >= nO {
				return out
			}
			continue
		}
		out = append(out, chunk{o0: i, o1: o, a0: j, a1: ja, b0: k, b1: kb})
		i, j, k = o, ja, kb
	}
}

func equalInts(x, y []int) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}
