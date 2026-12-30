//go:build !darwin

package files

func searchFileAttrs(string) (size, modified int64, hidden, ok bool) {
	return 0, 0, false, false
}
