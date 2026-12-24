package export

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/results"
)

func TestExportReceiverGeoPackage(t *testing.T) {
	t.Parallel()

	indicators := []string{"Lden", "Lnight"}

	table := results.ReceiverTable{
		IndicatorOrder: indicators,
		Units:          results.UniformUnits(indicators, results.UnitDecibel),
		Records: []results.ReceiverRecord{
			{ID: "rx-001", X: 100, Y: 200, HeightM: 4, Values: map[string]float64{"Lden": 56.3, "Lnight": 47.8}},
			{ID: "rx-002", X: 110, Y: 200, HeightM: 4, Values: map[string]float64{"Lden": 58.1, "Lnight": 49.2}},
			{ID: "rx-003", X: 120, Y: 205, HeightM: 4, Values: map[string]float64{"Lden": 55.4, "Lnight": 46.6}},
		},
	}

	outDir := t.TempDir()
	gpkgPath := filepath.Join(outDir, "receivers.gpkg")

	err := ExportReceiverGeoPackage(gpkgPath, table, "EPSG:25832", 25832)
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	_, err = os.Stat(gpkgPath)
	if err != nil {
		t.Fatalf("output file missing: %v", err)
	}

	// Open and verify the GeoPackage.
	db, err := sql.Open("sqlite", gpkgPath)
	if err != nil {
		t.Fatalf("open gpkg: %v", err)
	}
	defer func() { _ = db.Close() }()

	// Verify application_id.
	var appID int

	err = db.QueryRow("PRAGMA application_id").Scan(&appID)
	if err != nil {
		t.Fatalf("query application_id: %v", err)
	}

	if appID != 0x47504B47 {
		t.Fatalf("application_id = 0x%X, want 0x47504B47", appID)
	}

	// Verify gpkg_contents has the receivers table.
	var tableName string

	err = db.QueryRow("SELECT table_name FROM gpkg_contents WHERE table_name = 'receivers'").Scan(&tableName)
	if err != nil {
		t.Fatalf("query gpkg_contents: %v", err)
	}

	// Verify receiver count.
	var count int

	err = db.QueryRow("SELECT COUNT(*) FROM receivers").Scan(&count)
	if err != nil {
		t.Fatalf("query receiver count: %v", err)
	}

	if count != 3 {
		t.Fatalf("receiver count = %d, want 3", count)
	}

	// Verify indicator columns exist and have correct values.
	var lden, lnight float64

	err = db.QueryRow("SELECT lden, lnight FROM receivers WHERE receiver_id = 'rx-001'").Scan(&lden, &lnight)
	if err != nil {
		t.Fatalf("query rx-001: %v", err)
	}

	if lden != 56.3 {
		t.Fatalf("rx-001 lden = %v, want 56.3", lden)
	}

	if lnight != 47.8 {
		t.Fatalf("rx-001 lnight = %v, want 47.8", lnight)
	}

	// Verify geometry column is registered.
	var geomType string

	err = db.QueryRow("SELECT geometry_type_name FROM gpkg_geometry_columns WHERE table_name = 'receivers'").Scan(&geomType)
	if err != nil {
		t.Fatalf("query geometry column: %v", err)
	}

	if geomType != "POINT" {
		t.Fatalf("geometry_type = %q, want POINT", geomType)
	}

	// Verify geom blobs are not null.
	var geomBlob []byte

	err = db.QueryRow("SELECT geom FROM receivers WHERE receiver_id = 'rx-001'").Scan(&geomBlob)
	if err != nil {
		t.Fatalf("query geom: %v", err)
	}

	if len(geomBlob) == 0 {
		t.Fatal("geom blob is empty")
	}

	// Verify GP header.
	if geomBlob[0] != 'G' || geomBlob[1] != 'P' {
		t.Fatalf("geom blob header = %c%c, want GP", geomBlob[0], geomBlob[1])
	}
}

