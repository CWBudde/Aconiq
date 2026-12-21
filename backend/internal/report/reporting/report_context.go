package reporting

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/standards/framework"
)

type reportContext struct {
	Title string `json:"title"`

	TemplateVersion string `json:"template_version"`
	GeneratedAt     string `json:"generated_at"`

	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	ProjectCRS  string `json:"project_crs"`

	RunID      string `json:"run_id"`
	RunStatus  string `json:"run_status"`
	ScenarioID string `json:"scenario_id"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`

	SourceCount        string `json:"source_count,omitempty"`
	ParkingSourceCount string `json:"parking_source_count,omitempty"`
	ReceiverCount      string `json:"receiver_count,omitempty"`
	GridWidth          string `json:"grid_width,omitempty"`
	GridHeight         string `json:"grid_height,omitempty"`
	OutputHash         string `json:"output_hash,omitempty"`

	// FacadeProposedCount, FacadeAssumedHeightCount and FacadeRejectedCount
	// are the run's facade receivers nobody confirmed and the rejected ones
	// it left out; AllowUnconfirmed says the run opted in to computing at the
	// first two. The report states them, so a result carries its caveat to a
	// reader who never sees the model.
	FacadeProposedCount      string `json:"facade_proposed_count,omitempty"`
	FacadeAssumedHeightCount string `json:"facade_assumed_height_count,omitempty"`
	FacadeRejectedCount      string `json:"facade_rejected_count,omitempty"`
	AllowUnconfirmed         bool   `json:"allow_unconfirmed,omitempty"`

	// SourceProposedCount and SourceRejectedCount are the sources mapped from
	// imagery the run computed although nobody confirmed them, and the
	// rejected ones it left out (P18 E2).
	SourceProposedCount string `json:"source_proposed_count,omitempty"`
	SourceRejectedCount string `json:"source_rejected_count,omitempty"`

	// LeftOutSourceCount is how many sources of other standards the run left
	// out of the model, empty when it left none out. Only the count: the run
	// summary does not name them, run.log does.
	LeftOutSourceCount string `json:"left_out_source_count,omitempty"`

	InputFiles      []inputFileView `json:"input_files"`
	ModelSourcePath string          `json:"model_source_path,omitempty"`
	ModelFeatureCnt string          `json:"model_feature_count,omitempty"`
	CountsByKind    []kindCountView `json:"counts_by_kind,omitempty"`

	StandardID      string `json:"standard_id"`
	StandardContext string `json:"standard_context,omitempty"`
	StandardVersion string `json:"standard_version"`
	StandardProfile string `json:"standard_profile,omitempty"`
	EvidenceTier    string `json:"evidence_tier"`

	StandardDataDigest string                  `json:"standard_data_digest"`
	StandardDataTables []standardDataTableView `json:"standard_data_tables"`

	Parameters []kvPairView    `json:"parameters"`
	Maps       []rasterMapView `json:"maps"`
	Indicators []indicatorView `json:"indicators"`
	// IndicatorSilentNote says, below the stats table, how many receivers of
	// each indicator were silent and so left out of its figures; empty, and
	// absent from the JSON, on a run without a silent receiver.
	IndicatorSilentNote string `json:"indicator_silent_note,omitempty"`
	// Rangier is the yard of a Schall 03 run over a Rangier- oder
	// Umschlagbahnhof; nil on any other run, whose report it leaves as it was.
	Rangier    *rangierView    `json:"schall03_rangier,omitempty"`
	Assessment *assessmentView `json:"assessment,omitempty"`
	QASuites   []qaSuiteView   `json:"qa_suites"`
	Notes      []string        `json:"notes,omitempty"`
}

type inputFileView struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type standardDataTableView struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

