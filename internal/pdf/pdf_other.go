//go:build !darwin

package pdf

func nativeSupported() bool {
	return false
}

func openNative(string) (Document, error) {
	return nil, ErrUnsupported
}