func TestExportContourGeoPackage(t *testing.T) {
	t.Parallel()

	contours := []ContourLine{
		{
			Level:    50,
			BandName: "Lden",
			Points:   [][2]float64{{100, 200}, {110, 210}, {120, 200}},
		},
		{
			Level:    55,
			BandName: "Lden",
			Points:   [][2]float64{{105, 205}, {115, 215}},
		},
	}

	outDir := t.TempDir()
	gpkgPath := filepath.Join(outDir, "contours.gpkg")

	err := ExportContourGeoPackage(gpkgPath, contours, "EPSG:25832", 25832)
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	db, err := sql.Open("sqlite", gpkgPath)
	if err != nil {
		t.Fatalf("open gpkg: %v", err)
	}
	defer func() { _ = db.Close() }()

	var count int

	err = db.QueryRow("SELECT COUNT(*) FROM contours").Scan(&count)
	if err != nil {
		t.Fatalf("query contour count: %v", err)
	}

	if count != 2 {
		t.Fatalf("contour count = %d, want 2", count)
	}

	var levelDB float64

	err = db.QueryRow("SELECT level_db FROM contours ORDER BY level_db LIMIT 1").Scan(&levelDB)
	if err != nil {
		t.Fatalf("query first contour: %v", err)
	}

	if levelDB != 50 {
		t.Fatalf("first contour level = %v, want 50", levelDB)
	}
}

func TestExportContourGeoPackageEmpty(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()
	gpkgPath := filepath.Join(outDir, "empty.gpkg")

	err := ExportContourGeoPackage(gpkgPath, nil, "EPSG:25832", 25832)
	if err != nil {
		t.Fatalf("export empty: %v", err)
	}

	db, err := sql.Open("sqlite", gpkgPath)
	if err != nil {
		t.Fatalf("open gpkg: %v", err)
	}
	defer func() { _ = db.Close() }()

	var count int

	err = db.QueryRow("SELECT COUNT(*) FROM contours").Scan(&count)
	if err != nil {
		t.Fatalf("query: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected 0, got %d", count)
	}
}

func TestExportModelFeaturesGeoPackage(t *testing.T) {
	t.Parallel()

	features := []ModelFeature{
		{ID: "src-1", Kind: "source", SourceType: "point", GeometryType: "Point", Coordinates: []any{100.0, 200.0}},
		{ID: "bld-1", Kind: "building", HeightM: 12.0, GeometryType: "Polygon", Coordinates: []any{[]any{[]any{100.0, 200.0}, []any{110.0, 200.0}, []any{110.0, 210.0}, []any{100.0, 210.0}, []any{100.0, 200.0}}}},
		{ID: "bar-1", Kind: "barrier", HeightM: 2.5, GeometryType: "LineString", Coordinates: []any{[]any{100.0, 200.0}, []any{120.0, 200.0}}},
	}

	outDir := t.TempDir()
	gpkgPath := filepath.Join(outDir, "model.gpkg")

	err := ExportModelFeaturesGeoPackage(gpkgPath, features, "EPSG:25832", 25832)
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	_, err = os.Stat(gpkgPath)
	if err != nil {
		t.Fatalf("output file missing: %v", err)
	}

	db, err := sql.Open("sqlite", gpkgPath)
	if err != nil {
		t.Fatalf("open gpkg: %v", err)
	}
	defer func() { _ = db.Close() }()

	// Verify application_id.
	var appID int

	err = db.QueryRow("PRAGMA application_id").Scan(&appID)
	if err != nil {
		t.Fatalf("query application_id: %v", err)
	}

	if appID != 0x47504B47 {
		t.Fatalf("application_id = 0x%X, want 0x47504B47", appID)
	}

	// Verify gpkg_contents has the model_features table.
	var tableName string

	err = db.QueryRow("SELECT table_name FROM gpkg_contents WHERE table_name = 'model_features'").Scan(&tableName)
	if err != nil {
		t.Fatalf("query gpkg_contents: %v", err)
	}

	// Verify feature count.
	var count int

	err = db.QueryRow("SELECT COUNT(*) FROM model_features").Scan(&count)
	if err != nil {
		t.Fatalf("query feature count: %v", err)
	}

	if count != 3 {
		t.Fatalf("feature count = %d, want 3", count)
	}

	// Verify geometry column is registered as GEOMETRY (mixed types).
	var geomType string

	err = db.QueryRow("SELECT geometry_type_name FROM gpkg_geometry_columns WHERE table_name = 'model_features'").Scan(&geomType)
	if err != nil {
		t.Fatalf("query geometry column: %v", err)
	}

	if geomType != "GEOMETRY" {
		t.Fatalf("geometry_type = %q, want GEOMETRY", geomType)
	}

	// Verify columns and values for a specific feature.
	var (
		featureID, kind, sourceType string
		heightM                     float64
	)

	err = db.QueryRow("SELECT feature_id, kind, source_type, height_m FROM model_features WHERE feature_id = 'bar-1'").Scan(&featureID, &kind, &sourceType, &heightM)
	if err != nil {
		t.Fatalf("query bar-1: %v", err)
	}

	if kind != "barrier" {
		t.Fatalf("bar-1 kind = %q, want barrier", kind)
	}

	if heightM != 2.5 {
		t.Fatalf("bar-1 height_m = %v, want 2.5", heightM)
	}

	// Verify geom blobs are not null.
	var geomBlob []byte

	err = db.QueryRow("SELECT geom FROM model_features WHERE feature_id = 'src-1'").Scan(&geomBlob)
	if err != nil {
		t.Fatalf("query geom: %v", err)
	}

	if len(geomBlob) == 0 {
		t.Fatal("geom blob is empty")
	}

	// Verify GP header.
	if geomBlob[0] != 'G' || geomBlob[1] != 'P' {
		t.Fatalf("geom blob header = %c%c, want GP", geomBlob[0], geomBlob[1])
	}
}

