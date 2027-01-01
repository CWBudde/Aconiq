package modules

import (
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/qa/golden"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
)

// The cross-target parity contract.
//
// testdata/parity/*.geojson and their goldens are read from *two* trees: this
// test writes them, and frontend/src/api/browser-parity.test.ts reads them to
// check that browser mode builds the same scene out of the same model. Moving,
// renaming or reshaping anything under testdata/parity/ breaks that test, which
// no Go tool will tell you about — grep the frontend before you do.
//
// What this file pins is deliberately narrow: the levels the *CLI* computes from
// a GeoJSON model, by running the CLI's own unexported extraction rather than a
// paraphrase of it. That is why it lives in this package at all. Normative
// evidence is the acceptance suite's job (internal/qa/acceptance); these
// goldens answer "do both targets read the same model the same way".
//
// The fixtures cover what a name-level parity suite cannot see, and every
// defect they encode was real:
//
//   - road_building_barrier carries a MultiPolygon building, which the browser
//     dropped whole until the pr-fix round on PR #19;
//   - parking_building carries a Parkplatz polygon *with a hole*, which reaches
//     the hole-aware geo.PolygonCentroid from the same round, plus a facade so
//     the Nr. 3.6 mirrored paths are exercised;
//   - road_geographic is road_building_barrier's scene re-expressed in
//     EPSG:4326 over a site near Hannover, and it is the only fixture that can
//     see a target computing in degrees. Its coordinates are the metric
//     fixture's own offsets around ETRS89 / UTM 32N (550000, 5800000),
//     inverse-projected into WGS84 lon/lat. Projecting them forward reproduces
//     that shape to about a millimetre; the scene as a whole lands half a metre
//     from where it started, because the ETRS89↔WGS84 leg carries an
//     ellipsoidal height this pipeline does not, and that is a near-rigid shift
//     of everything at once rather than a change to any distance in the model.
//     A target that skipped the projection would instead read the whole scene
//     as 0.002 units across, put every propagation distance under the modules'
//     minimum-distance clamp, and report each receiver at the source's emission
//     level — which is what TestGeographicFixtureSeesTheDegreeDefect measures;
//   - road_elevated carries what the browser's own reader dropped until it was
//     replaced by this extraction: heights along a line, elevation_m, and the
//     building_height_m / street_width_m of the Mehrfachreflexionszuschlag;
//   - road_terrain lies on a hill, at heights above sea level, beside a DTM in a
//     third CRS: the model is in degrees, the run computes in UTM and the raster
//     is in Gauss-Krüger, so a target that queries it in the wrong one, or not
//     at all, computes other levels;
//   - road_directional carries a road whose rls19_directional_sources lie some
//     300 m from its own line, which the browser refused. The model's centre is
//     west of 12° E by its geometries and east of it by the directional lines
//     too, so a target that settles the zone over those computes in UTM 33N.
//     Its automatic grid is pinned beside it, in road_directional.grid.golden.json;
//   - road_lanes is enclosed by lines their lanes move: a two-lane road in the
//     north, a six-lane one in the east that reaches furthest at its bend, and
//     two directional lines with lane counts of their own in the south and the
//     west, around a Parkplatz. Browser mode laid its grid over the lines as
//     drawn, which is a column and a row less. Its grid is pinned beside it,
//     in road_lanes.grid.golden.json.
//
// Each fixture also carries `id` twice — at feature level and in properties —
// because the Go normalizer prefers the property while the frontend normalizer
// reads only the feature-level one. Without both, the two targets would name
// the same feature differently and no comparison would be possible.
//
// Regenerate with `just update-golden`.

// parityFixture is one fixture together with the project CRS it is authored in.
// The CRS is per fixture rather than a constant because the compute projection
// is part of what the two targets have to agree on: a fixture in degrees and a
// fixture in metres must both reach the kernel in metres, and only the fixture
// knows which of the two it is.
type parityFixture struct {
	name       string
	projectCRS string

	// terrainCRS is the CRS of the DTM in <name>.tif, empty without one. The CLI
	// takes a terrain in the project's CRS only; browser mode is told the CRS, so
	// the test wraps the raster as the run would, from the CRS it is in.
	terrainCRS string
}

