package modules

import (
	"errors"
	"math"
	"strings"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/numeric"
	"github.com/aconiq/backend/internal/wasmkernel"
)

// bowlTerrain is a DTM whose ground is curved, so the elevation at the centre
// of a receiver set differs from the mean of the receivers' own elevations: a
// linear surface would make the two equal and could not tell the rules apart.
// It has no height inside holeRadius of hole, which is the gap a DTM with a
// missing tile, or a receiver set reaching past its edge, leaves under the
// centre.
type bowlTerrain struct {
	hole       geo.Point2D
	holeRadius float64
}

func (b bowlTerrain) ElevationAt(x, y float64) (float64, bool) {
	if math.Hypot(x-b.hole.X, y-b.hole.Y) < b.holeRadius {
		return 0, false
	}

	return 400 + x*x/1000 + y/7, true
}

func (bowlTerrain) Bounds() [4]float64 { return [4]float64{-1000, -1000, 1000, 1000} }

func (b bowlTerrain) Info() terrain.Info {
	return terrain.Info{Bounds: b.Bounds(), PixelSize: [2]float64{1, 1}, GridSize: [2]int{2000, 2000}}
}

// rls19TerrainReceivers are three receivers whose centroid is (100, 100).
func rls19TerrainReceivers() []geo.PointReceiver {
	return []geo.PointReceiver{
		{ID: "R1", Point: geo.Point2D{X: 0, Y: 0}, HeightM: 4},
		{ID: "R2", Point: geo.Point2D{X: 300, Y: 0}, HeightM: 4},
		{ID: "R3", Point: geo.Point2D{X: 0, Y: 300}, HeightM: 4},
	}
}

// A run whose centre has a height keeps it, to the bit: the mean of the
// receivers is the fallback for a centre without one, not a new rule for
// every terrain run.
func TestRLS19ReceiverGroundKeepsTheCentreWhereItHasAHeight(t *testing.T) {
	t.Parallel()

	model := bowlTerrain{hole: geo.Point2D{X: 900, Y: 900}, holeRadius: 1}
	receivers := rls19TerrainReceivers()

	ground, err := rls19ReceiverGround(receivers, model)
	if err != nil {
		t.Fatalf("rls19ReceiverGround: %v", err)
	}

	want, _ := model.ElevationAt(100, 100)
	if math.Float64bits(ground.z) != math.Float64bits(want) {
		t.Errorf("ground = %v, want the centre's %v", ground.z, want)
	}

	if !ground.atCentre {
		t.Error("the ground was not read at the centre although the centre has a height")
	}
}

// A centre the DTM has no height at no longer reads as sea level: the
// receivers stand on the mean of those that have a height, summed in receiver
// order as Schall 03 sums them, and the count is reported for the run log.
func TestRLS19ReceiverGroundFallsBackToTheMeanOfTheReceiversWithAHeight(t *testing.T) {
	t.Parallel()

	// A hole over the centre that also swallows R1 at the origin.
	model := bowlTerrain{hole: geo.Point2D{X: 60, Y: 60}, holeRadius: 120}
	receivers := rls19TerrainReceivers()

	ground, err := rls19ReceiverGround(receivers, model)
	if err != nil {
		t.Fatalf("rls19ReceiverGround: %v", err)
	}

	var sum numeric.CompensatedSum

	for _, receiver := range receivers[1:] {
		z, ok := model.ElevationAt(receiver.Point.X, receiver.Point.Y)
		if !ok {
			t.Fatalf("receiver %s must have a height for this test", receiver.ID)
		}

		sum.Add(z)
	}

	want := sum.Sum() / 2

	if math.Float64bits(ground.z) != math.Float64bits(want) {
		t.Errorf("ground = %v, want the mean of the two receivers with a height, %v", ground.z, want)
	}

	if ground.atCentre {
		t.Error("the ground claims the centre although the centre has no height")
	}

	if ground.sampled != 2 {
		t.Errorf("sampled = %d, want 2", ground.sampled)
	}

	if ground.z < 400 {
		t.Errorf("ground = %v, below the site; the miss was read as sea level", ground.z)
	}
}

// A DTM with no height at the centre nor at any receiver leaves the run with
// nothing to stand the receivers on. It is refused as a user error, in the
// words Schall 03 refuses the same DTM with.
func TestRLS19ReceiverGroundRefusesATerrainThatCoversNoReceiver(t *testing.T) {
	t.Parallel()

	model := bowlTerrain{hole: geo.Point2D{X: 100, Y: 100}, holeRadius: 1000}

	_, err := rls19ReceiverGround(rls19TerrainReceivers(), model)
	if err == nil {
		t.Fatal("a DTM covering neither the centre nor any receiver was accepted")
	}

	var appErr *domainerrors.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("error is not an AppError: %v", err)
	}

	if appErr.Kind != domainerrors.KindUserInput {
		t.Errorf("error kind = %q, want %q", appErr.Kind, domainerrors.KindUserInput)
	}

	for _, want := range []string{"covers none of the 3 receivers", "RLS-19", "CRS", "aconiq import --terrain"} {
		if !strings.Contains(appErr.Error(), want) {
			t.Errorf("the refusal does not mention %q:\n%v", want, appErr)
		}
	}
}

