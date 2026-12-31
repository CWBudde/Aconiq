package httpv1

import (
	"bytes"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/aconiq/backend/internal/geo/terrain"
)

// The two CRS of a terrain_crs_mismatch, in its details. The answer to a stored
// terrain has terrainCRSField too.
const (
	terrainCRSField = "terrain_crs"
	projectCRSField = "project_crs"
)

func (h Handler) handleImportTerrain(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	if !requireContentType(w, r, mediaTypeMultipart) {
		return
	}

	// ParseMultipartForm's argument bounds only what is buffered in memory; the
	// remainder spills to temp files, so the request body itself is unbounded
	// without MaxBytesReader.
	r.Body = http.MaxBytesReader(w, r.Body, maxTerrainUploadBytes)

	// G120 does not model MaxBytesReader, so it reports this call whatever the
	// argument is. The body above it is bounded, the in-memory share is
	// maxTerrainMemoryBytes, and the spill-to-disk remainder cannot outlive the
	// capped body — which is what the rule is actually asking for.
	//nolint:gosec // G120: bounded by the MaxBytesReader on the line above
	err := r.ParseMultipartForm(maxTerrainMemoryBytes)
	if err != nil {
		if writeRequestTooLarge(w, err, maxTerrainUploadBytes) {
			return
		}

		writeAPIError(w, http.StatusBadRequest, apiError{
			Code:    errorCodeBadRequest,
			Message: "failed to parse multipart form: " + err.Error(),
		})

		return
	}

	// Checked before the upload is read: a malformed precondition is refused
	// for what it is, not after a 50 MB read it could never apply to.
	expected := r.FormValue(expectedHashField)
	if !validExpectedHash(expected) {
		writeInvalidExpectedHash(w)
		return
	}

	data, ok := readTerrainUpload(w, r)
	if !ok {
		return
	}

	model, err := terrain.LoadFromBytes(data)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiError{
			Code:    errorCodeBadRequest,
			Message: "invalid GeoTIFF terrain file: " + err.Error(),
		})

		return
	}

	crs, err := h.storeTerrainArtifact(data, expected)
	if writeTerrainCRSMismatch(w, err) || writeHashMismatch(w, err) {
		return
	}

	if err != nil {
		writeDomainError(w, err)
		return
	}

	if !crs.Checked {
		h.logger.Warn("terrain CRS not checked", "file_crs", crs.Named, projectCRSField, crs.Project)
	}

	writeJSON(w, http.StatusCreated, newImportTerrainResponse(model.Info(), crs))
}

// importTerrainResponse is the receipt of a stored terrain.
type importTerrainResponse struct {
	terrain.Info

	// TerrainCRS is the CRS the file names, null when it names none.
	TerrainCRS *string `json:"terrain_crs"`
	// TerrainCRSChecked says that it was held against the project's.
	TerrainCRSChecked bool `json:"terrain_crs_checked"`
}

func newImportTerrainResponse(info terrain.Info, crs terrain.CRSCheck) importTerrainResponse {
	response := importTerrainResponse{Info: info, TerrainCRSChecked: crs.Checked}
	if crs.Named != "" {
		response.TerrainCRS = &crs.Named
	}

	return response
}

// writeTerrainCRSMismatch answers a terrain in another CRS than the project's,
// and reports whether err was one.
func writeTerrainCRSMismatch(w http.ResponseWriter, err error) bool {
	var mismatch *terrain.CRSMismatchError
	if !stderrors.As(err, &mismatch) {
		return false
	}

	writeAPIError(w, http.StatusBadRequest, apiError{
		Code:    errorCodeTerrainCRSMismatch,
		Message: mismatch.Error() + "; nothing was written",
		Details: map[string]any{
			terrainCRSField: mismatch.Named,
			projectCRSField: mismatch.Project,
		},
		Hint: fmt.Sprintf(
			"Convert the file first, for example with gdalwarp -t_srs %s, or correct the CRS it names if that is wrong, with gdal_edit.py -a_srs %s.",
			mismatch.Project, mismatch.Project,
		),
	})

	return true
}

// readTerrainUpload reads the multipart `file` part of a parsed form, refusing
// a missing part, a name that is not a GeoTIFF's and a payload over the cap.
// It answers the request itself when it refuses, and reports whether it did
// not.
func readTerrainUpload(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	file, header, err := r.FormFile("file")
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiError{
			Code:    errorCodeBadRequest,
			Message: "missing 'file' field in multipart form",
		})

		return nil, false
	}

	defer func() { _ = file.Close() }()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".tif" && ext != ".tiff" {
		writeAPIError(w, http.StatusBadRequest, apiError{
			Code:    errorCodeBadRequest,
			Message: "file must have .tif or .tiff extension",
		})

		return nil, false
	}

	if header.Size > maxTerrainUploadBytes {
		writeTooLarge(w, maxTerrainUploadBytes)
		return nil, false
	}

	// The handler's body cap already bounds the part, but a part is not the
	// body: bounding the read itself keeps the guarantee local to the
	// allocation it protects rather than to a MaxBytesReader in the caller.
	data, err := io.ReadAll(io.LimitReader(file, maxTerrainUploadBytes+1))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiError{
			Code:    errorCodeBadRequest,
			Message: "failed to read uploaded file: " + err.Error(),
		})

		return nil, false
	}

	if len(data) > maxTerrainUploadBytes {
		writeTooLarge(w, maxTerrainUploadBytes)
		return nil, false
	}

	return data, true
}

// storeTerrainArtifact persists a validated DTM through the store's one terrain
// write, which `aconiq import --terrain` shares. The in-process lock is the
// handler's half; the store takes the cross-process one, under which it
// checks expected and renames.
//
// A terrain in another CRS than the project's is a *terrain.CRSMismatchError,
// before expected is looked at: no hash would let it be stored.
func (h Handler) storeTerrainArtifact(data []byte, expected string) (terrain.CRSCheck, error) {
	defer h.lockManifest()()

	proj, err := h.store.Load()
	if err != nil {
		return terrain.CRSCheck{}, fmt.Errorf("store terrain: %w", err)
	}

	crs, err := terrain.CheckCRS(bytes.NewReader(data), int64(len(data)), proj.CRS)
	if err != nil {
		return terrain.CRSCheck{}, fmt.Errorf("store terrain: %w", err)
	}

	err = h.store.SaveTerrain(&proj, data, expected)
	if err != nil {
		return terrain.CRSCheck{}, fmt.Errorf("store terrain: %w", err)
	}

	return crs, nil
}