func TestExportModelFeaturesGeoPackageEmpty(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()
	gpkgPath := filepath.Join(outDir, "empty-model.gpkg")

	err := ExportModelFeaturesGeoPackage(gpkgPath, nil, "EPSG:25832", 25832)
	if err != nil {
		t.Fatalf("export empty: %v", err)
	}

	db, err := sql.Open("sqlite", gpkgPath)
	if err != nil {
		t.Fatalf("open gpkg: %v", err)
	}
	defer func() { _ = db.Close() }()

	var count int

	err = db.QueryRow("SELECT COUNT(*) FROM model_features").Scan(&count)
	if err != nil {
		t.Fatalf("query: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected 0, got %d", count)
	}
}

func TestSanitizeColumnName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  string
	}{
		{"Lden", "lden"},
		{"Lnight", "lnight"},
		{"L_day", "l_day"},
		{"LrDay", "lrday"},
		{"123abc", "v_123abc"},
		{"a-b/c", "a_b_c"},
		{"", "value"},
	}

	for _, tt := range tests {
		got := sanitizeColumnName(tt.input)
		if got != tt.want {
			t.Fatalf("sanitizeColumnName(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestExportModelFeaturesGeoPackageAcceptsTheUndefinedCartesianSRS(t *testing.T) {
	t.Parallel()

	// initGeoPackage writes a gpkg_spatial_ref_sys row for srs_id -1 itself,
	// so the geometry encoder must be able to reference it. It used to panic:
	// the GeoPackageBinaryHeader srs_id field is int32 by the specification,
	// and -1 is its "undefined cartesian" sentinel, not an error.
	//
	// This is the only one of the three GeoPackage entry points that reaches
	// the encoder with the caller's srs_id at all - see
	// TestReceiverAndContourGeometriesStillCarrySRSIDZero.
	features := []ModelFeature{
		{ID: "src-1", Kind: "source", SourceType: "point", GeometryType: "Point", Coordinates: []any{100.0, 200.0}},
	}

	gpkgPath := filepath.Join(t.TempDir(), "model.gpkg")

	err := ExportModelFeaturesGeoPackage(gpkgPath, features, "", -1)
	if err != nil {
		t.Fatalf("export with the undefined cartesian SRS: %v", err)
	}

	if _, statErr := os.Stat(gpkgPath); statErr != nil {
		t.Fatalf("stat gpkg: %v", statErr)
	}
}

func TestExportGeoPackageRefusesAnSRSIDOutsideInt32(t *testing.T) {
	t.Parallel()

	features := []ModelFeature{
		{ID: "src-1", Kind: "source", SourceType: "point", GeometryType: "Point", Coordinates: []any{100.0, 200.0}},
	}

	err := ExportModelFeaturesGeoPackage(filepath.Join(t.TempDir(), "model.gpkg"), features, "EPSG:99999999999", math.MaxInt32+1)
	if err == nil {
		t.Fatal("expected an error for an srs_id outside int32")
	}
}

func TestReceiverAndContourGeometriesCarryTheCallersSRSID(t *testing.T) {
	t.Parallel()

	// insertReceivers and insertContours used to pass a literal 0 to the
	// geometry encoder while their create* siblings wrote the caller's srsID
	// into gpkg_contents and gpkg_geometry_columns, so every geometry blob
	// disagreed with the two metadata tables describing it. GDAL trusts
	// gpkg_geometry_columns, which is why nothing noticed.
	//
	// The predecessor of this test pinned the defect rather than the fix, and
	// it only ever drove ExportReceiverGeoPackage - the contour path its name
	// claimed to cover was never exercised at all. Both are here now.
	const srsID = 25832

	indicators := []string{"Lden"}

	table := results.ReceiverTable{
		IndicatorOrder: indicators,
		Units:          results.UniformUnits(indicators, results.UnitDecibel),
		Records: []results.ReceiverRecord{
			{ID: "rx-001", X: 100, Y: 200, HeightM: 4, Values: map[string]float64{"Lden": 56.3}},
		},
	}

	contours := []ContourLine{
		{Level: 55, BandName: "Lden", Points: [][2]float64{{0, 0}, {10, 10}, {20, 0}}},
	}

	dir := t.TempDir()
	receiverPath := filepath.Join(dir, "receivers.gpkg")
	contourPath := filepath.Join(dir, "contours.gpkg")

	err := ExportReceiverGeoPackage(receiverPath, table, "EPSG:25832", srsID)
	if err != nil {
		t.Fatalf("export receivers: %v", err)
	}

	err = ExportContourGeoPackage(contourPath, contours, "EPSG:25832", srsID)
	if err != nil {
		t.Fatalf("export contours: %v", err)
	}

	cases := []struct {
		name  string
		path  string
		query string
	}{
		{"receivers", receiverPath, "SELECT geom FROM receivers LIMIT 1"},
		{"contours", contourPath, "SELECT geom FROM contours LIMIT 1"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := geometryHeaderSRSID(t, testCase.path, testCase.query)
			if got != srsID {
				t.Fatalf("%s geometry header srs_id = %d, want %d - the value gpkg_contents and gpkg_geometry_columns carry", testCase.name, got, srsID)
			}
		})
	}
}

// geometryHeaderSRSID reads the srs_id out of the first geometry blob a query
// returns. Bytes [4:8] are the GeoPackageBinaryHeader's srs_id field, little
// endian, as encodeGPKGPoint documents the layout.
func geometryHeaderSRSID(t *testing.T, path string, query string) int32 {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open gpkg: %v", err)
	}

	defer func() { _ = db.Close() }()

	var geom []byte

	err = db.QueryRow(query).Scan(&geom)
	if err != nil {
		t.Fatalf("read geometry: %v", err)
	}

	if len(geom) < 8 {
		t.Fatalf("geometry blob is %d bytes, too short to hold a header", len(geom))
	}

	return int32(binary.LittleEndian.Uint32(geom[4:8]))
}

