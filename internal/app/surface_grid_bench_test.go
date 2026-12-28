package app

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// CGO_ENABLED=0 go test ./internal/app -run '^$' -bench BenchmarkOfficeGrid -benchmem
// Measure actions on an open grid. Parsing and workbook I/O are outside the timer.
func BenchmarkOfficeGrid(b *testing.B) {
	const rows = 100_000
	var input strings.Builder
	for i := range rows {
		name := "常规订单"
		switch {
		case i%100 == 0:
			name = "秋季订单"
		case i%50 == 0:
			name = "秋季订货"
		case i%10 == 0:
			name = "秋季新品"
		case i%5 == 0:
			name = "秋冬新品"
		}
		fmt.Fprintf(&input, "%d,%s,%d,已审核,线上\n", i, name, i*7919%rows)
	}
	for _, format := range []string{"CSV", "XLSX"} {
		g := parseDelimitedSheet(input.String(), ',')
		if format == "XLSX" {
			g.display = make(map[csvPoint]string, rows)
			for i := range rows {
				g.rows[i][2] = "=MOD(A" + strconv.Itoa(i+1) + "*7919,100000)"
				g.display[csvPoint{i, 2}] = strconv.Itoa(i * 7919 % rows)
			}
		}
		g.arrange()
		b.Run(format+"/Find", func(b *testing.B) {
			for b.Loop() {
				var f csvFind
				for _, step := range [...]struct {
					query  string
					stride int
				}{{"秋", 5}, {"秋季", 10}, {"秋季订", 50}, {"秋季订单", 100}} {
					f.query = step.query
					f.scan(g)
					if len(f.matches) != rows/step.stride || f.matches[len(f.matches)-1] != (csvPoint{rows - step.stride, 1}) {
						b.Fatal("unexpected matches", step.query, len(f.matches))
					}
				}
			}
		})
		b.Run(format+"/Sort", func(b *testing.B) {
			g.sort.Column = "2"
			for b.Loop() {
				g.sort.Descending = !g.sort.Descending
				g.arrange()
				first, last := "0", strconv.Itoa(rows-1)
				if g.sort.Descending {
					first, last = last, first
				}
				if g.displayValue(g.order[0], 2) != first || g.displayValue(g.order[rows-1], 2) != last {
					b.Fatal("unexpected sort order")
				}
			}
		})
	}
}