// parityFixtures is the fixture set, named once so the Go tests and the
// frontend test cannot drift apart silently.
var parityFixtures = []parityFixture{
	{name: "road_building_barrier", projectCRS: "EPSG:25832"},
	{name: "parking_building", projectCRS: "EPSG:25832"},
	{name: "road_geographic", projectCRS: "EPSG:4326"},
	{name: "road_elevated", projectCRS: "EPSG:25832"},
	{name: "road_terrain", projectCRS: "EPSG:4326", terrainCRS: "EPSG:31467"},
	{name: "road_directional", projectCRS: "EPSG:4326"},
	{name: "road_lanes", projectCRS: "EPSG:4326"},
}

// parityRunParams is the parameter map both targets must be driven with. Every
// value is stated rather than defaulted: a default that differs between the CLI
// and the browser is exactly the kind of divergence this contract exists to
// catch, and it cannot be caught by a test that relies on one.
var parityRunParams = map[string]string{
	"surface_type":       "SMA",
	"speed_pkw_kph":      "100",
	"speed_lkw1_kph":     "80",
	"speed_lkw2_kph":     "70",
	"speed_krad_kph":     "100",
	"gradient_percent":   "0",
	"traffic_day_pkw":    "900",
	"traffic_day_lkw1":   "40",
	"traffic_day_lkw2":   "60",
	"traffic_day_krad":   "10",
	"traffic_night_pkw":  "200",
	"traffic_night_lkw1": "10",
	"traffic_night_lkw2": "20",
	"traffic_night_krad": "2",
	"segment_length_m":   "5",
	// Explicitly fixed. The parity goldens are the reference both targets are
	// measured against, so they hold the mode whose numbers predate the
	// parameter; distance_scaled has convergence tests of its own.
	"segment_length_mode": string(rls19road.SegmentLengthFixed),
	"min_distance_m":      "3",
	"receiver_height_m":   "4",
	"grid_resolution_m":   "10",
	"grid_padding_m":      "50",
}