// Each GeoPackage export refuses a cancelled context with an error that carries
// context.Canceled, and leaves a file already at the path alone: a cancelled
// export must not cost the user the previous one.
func TestGeoPackageExportsStopOnCancel(t *testing.T) {
	t.Parallel()

	indicators := []string{"Lden"}
	table := results.ReceiverTable{
		IndicatorOrder: indicators,
		Units:          results.UniformUnits(indicators, results.UnitDecibel),
		Records: []results.ReceiverRecord{
			{ID: "rx-001", X: 100, Y: 200, HeightM: 4, Values: map[string]float64{"Lden": 56.3}},
		},
	}
	contours := []ContourLine{{Level: 55, BandName: "Lden", Points: [][2]float64{{0, 0}, {10, 10}}}}
	features := []ModelFeature{{ID: "src-1", Kind: "source", SourceType: "point", GeometryType: "Point", Coordinates: []any{100.0, 200.0}}}

	cases := []struct {
		name   string
		export func(ctx context.Context, path string) error
	}{
		{"receivers", func(ctx context.Context, path string) error {
			return ExportReceiverGeoPackageContext(ctx, path, table, "EPSG:25832", 25832)
		}},
		{"contours", func(ctx context.Context, path string) error {
			return ExportContourGeoPackageContext(ctx, path, contours, "EPSG:25832", 25832)
		}},
		{"model features", func(ctx context.Context, path string) error {
			return ExportModelFeaturesGeoPackageContext(ctx, path, features, "EPSG:25832", 25832)
		}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "out.gpkg")

			err := os.WriteFile(path, []byte("previous export"), 0o600)
			if err != nil {
				t.Fatalf("seed previous export: %v", err)
			}

			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			err = testCase.export(ctx, path)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled, got %v", err)
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read previous export: %v", err)
			}

			if string(got) != "previous export" {
				t.Fatalf("cancelled export touched the existing file: %q", got)
			}
		})
	}
}

