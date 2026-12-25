// Package modules binds each standard to the run pipeline: one Module per
// standard, holding its descriptor and everything a run of it needs — the
// parameters it reads, how its sources are extracted from the model, how it is
// computed and estimated, what it records in provenance and how its results are
// written.
//
// The standards themselves live in the packages below internal/standards and
// know nothing of a model file or a run directory. What is here is the
// translation between the two. The pipeline is internal/app/run: it loads the
// project, calls a Module and records what came back. It names no standard.
//
// The contract is here rather than in framework because it needs facadeset,
// which imports framework, and because the WebAssembly kernel links framework
// and must not link this.
//
// Error operations are named cli.…, as they were when this code was part of the
// command line: `aconiq serve` hands them to its clients word for word.
package modules