// No terrain, no receivers: nothing to read, nothing to refuse.
func TestRLS19ReceiverGroundWithoutTerrainOrReceiversIsZero(t *testing.T) {
	t.Parallel()

	for name, ground := range map[string]func() (rls19ReceiverGroundZ, error){
		"no terrain":   func() (rls19ReceiverGroundZ, error) { return rls19ReceiverGround(rls19TerrainReceivers(), nil) },
		"no receivers": func() (rls19ReceiverGroundZ, error) { return rls19ReceiverGround(nil, bowlTerrain{}) },
	} {
		got, err := ground()
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}

		if got.z != 0 {
			t.Errorf("%s: ground = %v, want 0", name, got.z)
		}
	}
}

// The two targets have to agree: the browser computes the same model as
// `aconiq run`, so the ground both stand the receivers on is the same float,
// and a DTM one refuses the other refuses with the same sentence.
func TestRLS19ReceiverGroundMatchesTheKernel(t *testing.T) {
	t.Parallel()

	receivers := rls19TerrainReceivers()

	for name, model := range map[string]bowlTerrain{
		"centre":   {hole: geo.Point2D{X: 900, Y: 900}, holeRadius: 1},
		"fallback": {hole: geo.Point2D{X: 60, Y: 60}, holeRadius: 120},
	} {
		cli, err := rls19ReceiverGround(receivers, model)
		if err != nil {
			t.Fatalf("%s: cli: %v", name, err)
		}

		kernel, err := wasmkernel.TerrainAtGridCenter(model, receivers)
		if err != nil {
			t.Fatalf("%s: kernel: %v", name, err)
		}

		if math.Float64bits(cli.z) != math.Float64bits(kernel) {
			t.Errorf("%s: cli ground %v, kernel ground %v", name, cli.z, kernel)
		}
	}

	none := bowlTerrain{hole: geo.Point2D{X: 100, Y: 100}, holeRadius: 1000}

	_, cliErr := rls19ReceiverGround(receivers, none)
	_, kernelErr := wasmkernel.TerrainAtGridCenter(none, receivers)

	if cliErr == nil || kernelErr == nil {
		t.Fatalf("a DTM covering no receiver must be refused by both: cli %v, kernel %v", cliErr, kernelErr)
	}

	// The diagnosis is shared; only the remedy names each target's own way of
	// loading a DTM.
	cliMessage := cliErr.Error()
	kernelMessage := kernelErr.Error()

	from, to := strings.Index(kernelMessage, "covers none"), strings.Index(kernelMessage, "Check that")
	if from < 0 || to < from {
		t.Fatalf("the kernel's refusal has changed shape: %s", kernelMessage)
	}

	diagnosis := kernelMessage[from:to]

	if !strings.Contains(cliMessage, diagnosis) {
		t.Errorf("the two targets refuse in different words:\ncli:    %s\nkernel: %s", cliMessage, kernelMessage)
	}
}

// nanTerrain answers NaN as a height inside nanRadius of nan, as a DTM that
// marks its gaps with NaN but carries no nodata tag does, and no height at all
// inside holeRadius of hole.
type nanTerrain struct {
	bowlTerrain

	nan       geo.Point2D
	nanRadius float64
}

func (n nanTerrain) ElevationAt(x, y float64) (float64, bool) {
	if math.Hypot(x-n.nan.X, y-n.nan.Y) < n.nanRadius {
		return math.NaN(), true
	}

	return n.bowlTerrain.ElevationAt(x, y)
}

// A NaN the terrain answers as a height is not a height: under the centre it
// sends the run to the fallback, and under a receiver it is left out of the
// mean, on both targets, rather than making the whole ground NaN.
func TestRLS19ReceiverGroundLeavesANaNHeightOut(t *testing.T) {
	t.Parallel()

	receivers := rls19TerrainReceivers()
	bowl := bowlTerrain{hole: geo.Point2D{X: 900, Y: 900}, holeRadius: 1}

	for name, model := range map[string]nanTerrain{
		"nan under a receiver": {
			bowlTerrain: bowlTerrain{hole: geo.Point2D{X: 100, Y: 100}, holeRadius: 10},
			nan:         geo.Point2D{X: 300, Y: 0}, nanRadius: 1,
		},
		"nan under the centre": {
			bowlTerrain: bowl,
			nan:         geo.Point2D{X: 100, Y: 100}, nanRadius: 1,
		},
	} {
		ground, err := rls19ReceiverGround(receivers, model)
		if err != nil {
			t.Fatalf("%s: rls19ReceiverGround: %v", name, err)
		}

		if math.IsNaN(ground.z) || math.IsInf(ground.z, 0) || ground.z < 400 {
			t.Errorf("%s: ground = %v, want a finite height on the site", name, ground.z)
		}

		if ground.atCentre {
			t.Errorf("%s: the ground claims a centre that has no finite height", name)
		}

		kernel, err := wasmkernel.TerrainAtGridCenter(model, receivers)
		if err != nil {
			t.Fatalf("%s: kernel: %v", name, err)
		}

		if math.Float64bits(ground.z) != math.Float64bits(kernel) {
			t.Errorf("%s: cli ground %v, kernel ground %v", name, ground.z, kernel)
		}
	}
}
