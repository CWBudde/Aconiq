package reporting

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	typst "github.com/Dadido3/go-typst"
	"github.com/aconiq/backend/internal/atomicfile"
)

const reportTypstTemplateVersion = "report-pdf-v1"

type PDFCompiler interface {
	Compile(input io.Reader, output io.Writer, options *typst.OptionsCompile) error
}

func writeTypst(path string, ctx reportContext) error {
	source, err := renderTypstSource(ctx)
	if err != nil {
		return err
	}

	err = atomicfile.WriteFile(path, source)
	if err != nil {
		return fmt.Errorf("write report typst %s: %w", path, err)
	}

	return nil
}

// writePDF streams the compiler's output straight into path, so a compile that
// fails part-way leaves a partial PDF there. It is the one report writer not
// replaced through atomicfile: the compiler wants an io.Writer, and atomicfile
// takes a finished buffer.
func writePDF(path string, ctx reportContext, generatedAt time.Time, opts BuildOptions) (err error) {
	source, err := renderTypstSource(ctx)
	if err != nil {
		return err
	}

	out, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create report pdf %s: %w", path, err)
	}

	defer func() {
		if cerr := out.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close report pdf %s: %w", path, cerr)
		}
	}()

	compiler := opts.PDFCompiler
	if compiler == nil {
		compiler = typst.CLI{
			ExecutablePath:   opts.TypstExecutable,
			WorkingDirectory: opts.BundleDir,
		}
	}

	err = compiler.Compile(bytes.NewReader(source), out, &typst.OptionsCompile{
		Format:            typst.OutputFormatPDF,
		CreationTime:      generatedAt.UTC(),
		IgnoreSystemFonts: true,
		Jobs:              1,
	})
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("compile report pdf %s: typst executable not found in PATH", path)
		}

		return fmt.Errorf("compile report pdf %s: %w", path, err)
	}

	return nil
}

func renderTypstSource(ctx reportContext) ([]byte, error) {
	var markup bytes.Buffer

	err := typst.InjectValues(&markup, map[string]any{
		"report": ctx,
	})
	if err != nil {
		return nil, fmt.Errorf("inject typst report context: %w", err)
	}

	markup.WriteString(reportTypstTemplate)

	return markup.Bytes(), nil
}

