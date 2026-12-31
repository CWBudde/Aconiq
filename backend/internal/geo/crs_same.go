package geo

import "slices"

// sameCoordinates groups the EPSG codes under which a place has the same easting
// and northing here, or the same longitude and latitude, to within 0.1 mm. It is
// the one place that says so. Two differences between codes are none in this
// project:
//
//   - The datum, between ETRS89 and WGS84. The transforms take the two for one
//     datum on two ellipsoids, GRS80 and WGS84, whose semi-minor axes differ by
//     0.1 mm. That moves a latitude by up to 0.1 mm. In UTM it moves a northing
//     by up to 0.026 mm between 47 and 55.5 degrees north, and an easting by up
//     to 0.0025 mm.
//   - The axis order, because coordinates are stored easting first, in a GeoTIFF
//     as in GeoJSON, whatever order the code is defined with. EPSG:3043-3046 are
//     25831-25834 with the northing first, EPSG:5676-5679 are 31466-31469 with
//     the easting first (EPSG registry, https://epsg.io/3044 and
//     https://epsg.io/5677).
//
// EPSG:4647 is no member although it is UTM zone 32N too: its eastings carry the
// zone number, so a raster in it lies 32000 km from one in EPSG:25832.
//
// In each group the supported code of this project's own datum comes first,
// because SupportedEPSGWithCoordinatesOf answers in this order.
var sameCoordinates = [][]int{
	{25831, 32631, 3043},
	{25832, 32632, 3044},
	{25833, 32633, 3045},
	{25834, 32634, 3046},
	{31466, 5676},
	{31467, 5677},
	{31468, 5678},
	{31469, 5679},
	{4258, 4326},
}

// SameCoordinates reports whether two EPSG codes give every place the same
// coordinates here to within 0.1 mm, so that data in the one is data in the
// other. 0, which is no EPSG code, is the same as nothing.
func SameCoordinates(a, b int) bool {
	if a == b {
		return a != 0
	}

	return slices.Contains(withCoordinatesOf(a), b)
}

// SupportedEPSGWithCoordinatesOf returns the codes this build can transform and
// whose coordinates are those of code, the best one to stand for it first: code
// itself when it is one of them. It is empty when there is none.
func SupportedEPSGWithCoordinatesOf(code int) []int {
	codes := make([]int, 0, 2)
	if IsSupportedEPSG(code) {
		codes = append(codes, code)
	}

	for _, other := range withCoordinatesOf(code) {
		if other != code && IsSupportedEPSG(other) {
			codes = append(codes, other)
		}
	}

	return codes
}

// withCoordinatesOf returns the group a code is in, nil when it is in none.
func withCoordinatesOf(code int) []int {
	for _, group := range sameCoordinates {
		if slices.Contains(group, code) {
			return group
		}
	}

	return nil
}
