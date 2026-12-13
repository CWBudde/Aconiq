package tin

import "math/bits"

// maxExtentMM is the largest difference between two coordinates, per axis, that
// the integer arithmetic of this package takes: just under 1073.7 km.
//
// With L = 2^30 bounding every difference of two coordinates:
//
//   - orient subtracts two products below L^2 = 2^60, so int64 holds it. The
//     raster repeats the test for cell centres in half millimetres, where L is
//     2^31 and each product stays below 2^62. That is what sets the bound.
//   - inCircle adds three products of a squared distance (at most 2 L^2) and
//     twice the area of a triangle inside the square of side L (at most L^2).
//     6 L^4 is below 2^123, so an unsigned 128-bit sum holds it.
const maxExtentMM = 1<<30 - 1

// vertex is a position in whole millimetres relative to the surface's local
// origin. Both coordinates lie in [0, maxExtentMM].
type vertex struct{ x, y int64 }

// orient is twice the signed area of the triangle a, b, c: positive when c lies
// left of the line from a to b, zero when the three lie on one line. It is
// exact.
func orient(a, b, c vertex) int64 {
	return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
}

// inCircle reports whether d lies strictly inside the circle through a, b and
// c, which must be in counter-clockwise order. It is exact, so four cocircular
// vertices always answer false, whichever of them is asked about.
func inCircle(a, b, c, d vertex) bool {
	adx, ady := a.x-d.x, a.y-d.y
	bdx, bdy := b.x-d.x, b.y-d.y
	cdx, cdy := c.x-d.x, c.y-d.y

	// The sum of three products, gathered by sign: d is inside when the
	// positive part outweighs the negative one.
	var positive, negative uint128

	add := func(square, area int64) {
		if square < 0 {
			return // a sum of squares within the bound never is
		}

		if area >= 0 {
			positive.addProduct(uint64(square), uint64(area))
		} else {
			negative.addProduct(uint64(square), uint64(-area))
		}
	}

	add(adx*adx+ady*ady, bdx*cdy-bdy*cdx)
	add(bdx*bdx+bdy*bdy, cdx*ady-cdy*adx)
	add(cdx*cdx+cdy*cdy, adx*bdy-ady*bdx)

	return negative.less(positive)
}

// uint128 is an unsigned 128-bit accumulator.
type uint128 struct{ hi, lo uint64 }

func (u *uint128) addProduct(a, b uint64) {
	hi, lo := bits.Mul64(a, b)

	var carry uint64

	u.lo, carry = bits.Add64(u.lo, lo, 0)
	u.hi, _ = bits.Add64(u.hi, hi, carry)
}

func (u *uint128) less(v uint128) bool {
	return u.hi < v.hi || (u.hi == v.hi && u.lo < v.lo)
}
