//go:build !amd64 && !arm64

package nn

func charTile(w0, w1, w2, w3, b, h []float32, r, n, c int, z []float32) int {
	return charTile4(w0, w1, w2, w3, b, h, r, n, c, z)
}