// parityReceiverSnapshot mirrors rls19_test20.ReceiverSnapshot rather than
// inventing a second shape, so the frontend has one snapshot format to read.
type parityReceiverSnapshot struct {
	ID      string  `json:"id"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	HeightM float64 `json:"height_m"`
	LrDay   float64 `json:"lr_day"`
	LrNight float64 `json:"lr_night"`
}

type paritySnapshotFile struct {
	Receivers []parityReceiverSnapshot `json:"receivers"`
}

// parityScene is one fixture read into the pieces ComputeReceiverOutputs takes,
// so a test can drop one of them and see whether it was doing anything.
type parityScene struct {
	roadSources []rls19road.RoadSource
	barriers    []rls19road.Barrier
	receivers   []geo.PointReceiver
	config      rls19road.PropagationConfig
	projection  Projection
}

func TestParityFixturesMatchTheirGoldens(t *testing.T) {
	t.Parallel()

	for _, fixture := range parityFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()

			snapshot := snapshotFromOutputs(loadParityScene(t, fixture).compute(t))

			if len(snapshot.Receivers) == 0 {
				t.Fatal("fixture produced no receiver outputs")
			}

			golden.AssertJSONSnapshot(t,
				filepath.Join("testdata", "parity", fixture.name+".golden.json"), snapshot)
		})
	}
}

// loadParityScene runs the same sequence runRLS19RoadModule does, with receivers
// taken from the model (the `custom` receiver mode) so the browser can be
// pointed at the same points in the same order.
//
// ResolveComputeModel is part of that sequence and was missing here: this
// helper used to load every fixture as EPSG:25832 and hand the model straight
// to extraction. That was harmless while both fixtures were metric and would
// have been silently wrong the moment one was not — the geographic fixture
// would have pinned a golden of the defect rather than of the fix.
func loadParityScene(t *testing.T, fixture parityFixture) parityScene {
	t.Helper()

	modelPath := filepath.Join("testdata", "parity", fixture.name+".geojson")

	loaded := loadParityModel(t, modelPath, fixture.projectCRS)

	model, projection, err := ResolveComputeModel(loaded, fixture.projectCRS)
	if err != nil {
		t.Fatalf("resolve compute model for %s: %v", modelPath, err)
	}

	scene, err := ExtractRLS19RoadScene(model, parityRunParams, []string{"line", "area"}, discardLog{})
	if err != nil {
		t.Fatalf("extract scene: %v", err)
	}

	receivers, err := ExplicitReceivers(model)
	if err != nil {
		t.Fatalf("extract receivers: %v", err)
	}

	config, err := rls19RoadPropagationConfig(scene.Config, Input{
		Log: discardLog{}, Terrain: loadParityTerrain(t, fixture, projection.ComputeCRS),
	}, receivers)
	if err != nil {
		t.Fatalf("resolve the receivers' ground: %v", err)
	}

	return parityScene{
		roadSources: scene.Sources,
		barriers:    scene.Barriers,
		receivers:   receivers,
		config:      config,
		projection:  projection,
	}
}

// loadParityTerrain reads the DTM beside a fixture, or nil when it has none.
func loadParityTerrain(t *testing.T, fixture parityFixture, computeCRS string) terrain.Model {
	t.Helper()

	if fixture.terrainCRS == "" {
		return nil
	}

	stored, err := terrain.Load(filepath.Join("testdata", "parity", fixture.name+".tif"))
	if err != nil {
		t.Fatal(err)
	}

	model, err := terrain.InComputeCRS(stored, fixture.terrainCRS, computeCRS)
	if err != nil {
		t.Fatal(err)
	}

	return model
}

// loadParityModel reads a fixture as run.LoadValidatedModel reads a project's
// model: normalized, and refused if it does not validate.
func loadParityModel(t *testing.T, path string, projectCRS string) modelgeojson.Model {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	model, err := modelgeojson.Normalize(payload, projectCRS, path)
	if err != nil {
		t.Fatalf("normalize %s: %v", path, err)
	}

	report := modelgeojson.Validate(model)
	if report.ErrorCount() > 0 {
		t.Fatalf("%s does not validate: %+v", path, report.Errors)
	}

	return model
}

// parityFixtureNamed looks a fixture up by name, so the tests below can reach
// one without restating its project CRS — which would be a second place to get
// it wrong.
func parityFixtureNamed(t *testing.T, name string) parityFixture {
	t.Helper()

	for _, fixture := range parityFixtures {
		if fixture.name == name {
			return fixture
		}
	}

	t.Fatalf("no parity fixture named %q", name)

	return parityFixture{}
}

func loadParitySceneNamed(t *testing.T, name string) parityScene {
	t.Helper()

	return loadParityScene(t, parityFixtureNamed(t, name))
}

func (scene parityScene) compute(t *testing.T) []rls19road.ReceiverOutput {
	t.Helper()

	outputs, err := rls19road.ComputeReceiverOutputs(
		scene.receivers, scene.roadSources, scene.barriers, scene.config,
	)
	if err != nil {
		t.Fatalf("compute receiver outputs: %v", err)
	}

	return outputs
}

func snapshotFromOutputs(outputs []rls19road.ReceiverOutput) paritySnapshotFile {
	snapshot := paritySnapshotFile{Receivers: make([]parityReceiverSnapshot, 0, len(outputs))}
	for _, output := range outputs {
		snapshot.Receivers = append(snapshot.Receivers, parityReceiverSnapshot{
			ID:      output.Receiver.ID,
			X:       parityRound6(output.Receiver.Point.X),
			Y:       parityRound6(output.Receiver.Point.Y),
			HeightM: parityRound6(output.Receiver.HeightM),
			LrDay:   parityRound6(output.Indicators.LrDay),
			LrNight: parityRound6(output.Indicators.LrNight),
		})
	}

	return snapshot
}

func parityRound6(value float64) float64 {
	return math.Round(value*1e6) / 1e6
}

// TestParityFixturesReachTheScenesTheyClaim keeps the fixtures from quietly
// degrading into plain road models. A MultiPolygon building that stopped
// producing two barriers, or a Parkplatz that stopped being extracted, would
// still produce a golden — just a golden of the wrong scene, against which the
// browser could agree perfectly while both were wrong.
func TestParityFixturesReachTheScenesTheyClaim(t *testing.T) {
	t.Parallel()

	road := loadParitySceneNamed(t, "road_building_barrier")

	if len(road.roadSources) != 2 {
		t.Errorf("extracted %d road sources, want 2", len(road.roadSources))
	}

	// One MultiPolygon feature, two parts, two buildings.
	if len(road.config.Buildings) != 2 {
		t.Errorf("MultiPolygon building expanded to %d buildings, want 2",
			len(road.config.Buildings))
	}

	parking := loadParitySceneNamed(t, "parking_building")

	if len(parking.config.ParkingSources) != 2 {
		t.Fatalf("extracted %d Parkplatz sources, want 2",
			len(parking.config.ParkingSources))
	}

	// The Rastanlage ring has a courtyard, so its area is the exterior less the
	// hole: 100 x 50 − 30 x 20 = 4400 m². A centroid-and-area pair that ignored
	// the hole would report 5000.
	//
	// The courtyard is deliberately off-centre. AreaM2 is validated but never
	// enters the level — only the centroid does — so a hole centred inside the
	// lot would subtract area while moving nothing a receiver could hear, and
	// the browser-side parity test would not be able to see it at all.
	const wantAreaM2 = 4400.0

	if math.Abs(parking.config.ParkingSources[0].AreaM2-wantAreaM2) > 1e-6 {
		t.Errorf("Parkplatz area = %.6f m², want %.6f — the hole is not being subtracted",
			parking.config.ParkingSources[0].AreaM2, wantAreaM2)
	}
}

// TestParityFixtureScenesAreLoadBearing removes one scene element at a time and
// requires the level to move. A fixture whose barrier shields nothing and whose
// buildings reflect nothing still produces a stable golden the browser can
// match — and proves nothing about either target reading them.
func TestParityFixtureScenesAreLoadBearing(t *testing.T) {
	t.Parallel()

	road := loadParitySceneNamed(t, "road_building_barrier")
	roadBase := levelsByID(road.compute(t))

	withoutBarriers := road
	withoutBarriers.barriers = nil
	assertEveryLevelMoves(t, "barriers", roadBase, levelsByID(withoutBarriers.compute(t)))

	withoutBuildings := road
	withoutBuildings.config.Buildings = nil
	assertEveryLevelMoves(t, "buildings", roadBase, levelsByID(withoutBuildings.compute(t)))

	parking := loadParitySceneNamed(t, "parking_building")
	parkingBase := levelsByID(parking.compute(t))

	// Removing the Parkplätze leaves that fixture with no source of any kind,
	// and PR #19's refusal of the quiet zeros is what answers: a scene with
	// nothing in it must not compute a level. That refusal is the strongest
	// available statement that the lots are the only thing feeding these
	// receivers.
	withoutParking := parking
	withoutParking.config.ParkingSources = nil

	_, err := rls19road.ComputeReceiverOutputs(
		withoutParking.receivers, withoutParking.roadSources,
		withoutParking.barriers, withoutParking.config,
	)
	if err == nil {
		t.Error("a scene with neither road nor Parkplatz sources computed a level")
	}

	withoutFacade := parking
	withoutFacade.config.Buildings = nil
	assertEveryLevelMoves(t, "facade", parkingBase, levelsByID(withoutFacade.compute(t)))

	elevated := loadParitySceneNamed(t, "road_elevated")
	elevatedBase := levelsByID(elevated.compute(t))

	for name, drop := range map[string]func(*rls19road.RoadSource){
		"elevations":              func(source *rls19road.RoadSource) { source.CenterlineElevations = nil },
		"multiple-reflection gap": func(source *rls19road.RoadSource) { source.BuildingHeightM, source.StreetWidthM = 0, 0 },
	} {
		flattened := elevated
		flattened.roadSources = slices.Clone(elevated.roadSources)

		for i := range flattened.roadSources {
			drop(&flattened.roadSources[i])
		}

		assertEveryLevelMoves(t, name, elevatedBase, levelsByID(flattened.compute(t)))
	}

	hilly := loadParitySceneNamed(t, "road_terrain")
	hillyBase := levelsByID(hilly.compute(t))

	// The one height under the receivers and the profile along each path are
	// read separately, so each has to matter by itself.
	withoutGround := hilly
	withoutGround.config.ReceiverTerrainZ = 0
	assertEveryLevelMoves(t, "receivers' ground", hillyBase, levelsByID(withoutGround.compute(t)))

	withoutProfile := hilly
	withoutProfile.config.TerrainModel = nil
	assertEveryLevelMoves(t, "terrain profile", hillyBase, levelsByID(withoutProfile.compute(t)))
}

// TestGeographicFixtureIsActuallyProjected keeps road_geographic in degrees.
//
// The fixture only means anything while it is authored in EPSG:4326: re-write
// its coordinates in metres and it still produces a golden, still matches, and
// silently stops being the one fixture that can see a target computing in
// degrees. So the projection itself is asserted, not just its result.
func TestGeographicFixtureIsActuallyProjected(t *testing.T) {
	t.Parallel()

	scene := loadParitySceneNamed(t, "road_geographic")

	if !scene.projection.Applied {
		t.Fatal("road_geographic was not projected — it is no longer authored in a geographic CRS")
	}

	if scene.projection.ProjectCRS != "EPSG:4326" {
		t.Errorf("project CRS = %q, want EPSG:4326", scene.projection.ProjectCRS)
	}

	if scene.projection.ComputeCRS != "EPSG:25832" {
		t.Errorf("compute CRS = %q, want EPSG:25832 — the site sits in UTM zone 32",
			scene.projection.ComputeCRS)
	}

	// Eastings and northings, not longitudes and latitudes. A false-positive
	// Applied over coordinates nothing had moved would still fail here.
	for _, receiver := range scene.receivers {
		if receiver.Point.X < 400_000 || receiver.Point.X > 700_000 {
			t.Errorf("receiver %q easting %.3f is not an ETRS89 / UTM 32N easting",
				receiver.ID, receiver.Point.X)
		}

		if receiver.Point.Y < 5_000_000 || receiver.Point.Y > 6_500_000 {
			t.Errorf("receiver %q northing %.3f is not an ETRS89 / UTM 32N northing",
				receiver.ID, receiver.Point.Y)
		}
	}
}

// TestGeographicFixtureSeesTheDegreeDefect is the fixture's reason to exist: a
// fixture that passes with and without the projection proves nothing.
//
// It rebuilds the same scene from the *unprojected* model — which is exactly
// what browser mode did before this change — and requires the levels to be tens
// of dB apart. In degrees the whole scene is 0.002 units across, so every
// propagation distance falls under min_distance_m and each receiver reports the
// source's emission level verbatim.
func TestGeographicFixtureSeesTheDegreeDefect(t *testing.T) {
	t.Parallel()

	const minimumDefectDb = 10.0

	projected := levelsByID(loadParitySceneNamed(t, "road_geographic").compute(t))
	inDegrees := levelsByID(loadUnprojectedParityScene(t, "road_geographic").compute(t))

	for id, want := range projected {
		got, ok := inDegrees[id]
		if !ok {
			t.Fatalf("receiver %q is missing from the unprojected scene", id)
		}

		// Logged rather than only asserted: `go test -v` then states the size of
		// the defect this fixture sees, which is the evidence a reader wants
		// when they ask what the projection is worth.
		t.Logf("receiver %q: projected %.3f dB, in degrees %.3f dB, delta %.3f dB",
			id, want, got, math.Abs(want-got))

		if math.Abs(want-got) < minimumDefectDb {
			t.Errorf("receiver %q reads %.3f dB projected and %.3f dB in degrees — "+
				"a difference of %.3f dB, under the %.0f dB this fixture has to be able to see",
				id, want, got, math.Abs(want-got), minimumDefectDb)
		}
	}
}

// loadUnprojectedParityScene builds a scene the way the pipeline did before
// ResolveComputeModel existed: straight off the loaded model, in whatever units
// the file is authored in. It exists for the test above and for nothing else.
func loadUnprojectedParityScene(t *testing.T, name string) parityScene {
	t.Helper()

	fixture := parityFixtureNamed(t, name)
	modelPath := filepath.Join("testdata", "parity", fixture.name+".geojson")

	model := loadParityModel(t, modelPath, fixture.projectCRS)

	scene, err := ExtractRLS19RoadScene(model, parityRunParams, []string{"line", "area"}, discardLog{})
	if err != nil {
		t.Fatalf("extract scene: %v", err)
	}

	receivers, err := ExplicitReceivers(model)
	if err != nil {
		t.Fatalf("extract receivers: %v", err)
	}

	return parityScene{
		roadSources: scene.Sources,
		barriers:    scene.Barriers,
		receivers:   receivers,
		config:      scene.Config,
	}
}

// parityGridSnapshot is the automatic grid of a fixture, as the frontend reads it.
type parityGridSnapshot struct {
	ComputeCRS  string  `json:"compute_crs"`
	OriginX     float64 `json:"origin_x"`
	OriginY     float64 `json:"origin_y"`
	ResolutionM float64 `json:"resolution_m"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
}

