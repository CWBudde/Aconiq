package httpv1

import (
	stderrors "errors"
	"net/http"

	"github.com/aconiq/backend/internal/app/run"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/jsonio"
)

// apiError.Code values. They are part of the HTTP API contract: clients switch
// on them, and openapi.go documents them, so every emission site must use these
// spellings.
const (
	errorCodeBadRequest       = "bad_request"
	errorCodeNotFound         = "not_found"
	errorCodeInternalError    = "internal_error"
	errorCodeMethodNotAllowed = "method_not_allowed"
	// errorCodeExperimentalOptInRequired answers a run request that targets a
	// scaffold-tier standard without acknowledging what that tier means.
	errorCodeExperimentalOptInRequired = "experimental_opt_in_required"
	// errorCodeModelInvalid answers a model that parsed as GeoJSON but failed
	// schema validation; details.errors carries the findings per feature.
	errorCodeModelInvalid = "model_invalid"
	// errorCodeModelNotFound answers a read of a project that loaded but has no
	// model saved yet. It is deliberately not errorCodeNotFound: a client has to
	// be able to tell "no project" from "no model", and the two want different
	// hints.
	errorCodeModelNotFound = "model_not_found"
	// errorCodeModelFileNotFound answers a run request whose model_path names a
	// file the project does not have.
	errorCodeModelFileNotFound = "model_file_not_found"
	// errorCodeTerrainNotFound answers a run request over a project that lists a
	// terrain whose file is gone.
	errorCodeTerrainNotFound = "terrain_not_found"
	// The three *_damaged codes answer a request that needs a project file which
	// is there and cannot be decoded. The status is a 500: nothing about the
	// request would change the answer.
	errorCodeModelDamaged    = "model_damaged"
	errorCodeTerrainDamaged  = "terrain_damaged"
	errorCodeManifestDamaged = "manifest_damaged"
	// errorCodeHashMismatch answers a compare-and-write — a model save or a
	// terrain replace carrying expected_hash — whose precondition failed:
	// what is on disk is not what the client last saw. details.current_hash
	// names what is there ("none" for nothing), and nothing was written.
	errorCodeHashMismatch = "hash_mismatch"
	// errorCodeTerrainCRSMismatch answers a terrain upload whose GeoTIFF names
	// another CRS than the project's. details.terrain_crs and
	// details.project_crs name the two, and nothing was written.
	errorCodeTerrainCRSMismatch = "terrain_crs_mismatch"
	// errorCodeRunHasNoRaster answers a contour request for a run that exists but
	// recorded no result raster. It is deliberately not errorCodeNotFound, for
	// the reason errorCodeModelNotFound is not: "no such run" and "this run was
	// not computed over a grid" send a client to two different remedies, and
	// only one of them is checking the id.
	errorCodeRunHasNoRaster = "run_has_no_raster"

	// errorCodeRunHasNoGrid answers a contour request for a run whose raster
	// exists but was computed over receivers placed individually. It is not
	// run_has_no_raster: there is one, it simply records no cell size, and the
	// remedy is a different receiver mode rather than a different run.
	errorCodeRunHasNoGrid = "run_has_no_grid"
	// errorCodeRunNotFinished answers a delete of a run that is still pending or
	// running: its directory is being written by a live `aconiq run`.
	errorCodeRunNotFinished = "run_not_finished"
	// errorCodeRunNotRunning answers a cancel of a run that has already
	// finished, failed or been cancelled: there is nothing left to stop.
	errorCodeRunNotRunning = "run_not_running"
	// errorCodeRunNotOwned answers a cancel of a run that is running, but in a
	// process this server did not start — an `aconiq run` in a terminal, or a
	// run of a server since restarted. It is not run_not_running: the run is
	// live, and the remedy is to stop it where it was started.
	errorCodeRunNotOwned = "run_not_owned"
	// errorCodeServerStopping answers a run request that arrives while the
	// server is shutting down.
	errorCodeServerStopping = "server_stopping"
	// errorCodeRunFailed answers a run request whose run could not be started:
	// the run command failed before it created the run's row, or never
	// created one at all.
	errorCodeRunFailed = "run_failed"
	// errorCodeEstimateSuperseded answers an estimate a newer one replaced
	// before it finished: the server takes one at a time.
	errorCodeEstimateSuperseded = "estimate_superseded"
	// errorCodeExportInsideRun answers a delete whose export bundle sits inside
	// the run directory: the bundle is kept, so the directory cannot go.
	errorCodeExportInsideRun = "export_inside_run"
	// errorCodeCRSNotProjectable answers a transform that cannot be carried out
	// for the CRS it was given: a geographic site whose centre falls outside the
	// ETRS89 / UTM zones this project supports, or a pair with no route between
	// them. One code, not two, because the remedy is the same — the CRS setup is
	// wrong — and details.reason separates the causes for a client that cares.
	errorCodeCRSNotProjectable = "crs_not_projectable"
	// errorCodeUpstreamError answers a request this API could not complete
	// because a third-party server it depends on refused or failed. One code for
	// all of them, because the remedy is never in the project — but
	// details.upstream_status carries the status the server actually sent, since
	// "you were blocked", "you were rate limited" and "it is down" send a reader
	// to three different remedies and used to arrive as one sentence.
	errorCodeUpstreamError = "upstream_error"
	// errorCodeLGLNTooManyTiles answers an LGLN import whose bounding box
	// intersects more tiles than one request may download.
	errorCodeLGLNTooManyTiles = "lgln_too_many_tiles"
	// errorCodeLGLNUnavailable answers an LGLN import the LGLN service could
	// not serve: unreachable, failing, or answering with something unusable.
	errorCodeLGLNUnavailable = "lgln_unavailable"

	// The transport-level controls in security.go. They are refusals to route,
	// not endpoint answers, so they can appear on any path.
	errorCodeForbiddenHost              = "forbidden_host"
	errorCodeUnauthorized               = "unauthorized"
	errorCodeClientHeaderRequired       = "client_header_required"
	errorCodeUnsupportedMediaType       = "unsupported_media_type"
	errorCodeRequestTooLarge            = "request_too_large"
	errorCodeForbiddenPath              = "forbidden_path"
	errorCodeOverpassEndpointNotAllowed = "overpass_endpoint_not_allowed"
)