type kindCountView struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type kvPairView struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type rasterMapView struct {
	MetadataPath string `json:"metadata_path"`
	DataPath     string `json:"data_path"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Bands        int    `json:"bands"`
	// BandNames reads "name (unit)" per band — see bandsWithUnits for why the
	// unit is not a column of its own.
	BandNames string `json:"band_names,omitempty"`
}

type indicatorView struct {
	Indicator string `json:"indicator"`
	// Unit belongs on the row because it varies by row: beb-exposure lists
	// two decibel indicators beside six counts. A single unit above the table
	// was true of neither.
	Unit string `json:"unit"`
	// Min, Mean and Max are taken over the receivers with a level. They are
	// nil — null in the JSON, a dash in the renderings — for an indicator
	// silent at every receiver, where there is no level to take them over.
	Min  *float64 `json:"min"`
	Mean *float64 `json:"mean"`
	Max  *float64 `json:"max"`
	// SilentCount is how many receivers carried the silence sentinel rather
	// than a level for this indicator, and were left out of the figures.
	SilentCount int `json:"silent_count,omitempty"`
}

// rangierView is the yard section of a Schall 03 run's report. The numbers
// are rendered to strings here, once, so the three renderings cannot format
// a K_L differently.
type rangierView struct {
	Verification       string                  `json:"verification"`
	Combination        string                  `json:"combination"`
	Shares             string                  `json:"shares"`
	SourceCount        int                     `json:"source_count"`
	SourcesByKind      []kindCountView         `json:"sources_by_kind"`
	MovementTrackCount int                     `json:"movement_track_count"`
	LeftOutSourceCount int                     `json:"left_out_source_count"`
	Corrections        []rangierCorrectionView `json:"corrections"`
	Notes              []rangierNoteView       `json:"notes"`
}

type rangierCorrectionView struct {
	SourceID     string `json:"source_id"`
	Kind         string `json:"kind"`
	Tabelle11Row string `json:"tabelle11_row"`
	KL           string `json:"k_l_db"`
	KLA          string `json:"k_la_db"`
}

type rangierNoteView struct {
	SourceID string `json:"source_id"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// buildRangierView renders a run summary's yard for the report. A source
// Tabelle 11 has no row for reads "none" rather than row 0.
func buildRangierView(summary rangierSummaryEnvelope) *rangierView {
	view := &rangierView{
		Verification:       summary.Verification,
		Combination:        summary.Combination,
		SourceCount:        summary.SourceCount,
		SourcesByKind:      kindCountsFromMap(summary.SourcesByKind),
		MovementTrackCount: summary.MovementTrackCount,
		LeftOutSourceCount: summary.LeftOutSourceCount,
		Corrections:        make([]rangierCorrectionView, 0, len(summary.Corrections)),
		Notes:              make([]rangierNoteView, 0, len(summary.Notes)),
	}

	if len(summary.ShareIndicators) > 0 {
		view.Shares = fmt.Sprintf("%s (%s dB: no contribution at that receiver)",
			strings.Join(summary.ShareIndicators, ", "), formatDB(summary.NoContributionDB))
	}

	for _, correction := range summary.Corrections {
		row := "none"
		if correction.Tabelle11Row != 0 {
			row = strconv.Itoa(correction.Tabelle11Row)
		}

		view.Corrections = append(view.Corrections, rangierCorrectionView{
			SourceID:     correction.SourceID,
			Kind:         correction.Kind,
			Tabelle11Row: row,
			KL:           formatDB(correction.KLDB),
			KLA:          formatDB(correction.KLADB),
		})
	}

	for _, note := range summary.Notes {
		view.Notes = append(view.Notes, rangierNoteView(note))
	}

	return view
}

// formatDB writes a level or a correction in dB as briefly as it is exact.
func formatDB(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

type qaSuiteView struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Details string `json:"details,omitempty"`
}

type assessmentView struct {
	Law            string          `json:"law"`
	SourceStandard string          `json:"source_standard"`
	AssessedCount  int             `json:"assessed_count"`
	ExceedingCount int             `json:"exceeding_count"`
	SkippedCount   int             `json:"skipped_count"`
	Categories     []kindCountView `json:"categories,omitempty"`
	ExamplesDE     []string        `json:"examples_de,omitempty"`
}

func buildContext(opts BuildOptions, generatedAt time.Time) (reportContext, error) {
	ctx := reportContext{
		Title:           defaultReportTitle,
		TemplateVersion: reportTypstTemplateVersion,
		GeneratedAt:     generatedAt.Format(time.RFC3339),
		ProjectID:       opts.Project.ProjectID,
		ProjectName:     opts.Project.Name,
		ProjectCRS:      opts.Project.CRS,
		RunID:           opts.Run.ID,
		RunStatus:       opts.Run.Status,
		ScenarioID:      opts.Run.ScenarioID,
		StartedAt:       formatTime(opts.Run.StartedAt),
		FinishedAt:      formatTime(opts.Run.FinishedAt),
		StandardID:      opts.Run.Standard.ID,
		StandardContext: opts.Run.Standard.Context,
		StandardVersion: opts.Run.Standard.Version,
		StandardProfile: opts.Run.Standard.Profile,
		InputFiles:      make([]inputFileView, 0),
		Parameters:      make([]kvPairView, 0),
		Maps:            make([]rasterMapView, 0),
		Indicators:      make([]indicatorView, 0),
		Notes:           make([]string, 0),
	}

	err := applyProvenance(&ctx, opts.ProvenancePath)
	if err != nil {
		return reportContext{}, err
	}

	summary, hasSummary, err := loadRunSummary(opts.RunSummaryPath)
	if err != nil {
		return reportContext{}, err
	}

	if hasSummary {
		applyRunSummary(&ctx, summary)
	}

	modelDump, hasModelDump, err := loadModelDump(opts.ModelDumpPath)
	if err != nil {
		return reportContext{}, err
	}

	if hasModelDump {
		ctx.ModelSourcePath = modelDump.SourcePath
		ctx.ModelFeatureCnt = strconv.Itoa(modelDump.FeatureCount)
		ctx.CountsByKind = kindCountsFromMap(modelDump.CountsByKind)
	}

	table, hasTable, err := loadReceiverTable(opts.ReceiverTablePath)
	if err != nil {
		return reportContext{}, err
	}

	if hasTable {
		ctx.Indicators = buildIndicatorStats(table)
		ctx.IndicatorSilentNote = indicatorSilentNote(ctx.Indicators, len(table.Records))

		if ctx.ReceiverCount == "" {
			ctx.ReceiverCount = strconv.Itoa(len(table.Records))
		}
	}

	maps, err := loadRasterMaps(opts.BundleDir, opts.RasterMetaPaths)
	if err != nil {
		return reportContext{}, err
	}

	ctx.Maps = maps

	assessment, hasAssessment, err := loadAssessment(opts.AssessmentPath)
	if err != nil {
		return reportContext{}, err
	}

	if hasAssessment {
		ctx.Assessment = assessment
	}

	ctx.QASuites = normalizeQASuites(opts.QASuites)

	appendContextNotes(&ctx)

	return ctx, nil
}

// applyProvenance loads provenance data into the report context.
func applyProvenance(ctx *reportContext, provenancePath string) error {
	provenance, hasProvenance, err := loadProvenance(provenancePath)
	if err != nil {
		return err
	}

	ctx.EvidenceTier = UnknownEvidenceTier
	ctx.StandardDataDigest = NoStandardData
	ctx.StandardDataTables = []standardDataTableView{}

	if hasProvenance {
		if provenance.Standard.ID != "" {
			ctx.StandardID = provenance.Standard.ID
			ctx.StandardContext = provenance.Standard.Context
			ctx.StandardVersion = provenance.Standard.Version
			ctx.StandardProfile = provenance.Standard.Profile
		}

		ctx.AllowUnconfirmed = provenance.Metadata["allow_unconfirmed"] == "true"

		tier := strings.TrimSpace(provenance.Metadata[ProvenanceEvidenceTierKey])
		if tier != "" {
			ctx.EvidenceTier = tier
		}

		applyStandardData(ctx, provenance.StandardData)

		ctx.InputFiles = inputFilesFromHashes(provenance.InputHashes)
		ctx.Parameters = kvPairsFromMap(provenance.Parameters)
	}

	if len(ctx.Parameters) == 0 {
		ctx.Parameters = []kvPairView{{Key: "(none)", Value: ""}}
	}

	return nil
}

// applyStandardData renders the standard-data digest, which identifies the
// coefficient tables that produced the run's numbers.
//
// It is deliberately kept out of the "Input files" table: that table is built
// from provenance input_hashes, which is defined as input-file path to SHA-256,
// and an embedded coefficient table is not a file anyone supplied.
func applyStandardData(ctx *reportContext, ref *project.StandardDataRef) {
	if ref == nil || strings.TrimSpace(ref.Digest) == "" {
		return
	}

	algorithm := strings.TrimSpace(ref.Algorithm)
	if algorithm == "" {
		ctx.StandardDataDigest = ref.Digest
	} else {
		ctx.StandardDataDigest = algorithm + ":" + ref.Digest
	}

	tables := make([]standardDataTableView, 0, len(ref.Tables))
	for _, table := range ref.Tables {
		name := strings.TrimSpace(table.Name)
		if name == "" {
			continue
		}

		tables = append(tables, standardDataTableView{Name: name, Digest: strings.TrimSpace(table.Digest)})
	}

	sort.Slice(tables, func(i, j int) bool {
		return tables[i].Name < tables[j].Name
	})

	ctx.StandardDataTables = tables
}

// appendContextNotes appends the evidence-tier disclosure and the explanatory
// notes for missing report sections, in fixed order.
func appendContextNotes(ctx *reportContext) {
	if ctx.EvidenceTier == string(framework.EvidenceTierScaffold) {
		ctx.Notes = append(ctx.Notes, "This run used a scaffold-tier standards module: it carries no normative coefficients, its base levels are invented, and its levels are not usable for assessment.")
	}

	if note := unconfirmedFacadeNote(*ctx); note != "" {
		ctx.Notes = append(ctx.Notes, note)
	}

	if note := unconfirmedSourceNote(*ctx); note != "" {
		ctx.Notes = append(ctx.Notes, note)
	}

	if len(ctx.Maps) == 0 {
		ctx.Notes = append(ctx.Notes, "No raster map artifacts were found in the export bundle.")
	}

	if len(ctx.Indicators) == 0 {
		ctx.Notes = append(ctx.Notes, "No receiver table statistics were available.")
	}

	if len(ctx.InputFiles) == 0 {
		ctx.Notes = append(ctx.Notes, "No input hashes were found in provenance.")
	}

	if ctx.Assessment == nil && (ctx.StandardID == "rls19-road" || ctx.StandardID == "schall03") {
		ctx.Notes = append(ctx.Notes, "No 16. BImSchV assessment artifact was generated. This usually means the run used no explicit receivers with area-category properties.")
	}
}

// unconfirmedSourceNote says how many of the run's sources mapped from
// imagery nobody confirmed, and how many rejected ones it left out, or ""
// when there were none. It names the opt-in only when the facade note has
// not already: one run, one opt-in.
func unconfirmedSourceNote(ctx reportContext) string {
	var sentences []string

	if ctx.SourceProposedCount != "" {
		sentences = append(sentences, fmt.Sprintf(
			"This run computed %s proposed source(s): nobody has confirmed these sources, so levels computed from them are not an assessment.",
			ctx.SourceProposedCount,
		))

		facadeNamedIt := ctx.FacadeProposedCount != "" || ctx.FacadeAssumedHeightCount != ""
		if ctx.AllowUnconfirmed && !facadeNamedIt {
			sentences = append(sentences, "The run was started with --allow-unconfirmed.")
		}
	}

	if ctx.SourceRejectedCount != "" {
		sentences = append(sentences, ctx.SourceRejectedCount+" rejected source(s) were left out.")
	}

	return strings.Join(sentences, " ")
}

// unconfirmedFacadeNote says how many of the run's facade receivers nobody
// confirmed, and how many rejected ones it left out, or "" when there were
// none to mention. Each part is stated only when its count is: a run over
// confirmed points that left rejected ones out computed at nothing
// unconfirmed, and must not say so.
func unconfirmedFacadeNote(ctx reportContext) string {
	var computed []string

	if ctx.FacadeProposedCount != "" {
		computed = append(computed, ctx.FacadeProposedCount+" proposed facade receiver(s)")
	}

	if ctx.FacadeAssumedHeightCount != "" {
		computed = append(computed, ctx.FacadeAssumedHeightCount+" facade receiver(s) with an assumed slab height")
	}

	var sentences []string

	if len(computed) > 0 {
		sentences = append(sentences, fmt.Sprintf(
			"This run computed at %s: nobody has confirmed where these Immissionsorte are, so their levels are not an assessment of them.",
			strings.Join(computed, " and "),
		))

		if ctx.AllowUnconfirmed {
			sentences = append(sentences, "The run was started with --allow-unconfirmed.")
		}
	}

	if ctx.FacadeRejectedCount != "" {
		sentences = append(sentences, ctx.FacadeRejectedCount+" rejected facade receiver(s) were left out.")
	}

	return strings.Join(sentences, " ")
}

func normalizeQASuites(in []QASuiteStatus) []qaSuiteView {
	if len(in) == 0 {
		return []qaSuiteView{
			{
				Name:    "acceptance-baseline",
				Status:  "not_configured",
				Details: "No QA suite artifacts were found for this run.",
			},
		}
	}

	out := make([]qaSuiteView, 0, len(in))
	for _, suite := range in {
		name := strings.TrimSpace(suite.Name)
		status := strings.TrimSpace(suite.Status)

		if name == "" {
			continue
		}

		if status == "" {
			status = "unknown"
		}

		out = append(out, qaSuiteView{
			Name:    name,
			Status:  status,
			Details: strings.TrimSpace(suite.Details),
		})
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})

	if len(out) == 0 {
		return []qaSuiteView{
			{
				Name:    "acceptance-baseline",
				Status:  "not_configured",
				Details: "No QA suite artifacts were found for this run.",
			},
		}
	}

	return out
}

func inputFilesFromHashes(hashes map[string]string) []inputFileView {
	if len(hashes) == 0 {
		return []inputFileView{}
	}

	keys := make([]string, 0, len(hashes))
	for key := range hashes {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	out := make([]inputFileView, 0, len(keys))
	for _, key := range keys {
		out = append(out, inputFileView{
			Path:   key,
			SHA256: hashes[key],
		})
	}

	return out
}
