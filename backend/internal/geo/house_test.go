package geo_test

import (
	"math"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// Which last legs reach a receiver on the south facade of a 10 m house, turned
// every way and moved to UTM coordinates, where rounding alone puts the
// receiver a nanometre in front of its facade or behind it (PLAN.md §1.9).
func TestHouseEndsPath(t *testing.T) {
	t.Parallel()

	for _, degrees := range []float64{0, 16.26, 30, 90, 137, 180, 270} {
		for _, origin := range []geo.Point2D{{}, {X: 550025.536, Y: 5800007.448}} {
			sin, cos := math.Sincos(degrees * math.Pi / 180)
			turn := func(x, y float64) geo.Point2D {
				return geo.Point2D{
					X: origin.X + float64(x*cos) - float64(y*sin),
					Y: origin.Y + float64(x*sin) + float64(y*cos),
				}
			}
			house := func(parts ...[2]float64) *geo.House {
				h := new(geo.House)

				for i, x := range parts {
					ring := []geo.Point2D{turn(x[0], 0), turn(x[1], 0), turn(x[1], 10), turn(x[0], 10)}
					for k, a := range ring {
						h.AddWall(string(rune('a'+i)), a, ring[(k+1)%len(ring)])
					}
				}

				return h
			}

			whole, parts := house([2]float64{-5, 5}), house([2]float64{-5, 0}, [2]float64{0, 5})
			facade := &geo.FacadeKey{BuildingRef: "house", From: turn(-5, 0), To: turn(5, 0)}

			for name, tc := range map[string]struct {
				house            *geo.House
				bounce, receiver geo.Point2D
				want             bool
			}{
				"from across the street":                 {whole, turn(0, -20), turn(0, 0), true},
				"the same, a nanometre behind":           {whole, turn(0, -20), turn(0, 1e-9), true},
				"the same, a centimetre behind":          {whole, turn(0, -20), turn(0, 0.01), true},
				"slanted":                                {whole, turn(17, -20), turn(2, 0), true},
				"slanted, a nanometre behind":            {whole, turn(17, -20), turn(2, 1e-9), true},
				"slanted, a centimetre behind":           {whole, turn(17, -20), turn(2, 0.01), true},
				"along the own facade":                   {whole, turn(-10, 0), turn(0, 0), true},
				"along it the other way":                 {whole, turn(10, 0), turn(0, 0), true},
				"along both parts' facades":              {parts, turn(-10, 0), turn(4, 0), true},
				"along the flank to the corner":          {whole, turn(5, -10), turn(5, 0), true},
				"through the house":                      {whole, turn(1, 15), turn(0, 0), false},
				"through it, a nanometre in front":       {whole, turn(1, 15), turn(0, -1e-9), false},
				"through it, a centimetre behind":        {whole, turn(1, 15), turn(0, 0.01), false},
				"off its party wall, from inside":        {whole, turn(5, 4), turn(0, 0), false},
				"along the seam of its parts":            {parts, turn(0, 15), turn(0, 0), false},
				"a bounce at the receiver, on the flank": {whole, turn(-5, 0), turn(-5, 0), false},
				"no house":                               {new(geo.House), turn(1, 15), turn(0, 0), true},
			} {
				if got := tc.house.EndsPath(tc.bounce, tc.receiver, facade); got != tc.want {
					t.Errorf("turned %v° at %v, %s: ends the path = %v, want %v", degrees, origin, name, got, tc.want)
				}
			}
		}
	}
}