type errorResponse struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	Hint    string         `json:"hint,omitempty"`
}

func requireMethod(w http.ResponseWriter, r *http.Request, expected string) bool {
	if r.Method == expected {
		return true
	}

	writeAPIError(w, http.StatusMethodNotAllowed, apiError{
		Code:    errorCodeMethodNotAllowed,
		Message: "unsupported HTTP method",
		Details: map[string]any{
			"method":   r.Method,
			"expected": expected,
			"path":     r.URL.Path,
		},
	})

	return false
}

func writeDomainError(w http.ResponseWriter, err error) {
	status, apiErr := describeDomainError(err, "request failed")

	writeAPIError(w, status, apiErr)
}

// conditionAnswer is what the API answers one condition of the project with,
// in place of what the error's kind alone would say.
type conditionAnswer struct {
	condition error
	status    int
	code      string
	// prefix goes before the error's own message.
	prefix string
	hint   string
}

var conditionAnswers = []conditionAnswer{
	{
		condition: run.ErrModelFileMissing, status: http.StatusNotFound, code: errorCodeModelFileNotFound,
		hint: "Send a model_path that exists in the project, or omit it to run the project's own model.",
	},
	{
		condition: projectfs.ErrNoTerrain, status: http.StatusNotFound, code: errorCodeTerrainNotFound,
		hint: "Import the terrain again with POST /api/v1/import/terrain or `aconiq import --terrain`.",
	},
	{
		condition: projectfs.ErrModelDamaged, status: http.StatusInternalServerError, code: errorCodeModelDamaged,
		prefix: "the project's stored model is damaged: ",
		hint:   "Replace it with POST /api/v1/model or `aconiq import`.",
	},
	{
		condition: projectfs.ErrTerrainDamaged, status: http.StatusInternalServerError, code: errorCodeTerrainDamaged,
		hint: "Import the terrain again with POST /api/v1/import/terrain or `aconiq import --terrain`.",
	},
	{
		condition: projectfs.ErrManifestDamaged, status: http.StatusInternalServerError, code: errorCodeManifestDamaged,
		prefix: "the project manifest .noise/project.json is damaged: ",
		hint:   "Restore .noise/project.json from a backup.",
	},
}

// describeDomainError is the status and the envelope err is answered with.
// fallback is the message for an error nothing classified.
func describeDomainError(err error, fallback string) (int, apiError) {
	// A missing model has a message of its own on every route. The same
	// KindNotFound would otherwise read "Initialize the project first", which is
	// wrong here: the project loaded.
	if stderrors.Is(err, projectfs.ErrNoModel) {
		return http.StatusNotFound, apiError{
			Code:    errorCodeModelNotFound,
			Message: "the project has no model yet",
			Hint:    "Save one with POST /api/v1/model, or import one with `aconiq import`.",
		}
	}

	status := http.StatusInternalServerError
	apiErr := apiError{Code: errorCodeInternalError, Message: fallback}

	var appErr *domainerrors.AppError
	if stderrors.As(err, &appErr) {
		if appErr.Msg != "" {
			apiErr.Message = appErr.Msg
		}

		apiErr.Details = map[string]any{
			"operation": appErr.Op,
			"kind":      appErr.Kind,
		}

		status, apiErr.Code = kindStatusAndCode(appErr.Kind)

		if appErr.Kind == domainerrors.KindNotFound {
			apiErr.Hint = "Initialize the project first with `aconiq init`."
		}
	}

	for _, answer := range conditionAnswers {
		if stderrors.Is(err, answer.condition) {
			status = answer.status
			apiErr.Code = answer.code
			apiErr.Message = answer.prefix + apiErr.Message
			apiErr.Hint = answer.hint

			break
		}
	}

	return status, apiErr
}

// kindStatusAndCode is what the API answers an error of a kind with.
func kindStatusAndCode(kind domainerrors.Kind) (int, string) {
	switch kind {
	case domainerrors.KindUserInput:
		return http.StatusBadRequest, "user_input_error"
	case domainerrors.KindValidation:
		return http.StatusBadRequest, "validation_error"
	case domainerrors.KindNotFound:
		return http.StatusNotFound, errorCodeNotFound
	default:
		return http.StatusInternalServerError, errorCodeInternalError
	}
}

func writeAPIError(w http.ResponseWriter, status int, apiErr apiError) {
	writeJSON(w, status, errorResponse{Error: apiErr})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	encoded, err := jsonio.Marshal(payload)
	if err != nil {
		// The canned body carries its own newline, because the success path's
		// came from jsonio.Marshal. Both branches still end the same way.
		encoded = []byte("{\"error\":{\"code\":\"internal_error\",\"message\":\"failed to encode response\"}}\n")
		status = http.StatusInternalServerError
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(encoded)
}
