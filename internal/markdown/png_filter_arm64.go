package markdown

func init() { filterBGRA16 = filterBGRA16NEON }

//go:noescape
func filterBGRA16NEON(row *byte, groups int)
