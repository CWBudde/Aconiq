package schall03_test

import (
	"fmt"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// benchStreet is a track along y = 0 with rows of reflecting houses on both
// sides of it, houses of them in all, each widthM × depthM × heightM: four
// walls and four panels a house, as the CLI extracts them.
func benchStreet(houses int, widthM, depthM, heightM float64) ([]schall03.ReflectingWall, []schall03.BarrierSegment) {
	const perRow = 10

	var (
		walls  []schall03.ReflectingWall
		panels []schall03.BarrierSegment
	)

	for i := range houses {
		row := i / perRow
		x := (float64(i%perRow) - perRow/2) * (widthM + 6)
		y := 15 + float64(row/2)*(depthM+20)

		if row%2 > 0 {
			y = -y - depthM
		}

		ring := []geo.Point2D{{X: x, Y: y}, {X: x + widthM, Y: y}, {X: x + widthM, Y: y + depthM}, {X: x, Y: y + depthM}}
		id := fmt.Sprintf("house-%d", i)

		for k, a := range ring {
			b := ring[(k+1)%len(ring)]
			walls = append(walls, schall03.ReflectingWall{
				A: a, B: b, HeightM: heightM, Surface: schall03.WallSurfaceBuilding,
				ObstacleID: id, BuildingRef: id, InteriorSide: geo.RingInteriorSide(ring),
			})
			panels = append(panels, schall03.BarrierSegment{A: a, B: b, TopHeightM: heightM, ObstacleID: id, BuildingRef: id})
		}
	}

	return walls, panels
}

// BenchmarkReflectedLevel is one receiver beside 600 m of track, in front of the
// first row: the search for reflection paths and, with barriers, the shielding
// of every path found. The houses of 12 m × 10 m × 10 m are the common case,
// which Gl. 27 lets reflect nearby only; those of 40 m × 20 m × 20 m reflect
// far, over many more walls.
func BenchmarkReflectedLevel(b *testing.B) {
	for _, c := range []struct {
		name                   string
		houses                 int
		widthM, depthM, height float64
	}{
		{"walls=4", 1, 12, 10, 10},
		{"walls=320", 80, 12, 10, 10},
		{"walls=320,large", 80, 40, 20, 20},
	} {
		walls, panels := benchStreet(c.houses, c.widthM, c.depthM, c.height)

		for _, shielded := range []bool{false, true} {
			name, barriers := c.name+"/open", []schall03.BarrierSegment(nil)
			if shielded {
				name, barriers = c.name+"/shielded", panels
			}

			b.Run(name, func(b *testing.B) {
				op, err := schall03.NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
				if err != nil {
					b.Fatal(err)
				}

				scene := schall03.NormativeScene{
					Segments: []schall03.TrackSegment{{
						ID:              "track",
						TrackCenterline: []geo.Point2D{{X: -300}, {X: 300}},
						StreckeMaxKPH:   250,
						Operations:      []schall03.TrainOperation{*op},
					}},
					Walls: walls, Barriers: barriers,
				}
				receiver := schall03.ReceiverInput{ID: "r", Point: geo.Point2D{X: 3, Y: 12}, HeightM: 4}

				b.ReportAllocs()

				for b.Loop() {
					_, err := schall03.ComputeNormativeReceiverLevelsForScene(receiver, scene)
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkShieldedDirectLevel is one receiver beside 600 m of track without
// reflections, behind what most shields a track: a noise barrier of one panel
// and of many, and rows of houses, of which a path crosses several and goes
// round all of them.
func BenchmarkShieldedDirectLevel(b *testing.B) {
	barrier := func(panels int) []schall03.BarrierSegment {
		out := make([]schall03.BarrierSegment, 0, panels)
		step := 600 / float64(panels)

		for i := range panels {
			x := -300 + float64(i)*step
			out = append(out, schall03.BarrierSegment{
				A: geo.Point2D{X: x, Y: 5}, B: geo.Point2D{X: x + step, Y: 5}, TopHeightM: 3, ObstacleID: "barrier",
			})
		}

		return out
	}

	_, houses := benchStreet(80, 12, 10, 10)

	for _, c := range []struct {
		name     string
		barriers []schall03.BarrierSegment
		y        float64
	}{
		{"barrier", barrier(1), 50},
		{"barrier,panels=200", barrier(200), 50},
		{"houses=80", houses, 140},
		{"houses=80,barrier", append(barrier(1), houses...), 140},
	} {
		b.Run(c.name, func(b *testing.B) {
			op, err := schall03.NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
			if err != nil {
				b.Fatal(err)
			}

			scene := schall03.NormativeScene{
				Segments: []schall03.TrackSegment{{
					ID:              "track",
					TrackCenterline: []geo.Point2D{{X: -300}, {X: 300}},
					StreckeMaxKPH:   250,
					Operations:      []schall03.TrainOperation{*op},
				}},
				Barriers: c.barriers,
			}
			receiver := schall03.ReceiverInput{ID: "r", Point: geo.Point2D{X: 3, Y: c.y}, HeightM: 4}

			b.ReportAllocs()

			for b.Loop() {
				_, err := schall03.ComputeNormativeReceiverLevelsForScene(receiver, scene)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