// database/sql rolls a transaction back by itself once its context ends, so a
// cancellation that lands between the last insert and the commit can surface
// from Commit as sql.ErrTxDone. commitTx reports the cancellation instead, and
// none of the transaction's rows survive.
func TestCommitTxReportsCancellationAndRollsBack(t *testing.T) {
	t.Parallel()

	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "tx.gpkg"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	defer func() { _ = db.Close() }()

	// One connection: the count below then waits for the rollback to hand it
	// back instead of racing it.
	db.SetMaxOpenConns(1)

	_, err = db.ExecContext(t.Context(), "CREATE TABLE t (v INTEGER)")
	if err != nil {
		t.Fatalf("create table: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	_, err = tx.ExecContext(ctx, "INSERT INTO t (v) VALUES (1)")
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	cancel()

	err = commitTx(ctx, tx, "t")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	var count int

	err = db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM t").Scan(&count)
	if err != nil {
		t.Fatalf("count: %v", err)
	}

	if count != 0 {
		t.Fatalf("cancelled transaction left %d rows behind", count)
	}
}

// An export that fails part-way leaves the previous file as it was and nothing
// beside it: SQLite writes into a temporary file, not into the destination.
func TestAFailedGeoPackageExportLeavesThePreviousFile(t *testing.T) {
	t.Parallel()

	indicators := []string{"L.den", "L-den"} // one column name once sanitised
	table := results.ReceiverTable{
		IndicatorOrder: indicators,
		Units:          results.UniformUnits(indicators, results.UnitDecibel),
		Records: []results.ReceiverRecord{
			{ID: "rx-001", X: 100, Y: 200, HeightM: 4, Values: map[string]float64{"L.den": 56.3, "L-den": 56.3}},
		},
	}
	features := []ModelFeature{
		{ID: "src-1", Kind: "source", SourceType: "point", GeometryType: "Point", Coordinates: []any{100.0, 200.0}},
		{ID: "src-2", Kind: "source", SourceType: "point", GeometryType: "Circle", Coordinates: []any{100.0, 200.0}},
	}

	for _, testCase := range []struct {
		name   string
		export func(path string) error
	}{
		{"receivers", func(path string) error { return ExportReceiverGeoPackage(path, table, "EPSG:25832", 25832) }},
		{"model features", func(path string) error {
			return ExportModelFeaturesGeoPackage(path, features, "EPSG:25832", 25832)
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, "out.gpkg")

			err := os.WriteFile(path, []byte("previous export"), 0o600)
			if err != nil {
				t.Fatalf("seed previous export: %v", err)
			}

			err = testCase.export(path)
			if err == nil {
				t.Fatal("the export was expected to fail")
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read previous export: %v", err)
			}

			if string(got) != "previous export" {
				t.Fatalf("the failed export touched the existing file: %d bytes", len(got))
			}

			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("read dir: %v", err)
			}

			if len(entries) != 1 {
				t.Fatalf("the failed export left %v behind", entries)
			}
		})
	}
}