// automaticParityGrid lays the grid `aconiq run` lays over a model without a
// calculation area.
func automaticParityGrid(t *testing.T, model modelgeojson.Model, projectCRS string) parityGridSnapshot {
	t.Helper()

	computeModel, projection, err := ResolveComputeModel(model, projectCRS)
	if err != nil {
		t.Fatalf("resolve compute model: %v", err)
	}

	scene, err := ExtractRLS19RoadScene(computeModel, parityRunParams, []string{"line", "area"}, discardLog{})
	if err != nil {
		t.Fatalf("extract scene: %v", err)
	}

	_, layout, err := buildRLS19RoadReceivers(scene.Sources, scene.parkingExtent, nil, scene.options)
	if err != nil {
		t.Fatalf("build the grid: %v", err)
	}

	return parityGridSnapshot{
		ComputeCRS:  projection.ComputeCRS,
		OriginX:     parityRound6(layout.Geo.OriginX),
		OriginY:     parityRound6(layout.Geo.OriginY),
		ResolutionM: layout.Geo.PixelSizeM,
		Width:       layout.Width,
		Height:      layout.Height,
	}
}

// withoutDirectionalSources is the model a target sees that reads a road's own
// line where its directional sources count.
func withoutDirectionalSources(model modelgeojson.Model) modelgeojson.Model {
	out := model
	out.Features = slices.Clone(model.Features)

	for i, feature := range out.Features {
		properties := maps.Clone(feature.Properties)
		delete(properties, "rls19_directional_sources")
		out.Features[i].Properties = properties
	}

	return out
}

