package standards

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/standards/iso9613"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// bundlePaths is what every standard's ExportResultBundle returns.
type bundlePaths struct {
	ReceiverJSONPath string
	ReceiverCSVPath  string
	RasterMetaPath   string
	RasterDataPath   string
}

// bundleExport writes count receivers' made-up levels through one standard's
// exporter.
type bundleExport struct {
	name   string
	export func(dir string, count int, grid results.GridLayout) (bundlePaths, error)
	// files are the bundle of two receivers, the second masked in the raster,
	// as "name sha256". The raster's sidecar is hashed without its creation
	// time.
	files []string
	// saveRaster is what the exporter says when the raster cannot be written.
	saveRaster string
}

func madeUpReceiver(i int) geo.PointReceiver {
	return geo.PointReceiver{ID: string(rune('a' + i)), Point: geo.Point2D{X: float64(10 * i), Y: 5}, HeightM: 4}
}

func exportSchall03(shares func(i int) *schall03.ShareIndicators) func(string, int, results.GridLayout) (bundlePaths, error) {
	return func(dir string, count int, grid results.GridLayout) (bundlePaths, error) {
		outputs := make([]schall03.ReceiverOutput, count)
		for i := range outputs {
			outputs[i] = schall03.ReceiverOutput{
				Receiver:   madeUpReceiver(i),
				Indicators: schall03.ReceiverIndicators{LrDay: 61.25 + float64(i), LrNight: 51.5, Shares: shares(i)},
			}
		}

		paths, err := schall03.ExportResultBundle(dir, outputs, grid)

		return bundlePaths(paths), err
	}
}

