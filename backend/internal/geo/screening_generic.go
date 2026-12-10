//go:build !arm64

package geo

// nearestEdgeCrossing is nearestEdgeCrossingGo where no vector kernel exists.
func nearestEdgeCrossing(x, y, dx, dy []float64, p1 Point2D, dx1, dy1 float64) (float64, int) {
	return nearestEdgeCrossingGo(x, y, dx, dy, p1, dx1, dy1)
}