func TestParityFixtureGridsMatchTheirGoldens(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"road_directional", "road_lanes"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fixture := parityFixtureNamed(t, name)
			model := loadParityModel(t, filepath.Join("testdata", "parity", name+".geojson"), fixture.projectCRS)

			golden.AssertJSONSnapshot(t,
				filepath.Join("testdata", "parity", name+".grid.golden.json"),
				automaticParityGrid(t, model, fixture.projectCRS))
		})
	}
}

// TestDirectionalParityFixtureSeesTheWrongLine keeps road_directional able to
// tell a target that reads the road's own line: in the levels, in the grid, and
// in the zone when the property coordinates count towards the model's centre.
func TestDirectionalParityFixtureSeesTheWrongLine(t *testing.T) {
	t.Parallel()

	fixture := parityFixtureNamed(t, "road_directional")
	model := loadParityModel(t, filepath.Join("testdata", "parity", fixture.name+".geojson"), fixture.projectCRS)
	ownLine := withoutDirectionalSources(model)

	scene := loadParityScene(t, fixture)
	if len(scene.roadSources) != 3 {
		t.Fatalf("extracted %d road sources, want two directional ones and the plain road", len(scene.roadSources))
	}

	computeModel, _, err := ResolveComputeModel(ownLine, fixture.projectCRS)
	if err != nil {
		t.Fatal(err)
	}

	wrong, err := ExtractRLS19RoadScene(computeModel, parityRunParams, []string{"line", "area"}, discardLog{})
	if err != nil {
		t.Fatal(err)
	}

	misread := scene
	misread.roadSources = wrong.Sources

	wrongLevels := levelsByID(misread.compute(t))
	for id, level := range levelsByID(scene.compute(t)) {
		if math.Abs(level-wrongLevels[id]) < 3 {
			t.Errorf("receiver %q reads %.3f dB over the directional lines and %.3f dB over the road's own", id, level, wrongLevels[id])
		}
	}

	grid := automaticParityGrid(t, model, fixture.projectCRS)
	wrongGrid := automaticParityGrid(t, ownLine, fixture.projectCRS)

	if grid.Width == wrongGrid.Width || grid.Height == wrongGrid.Height || grid.OriginX == wrongGrid.OriginX {
		t.Errorf("the grid over the directional lines %+v does not differ throughout from the one over the road's own %+v", grid, wrongGrid)
	}

	bounds, _ := model.Bounds()
	if centre := (bounds.MinX + bounds.MaxX) / 2; centre >= 12 {
		t.Errorf("the geometries' centre is at %.4f° E, want it west of 12°", centre)
	}

	eastOfAll := bounds.MaxX

	for _, feature := range model.Features {
		directional, _ := feature.Properties["rls19_directional_sources"].([]any)
		for _, entry := range directional {
			spec, err := parseRLS19DirectionalSourceSpec(entry, 0)
			if err != nil {
				t.Fatal(err)
			}

			for _, point := range spec.Geometry.Centerline {
				eastOfAll = max(eastOfAll, point.X)
			}
		}
	}

	if centre := (bounds.MinX + eastOfAll) / 2; centre <= 12 {
		t.Errorf("with the directional lines the centre is at %.4f° E, want it east of 12°", centre)
	}

	if grid.ComputeCRS != "EPSG:25832" {
		t.Errorf("computed in %s, want EPSG:25832", grid.ComputeCRS)
	}
}