var bundleExports = []bundleExport{
	{
		name: "iso9613",
		export: func(dir string, count int, grid results.GridLayout) (bundlePaths, error) {
			outputs := make([]iso9613.ReceiverOutput, count)
			for i := range outputs {
				outputs[i] = iso9613.ReceiverOutput{
					Receiver:   madeUpReceiver(i),
					Indicators: iso9613.ReceiverIndicators{LpAeqDW: 41.25 + float64(i), LpAeqLT: 39.5},
				}
			}

			paths, err := iso9613.ExportResultBundle(dir, outputs, grid)

			return bundlePaths(paths), err
		},
		files: []string{
			"iso9613.json 3974ce3d074bac379255bdd27dc2f56bbef39ee24dd295327ed764129bd25a82",
			"iso9613.bin edcc9b9f57f7b0addd0a29c5eca1919d44ec9daa9a4766933a3946a7c4e7c14e",
			"receivers.json de7b2493238eee89d0bfaebf9da9c57846bc66c035122ab55a34380b1a3d217e",
			"receivers.csv 8bc2d091f364ace912e1133ff895f7fc26f31b5042ff68de7c558efd1a5fc26d",
		},
		saveRaster: "save raster iso9613: ",
	},
	{
		name: "rls19-road",
		export: func(dir string, count int, grid results.GridLayout) (bundlePaths, error) {
			outputs := make([]rls19road.ReceiverOutput, count)
			for i := range outputs {
				outputs[i] = rls19road.ReceiverOutput{
					Receiver:   madeUpReceiver(i),
					Indicators: rls19road.ReceiverIndicators{LrDay: 61.25 + float64(i), LrNight: 51.5},
				}
			}

			paths, err := rls19road.ExportResultBundle(dir, outputs, grid)

			return bundlePaths(paths), err
		},
		files: []string{
			"rls19-road.json 66893f26cb1c73713b3bb684df7b1423d6c583580e4272edf6d29996993f88e9",
			"rls19-road.bin bf06685e8d89e51622c3e47a097b9d6d5ae56d0026e2bb84f1003b3fa408608b",
			"receivers.json 36a408773ad3ce12127f3e7d4275233053a6cd2ad8ffba49646dee39cb7cb9a1",
			"receivers.csv 49200a0df99a45e3dd2e72abe59cc1dc03772a299cf17ecaf4c025a1e72d39a6",
		},
		saveRaster: "save raster rls19-road: ",
	},
	{
		name:   "schall03",
		export: exportSchall03(func(int) *schall03.ShareIndicators { return nil }),
		files: []string{
			"schall03.json 9186dfcad089ef9c9bf3a01c8ab806a693dbf6718feba25c95d18cf69827f231",
			"schall03.bin bf06685e8d89e51622c3e47a097b9d6d5ae56d0026e2bb84f1003b3fa408608b",
			"receivers.json 36a408773ad3ce12127f3e7d4275233053a6cd2ad8ffba49646dee39cb7cb9a1",
			"receivers.csv 49200a0df99a45e3dd2e72abe59cc1dc03772a299cf17ecaf4c025a1e72d39a6",
		},
		saveRaster: "save raster schall03: ",
	},
	{
		name: "schall03 with a yard",
		export: exportSchall03(func(i int) *schall03.ShareIndicators {
			return &schall03.ShareIndicators{LpAeqDayStrecke: 60.5, LpAeqNightStrecke: 50, LpAeqDayRangier: 53.25 + float64(i), LpAeqNightRangier: 46.125}
		}),
		files: []string{
			"schall03.json 9186dfcad089ef9c9bf3a01c8ab806a693dbf6718feba25c95d18cf69827f231",
			"schall03.bin bf06685e8d89e51622c3e47a097b9d6d5ae56d0026e2bb84f1003b3fa408608b",
			"receivers.json c06296a61da7bc82a834dd64e0bd65fc48fc6116889299a1a47ff371be6a1341",
			"receivers.csv 03411316af4b7b5ca04a5e5c328217855a7683576cef0825e7147995d32e65c4",
		},
		saveRaster: "save raster schall03: ",
	},
	{
		name: "END standard",
		export: func(dir string, count int, grid results.GridLayout) (bundlePaths, error) {
			outputs := make([]acoustics.ReceiverOutput, count)
			for i := range outputs {
				outputs[i] = acoustics.ReceiverOutput{
					Receiver:   madeUpReceiver(i),
					Indicators: acoustics.ReceiverIndicators{Lday: 61.25 + float64(i), Levening: 55, Lnight: 51.5, Lden: 62.5},
				}
			}

			paths, err := acoustics.ExportENDBundle(dir, "cnossos-road", outputs, grid)

			return bundlePaths(paths), err
		},
		files: []string{
			"cnossos-road.json 99fa56b3559c946de517452804a0000a0409a37a082e5b12554e55ca522f7ee0",
			"cnossos-road.bin cf93865186fd9435f2348130136b90042b6e0d800902c68f280b4166f813250c",
			"receivers.json e38d8d1a92ce4fc2896936a6c9d7d273fc4ca775f44b79798909f96c67eb1697",
			"receivers.csv b26c32a8b4eb9b3f6d852cc4827ccc5814c881daab94dd8d5957c4ab4810f700",
		},
		saveRaster: "save raster cnossos-road: ",
	},
}

func refuseExport(t *testing.T, tc bundleExport, dir string, count int, grid results.GridLayout, want string) {
	t.Helper()

	_, err := tc.export(dir, count, grid)
	if err == nil {
		t.Fatalf("%s: exported, want %s", tc.name, want)
	}

	if got := strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), "<dir>/"); got != want {
		t.Errorf("%s: got\t%s\twant\t%s", tc.name, got, want)
	}
}

