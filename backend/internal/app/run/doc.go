// Package run is the run pipeline: it loads a project's model, settles the
// receivers, computes one standard over them and records the run with its
// results, log and provenance.
//
// It knows nothing of a command line. Whoever starts a run fills in a Request,
// which NewRequest seeds with the defaults, settles it with Resolve, and hands
// what that returns to Execute, or to Estimate for what the run would cost.
// Resolve reads no project, so a caller can state the standard's evidence tier
// before it opens one.
//
// Nothing here writes to stdout or stderr: a run's log goes to its own run.log,
// and what a person sees of a run is the caller's to say.
//
// Error operations are still named cli.…, as they were when this code was part
// of the command line: `aconiq serve` hands them to its clients word for word.
package run