// TestLaneParityFixtureSeesTheLinesAsDrawn keeps road_lanes able to tell a
// target that lays its grid over the lines as drawn: the lanes decide the
// extent on all four sides, and move it far enough for another cell count both
// ways, with a margin no rounding of another architecture crosses.
func TestLaneParityFixtureSeesTheLinesAsDrawn(t *testing.T) {
	t.Parallel()

	fixture := parityFixtureNamed(t, "road_lanes")
	model := loadParityModel(t, filepath.Join("testdata", "parity", fixture.name+".geojson"), fixture.projectCRS)

	computeModel, _, err := ResolveComputeModel(model, fixture.projectCRS)
	if err != nil {
		t.Fatal(err)
	}

	scene, err := ExtractRLS19RoadScene(computeModel, parityRunParams, []string{"line", "area"}, discardLog{})
	if err != nil {
		t.Fatal(err)
	}

	lanes := make([]int, 0, len(scene.Sources))
	for _, source := range scene.Sources {
		lanes = append(lanes, source.LaneCount)
	}

	if !slices.Equal(lanes, []int{2, 6, 4, 5}) || len(scene.Config.ParkingSources) != 1 {
		t.Fatalf("lane counts %v and %d Parkplätze, want 2, 6, 4, 5 and one", lanes, len(scene.Config.ParkingSources))
	}

	placed, _ := scene.SourceExtent()

	drawn := scene
	drawn.Sources = slices.Clone(scene.Sources)

	for i := range drawn.Sources {
		drawn.Sources[i].LaneCount = 0
	}

	asDrawn, _ := drawn.SourceExtent()

	for side, outwards := range map[string]float64{
		"west":  asDrawn.MinX - placed.MinX,
		"south": asDrawn.MinY - placed.MinY,
		"east":  placed.MaxX - asDrawn.MaxX,
		"north": placed.MaxY - asDrawn.MaxY,
	} {
		if outwards < 1.7 {
			t.Errorf("the lanes move the %s side by %.3f m, want at least a two-lane road's 1.75", side, outwards)
		}
	}

	// The bend, not an end, is where the six lanes reach furthest east.
	bend := scene.Sources[1].EffectiveCenterline()
	if placed.MaxX != bend[1].X {
		t.Errorf("the extent ends at %.3f in the east, want the bend at %.3f", placed.MaxX, bend[1].X)
	}

	cells := func(from, to float64) float64 {
		return (to - from + 2*scene.options.GridPaddingM) / scene.options.GridResolutionM
	}

	for axis, count := range map[string][2]float64{
		"columns": {cells(placed.MinX, placed.MaxX), cells(asDrawn.MinX, asDrawn.MaxX)},
		"rows":    {cells(placed.MinY, placed.MaxY), cells(asDrawn.MinY, asDrawn.MaxY)},
	} {
		if math.Floor(count[0]) == math.Floor(count[1]) {
			t.Errorf("%s: %.3f over the lanes and %.3f as drawn are the same count", axis, count[0], count[1])
		}

		for _, steps := range count {
			if off := math.Abs(steps - math.Round(steps)); off < 0.1 {
				t.Errorf("%s: %.3f steps lie too close to a whole number", axis, steps)
			}
		}
	}
}

func levelsByID(outputs []rls19road.ReceiverOutput) map[string]float64 {
	levels := make(map[string]float64, len(outputs))
	for _, output := range outputs {
		levels[output.Receiver.ID] = output.Indicators.LrDay
	}

	return levels
}

func assertEveryLevelMoves(t *testing.T, element string, base, without map[string]float64) {
	t.Helper()

	for id, level := range base {
		other, ok := without[id]
		if !ok {
			t.Fatalf("receiver %q vanished when %s were removed", id, element)
		}

		if math.Abs(level-other) < 1e-3 {
			t.Errorf("removing the %s left receiver %q at %.6f dB — the fixture does not reach them",
				element, id, level)
		}
	}
}
