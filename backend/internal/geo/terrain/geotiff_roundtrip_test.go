package terrain_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/aconiq/backend/internal/results"
)

// Aconiq writes GeoTIFFs and reads them, and the two halves must agree on
// where a cell is. The writers place the corner of the first pixel and say
// PixelIsArea; a reader that took that corner for the pixel's centre gave the
// raster back half a cell off, north-west of where it was written.
func TestExportedRastersLoadBackWhereTheyWereWritten(t *testing.T) {
	t.Parallel()

	writers := []struct {
		name  string
		write func(string, *results.Raster, exportfmt.GeoTransform, string) ([]string, error)
	}{
		{name: "GeoTIFF", write: exportfmt.ExportGeoTIFF},
		{name: "COG", write: exportfmt.ExportCOG},
	}

	// Corners, and cells that are square or not. Every raster is wider than
	// one 256-cell COG tile, and the last one has an overview level.
	cases := []struct {
		name          string
		width, height int
		gt            exportfmt.GeoTransform
		crs           string
	}{
		{
			name: "square cells", width: 260, height: 3, crs: "EPSG:25832",
			gt: exportfmt.GeoTransform{OriginX: 500000, OriginY: 5800030, PixelSizeX: 10, PixelSizeY: -10},
		},
		{
			name: "cells wider than high", width: 260, height: 3, crs: "EPSG:25832",
			gt: exportfmt.GeoTransform{OriginX: 500000, OriginY: 5800030, PixelSizeX: 8, PixelSizeY: -0.5},
		},
		{
			name: "no CRS", width: 260, height: 2, crs: "",
			gt: exportfmt.GeoTransform{OriginX: -16, OriginY: 4, PixelSizeX: 1, PixelSizeY: -2},
		},
		{
			name: "three tiles and an overview", width: 520, height: 3, crs: "EPSG:25832",
			gt: exportfmt.GeoTransform{OriginX: 500000, OriginY: 5800030, PixelSizeX: 1, PixelSizeY: -1},
		},
	}

	for _, writer := range writers {
		for _, testCase := range cases {
			t.Run(writer.name+"/"+testCase.name, func(t *testing.T) {
				t.Parallel()

				raster := indexRaster(t, testCase.width, testCase.height)

				paths, err := writer.write(filepath.Join(t.TempDir(), "dtm"), raster, testCase.gt, testCase.crs)
				if err != nil {
					t.Fatalf("write: %v", err)
				}

				model, err := terrain.Load(paths[0])
				if err != nil {
					t.Fatalf("Load: %v", err)
				}

				assertRasterPlaced(t, model, raster, testCase.gt, testCase.width, testCase.height)
			})
		}
	}
}

// A raster Aconiq exported names the CRS it was exported in, for every CRS a
// project's terrain can be transformed from, and names none when it had none.
func TestExportedRastersNameTheirCRS(t *testing.T) {
	t.Parallel()

	writers := map[string]func(string, *results.Raster, exportfmt.GeoTransform, string) ([]string, error){
		"GeoTIFF": exportfmt.ExportGeoTIFF,
		"COG":     exportfmt.ExportCOG,
	}
	gt := exportfmt.GeoTransform{OriginX: 7, OriginY: 52, PixelSizeX: 0.001, PixelSizeY: -0.001}

	for name, write := range writers {
		for _, code := range append(geo.SupportedEPSGCodes(), 0) {
			crs := ""
			if code != 0 {
				crs = fmt.Sprintf("EPSG:%d", code)
			}

			t.Run(name+"/"+crs, func(t *testing.T) {
				t.Parallel()

				paths, err := write(filepath.Join(t.TempDir(), "dtm"), indexRaster(t, 4, 3), gt, crs)
				if err != nil {
					t.Fatalf("write: %v", err)
				}

				data, err := os.ReadFile(paths[0])
				if err != nil {
					t.Fatal(err)
				}

				got, named := terrain.NamedEPSG(data)
				if got != code || named != (code != 0) {
					t.Errorf("NamedEPSG() = %d, %v, want %d", got, named, code)
				}
			})
		}
	}
}

// indexRaster holds a different value in every cell, none of them linear in
// the neighbours', so that no blend of cells passes for one of them.
func indexRaster(t *testing.T, width, height int) *results.Raster {
	t.Helper()

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: width, Height: height, Bands: 1, NoData: -9999,
		BandNames: []string{"z"}, Units: map[string]string{"z": "m"},
	})
	if err != nil {
		t.Fatalf("NewRaster: %v", err)
	}

	for y := range height {
		for x := range width {
			i := y*width + x

			err = raster.Set(x, y, 0, float64(i*i)+0.25)
			if err != nil {
				t.Fatalf("Set: %v", err)
			}
		}
	}

	return raster
}

func assertRasterPlaced(t *testing.T, model terrain.Model, raster *results.Raster, gt exportfmt.GeoTransform, width, height int) {
	t.Helper()

	want := [4]float64{
		gt.OriginX, gt.OriginY + float64(height)*gt.PixelSizeY,
		gt.OriginX + float64(width)*gt.PixelSizeX, gt.OriginY,
	}
	if model.Bounds() != want {
		t.Errorf("Bounds() = %v, want the corners written, %v", model.Bounds(), want)
	}

	for row := range height {
		for col := range width {
			// The raster counts its rows from the south, the file from the north.
			stored, err := raster.At(col, height-1-row, 0)
			if err != nil {
				t.Fatalf("At: %v", err)
			}

			x := gt.OriginX + (float64(col)+0.5)*gt.PixelSizeX
			y := gt.OriginY + (float64(row)+0.5)*gt.PixelSizeY

			got, ok := model.ElevationAt(x, y)
			if !ok {
				t.Fatalf("the centre of cell (%d, %d) is outside the raster", col, row)
			}

			if got != stored {
				t.Fatalf("cell (%d, %d) reads %v at its centre, want %v", col, row, got, stored)
			}
		}
	}
}