// The refusals come in one order: a bundle wrong in two ways is refused for the
// first of them. Nothing is written before the last of them has passed.
func TestResultExportersKeepTheirRefusals(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the pinned messages quote Unix paths and system errors")
	}

	const noOutputs = "at least one receiver output is required"

	for _, tc := range bundleExports {
		absent := filepath.Join(t.TempDir(), "results")

		refuseExport(t, tc, "", 0, results.GridLayout{}, "base dir is required")
		refuseExport(t, tc, absent, 0, results.GridLayout{}, noOutputs)
		refuseExport(t, tc, absent, 2, results.GridLayout{Width: 0, Height: 1}, "grid dimensions must be > 0")
		refuseExport(t, tc, absent, 2, results.GridLayout{Width: 3, Height: 1}, "grid dimensions (3x1) do not match receiver output count (2)")

		_, err := os.Stat(absent)
		if !os.IsNotExist(err) {
			t.Errorf("%s: a refused bundle made its directory: %v", tc.name, err)
		}

		pair := results.GridLayout{Width: 2, Height: 1}

		blocked := t.TempDir()
		makeEntry(t, filepath.Join(blocked, "file"))
		refuseExport(t, tc, filepath.Join(blocked, "file", "results"), 2, pair, "create output directory: mkdir "+filepath.Join(blocked, "file")+": not a directory")

		for file, want := range map[string]string{
			"receivers.json": "save receiver table json <dir>/receivers.json: ",
			"receivers.csv":  "save receiver table csv <dir>/receivers.csv: ",
			"":               tc.saveRaster,
		} {
			dir := t.TempDir()

			if file == "" {
				file, _, _ = strings.Cut(tc.files[0], " ")
			}

			// A directory that is not empty is not replaced by a file.
			makeEntry(t, filepath.Join(dir, file, "entry"))

			_, err := tc.export(dir, 2, pair)
			if err == nil || !strings.HasPrefix(strings.ReplaceAll(err.Error(), dir, "<dir>"), want) {
				t.Errorf("%s: got\t%v\twant\t%s", tc.name, err, want)
			}
		}
	}
}

func makeEntry(t *testing.T, path string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatalf("make %s: %v", filepath.Dir(path), err)
	}

	err = os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// Shares on some receivers only are refused after the grid and before the
// output directory exists.
func TestSchall03RefusesMixedSharesBeforeItWrites(t *testing.T) {
	t.Parallel()

	mixed := bundleExport{name: "mixed shares", export: exportSchall03(func(i int) *schall03.ShareIndicators {
		if i == 0 {
			return nil
		}

		return &schall03.ShareIndicators{}
	})}

	dir := filepath.Join(t.TempDir(), "results")

	refuseExport(t, mixed, dir, 2, results.GridLayout{Width: 3, Height: 1}, "grid dimensions (3x1) do not match receiver output count (2)")
	refuseExport(t, mixed, dir, 2, results.GridLayout{Width: 2, Height: 1}, `receiver "b": the outputs carry the Strecke and Rangier shares on some receivers only`)

	_, err := os.Stat(dir)
	if !os.IsNotExist(err) {
		t.Errorf("a refused bundle made its directory: %v", err)
	}
}

func TestResultExportersKeepTheirFiles(t *testing.T) {
	t.Parallel()

	for _, tc := range bundleExports {
		dir := t.TempDir()

		paths, err := tc.export(dir, 2, results.GridLayout{Width: 2, Height: 1, CRS: "EPSG:25832", NoDataCells: []bool{false, true}})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}

		got := make([]string, 0, 4)

		for _, path := range []string{paths.RasterMetaPath, paths.RasterDataPath, paths.ReceiverJSONPath, paths.ReceiverCSVPath} {
			got = append(got, filepath.Base(path)+" "+contentHash(t, path, path == paths.RasterMetaPath))
		}

		if strings.Join(got, "\n") != strings.Join(tc.files, "\n") {
			t.Errorf("%s: got\n%s\nwant\n%s", tc.name, strings.Join(got, "\n"), strings.Join(tc.files, "\n"))
		}

		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != len(got) {
			t.Errorf("%s: the bundle holds %v (%v), want the four files", tc.name, entries, err)
		}
	}
}

func contentHash(t *testing.T, path string, sidecar bool) string {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	if sidecar {
		var meta map[string]any

		err = json.Unmarshal(payload, &meta)
		if err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}

		delete(meta, "created_at")

		payload, err = json.Marshal(meta)
		if err != nil {
			t.Fatalf("encode %s: %v", path, err)
		}
	}

	sum := sha256.Sum256(payload)

	return hex.EncodeToString(sum[:])
}