const reportTypstTemplate = `

#let report-title(report) = if report.ProjectName != "" {
  report.Title + " - " + report.ProjectName
} else {
  report.Title
}

#let labeled-list(items) = list(..items)

#let template(report) = {
  set page(
    paper: "a4",
    margin: (top: 18mm, bottom: 18mm, left: 18mm, right: 18mm),
  )
  set text(size: 10pt)
  set par(leading: 0.65em)
  set heading(numbering: "1.")
  show heading.where(level: 1): set text(size: 18pt)
  show heading.where(level: 2): set text(size: 12pt)
  [= #report-title(report)]
  [Generated: #report.GeneratedAt]
  [Template version: #report.TemplateVersion]

  [== Input overview]
  labeled-list((
    [Project: #report.ProjectName],
    [Project ID: #report.ProjectID],
    [CRS: #report.ProjectCRS],
    [Run: #report.RunID],
    [Run status: #report.RunStatus],
    [Scenario: #report.ScenarioID],
    [Started: #report.StartedAt],
    [Finished: #report.FinishedAt],
    ..if report.SourceCount != "" { ([Source count: #report.SourceCount],) } else { () },
    ..if report.ParkingSourceCount != "" { ([Parking source count: #report.ParkingSourceCount],) } else { () },
    ..if report.LeftOutSourceCount != "" { ([Sources of other standards left out: #report.LeftOutSourceCount],) } else { () },
    ..if report.ReceiverCount != "" { ([Receiver count: #report.ReceiverCount],) } else { () },
    ..if report.GridWidth != "" { ([Grid width: #report.GridWidth],) } else { () },
    ..if report.GridHeight != "" { ([Grid height: #report.GridHeight],) } else { () },
    ..if report.OutputHash != "" { ([Output hash: #report.OutputHash],) } else { () },
    ..if report.ModelFeatureCnt != "" { ([Model features: #report.ModelFeatureCnt],) } else { () },
    ..if report.ModelSourcePath != "" { ([Model source path: #report.ModelSourcePath],) } else { () },
  ))

  if report.CountsByKind.len() > 0 [
    #for entry in report.CountsByKind [
      - #entry.Kind: #entry.Count
    ]
  ]

  if report.InputFiles.len() > 0 [
    #for entry in report.InputFiles [
      - #entry.Path (sha256=#entry.SHA256)
    ]
  ] else [
    No input hashes were available.
  ]

  [== Standard ID + version/profile + parameters]
  labeled-list((
    [Standard ID: #report.StandardID],
    [Standard context: #report.StandardContext],
    [Standard version: #report.StandardVersion],
    [Standard profile: #report.StandardProfile],
    [Evidence tier: #report.EvidenceTier],
    [Standard data digest: #report.StandardDataDigest],
  ))

  if report.StandardDataTables.len() > 0 [
    #for entry in report.StandardDataTables [
      - #entry.Name (sha256=#entry.Digest)
    ]
  ]

  for entry in report.Parameters [
    - #entry.Key: #entry.Value
  ]

  [== Maps/images]
  if report.Maps.len() > 0 [
    #for item in report.Maps [
      - #item.MetadataPath -> #item.DataPath, #item.Width x #item.Height, #item.Bands band(s)#if item.BandNames != "" { ", bands " + item.BandNames }
    ]
  ] else [
    No map/image artifacts were available for this run export.
  ]

  [== Tables (receiver stats)]
  if report.Indicators.len() > 0 [
    #for indicator in report.Indicators [
      - #indicator.Indicator#if indicator.Unit != "" { " (" + indicator.Unit + ")" }: #if indicator.Min == none [no level] else [min #indicator.Min, mean #indicator.Mean, max #indicator.Max]
    ]
    #if report.IndicatorSilentNote != "" [#report.IndicatorSilentNote]
  ] else [
    No receiver statistics were available.
  ]

  if report.Rangier != none {
    [== Schall 03 Rangier- und Umschlagbahnhof]
    labeled-list((
      [Verification: #report.Rangier.Verification],
      [#report.Rangier.Combination],
      ..if report.Rangier.Shares != "" { ([Shares beside the totals: #report.Rangier.Shares],) } else { () },
      [Rangier sources: #report.Rangier.SourceCount],
      ..report.Rangier.SourcesByKind.map(entry => [#entry.Kind: #entry.Count]),
      [Yard movement tracks: #report.Rangier.MovementTrackCount],
      [Sources of other standards left out: #report.Rangier.LeftOutSourceCount],
    ))
    for entry in report.Rangier.Corrections [
      - #entry.SourceID (#entry.Kind): Tabelle 11 row #entry.Tabelle11Row, #("K_L " + entry.KL + " dB, K_LA " + entry.KLA + " dB")
    ]
    for note in report.Rangier.Notes [
      - #note.SourceID #raw(note.Code): #note.Message
    ]
  }

  if report.Assessment != none [
    [== 16. BImSchV assessment]
    labeled-list((
      [Law: #report.Assessment.Law],
      [Source standard: #report.Assessment.SourceStandard],
      [Assessed receivers: #report.Assessment.AssessedCount],
      [Receivers with threshold exceedance: #report.Assessment.ExceedingCount],
      [Skipped receivers: #report.Assessment.SkippedCount],
    ))
    if report.Assessment.Categories.len() > 0 [
      #for category in report.Assessment.Categories [
        - #category.Kind: #category.Count
      ]
    ]
    if report.Assessment.ExamplesDE.len() > 0 [
      #for example in report.Assessment.ExamplesDE [
        - #example
      ]
    ]
  ]

  [== QA status (which suites passed)]
  for suite in report.QASuites [
    - #suite.Name: #suite.Status#if suite.Details != "" { " (" + suite.Details + ")" }
  ]

  if report.Notes.len() > 0 [
    [== Notes]
    #for note in report.Notes [
      - #note
    ]
  ]
}

#show: doc => template(report)
`
