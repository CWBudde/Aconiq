//go:build js && wasm

// Package main is the WebAssembly entry point for the Aconiq computation kernel.
// It exposes the noise calculation functions to JavaScript via window.aconiq.
//
// Usage from JavaScript:
//
//	const result = await window.aconiq.rls19Road(JSON.stringify({
//	  receivers: [{ id: "R1", point: { x: 0, y: 100 }, height_m: 4 }],
//	  sources:   [...],
//	  barriers:  [...],
//	  config:    { SegmentLengthM: 10, MinDistanceM: 1, ReceiverHeightM: 4 }
//	}), (done, total) => console.log(done, "of", total));
//	const outputs = JSON.parse(result); // []ReceiverOutput
//
// The progress callback is optional; see rls19RoadFunc.
//
// Coordinates must be in a metric CRS before they reach rls19Road — see
// aconiq.transform, and internal/wasmkernel for why.
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"
	"time"

	"github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/wasmkernel"
)

// prepareComputeRequest parses a request against the kernel's terrain; see
// wasmkernel.PrepareComputeRequest, which every compute export shares so they
// cannot come to disagree about what a request means.
func prepareComputeRequest(input string) (wasmkernel.ComputeRequest, error) {
	req, err := wasmkernel.PrepareComputeRequest([]byte(input))
	if err != nil {
		return wasmkernel.ComputeRequest{}, fmt.Errorf("%w", err)
	}

	return req, nil
}

// rls19RoadFunc computes RLS-19 road traffic noise levels.
// Signature: (request: string, onProgress?: (done, total) => void)
// => Promise<string> (JSON).
//
// The second argument is how a run reports how far it has got. It is optional
// because the callers that do not draw a bar should not pay for one, and
// because the export took exactly one argument until the kernel moved off the
// main thread: `kernel.worker.ts` still makes a one-argument call unless its
// caller asked for progress.
//
// The computation and every progress report it makes run on the worker's only
// thread, synchronously, inside the Promise executor — an executor runs
// synchronously, which is the whole reason the kernel needed a thread of its
// own. There is therefore nothing to gain from a goroutine: GOMAXPROCS is 1
// under js/wasm, so one would move the same work behind a scheduler and hand
// the caller a longer stack to read. The worker's own handler is a throttled
// postMessage, which queues a message rather than waiting on an event loop, so
// reporting synchronously into it does not stall the walk.
func rls19RoadFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 && len(args) != 2 {
		return jsReject("rls19Road: expected 1 or 2 arguments (string request JSON, optional progress callback)")
	}

	onProgress := js.Undefined()

	if len(args) == 2 {
		if args[1].Type() != js.TypeFunction {
			return jsReject("rls19Road: expected the second argument to be a progress callback function")
		}

		onProgress = args[1]
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		req, err := prepareComputeRequest(input)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19Road: %v", err)))

			return nil
		}

		// Chunked so the walk can report between chunks. The chunk size is
		// wasmkernel's default: it decides where the walk pauses and nothing
		// else, because the scene is receiver-independent and every receiver
		// is computed from it alone.
		outputs, err := wasmkernel.ComputeRLS19Road(
			req.Receivers, req.Sources, req.Barriers, req.Config,
			0, progressReporter(onProgress),
		)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19Road: computation error: %v", err)))
			return nil
		}

		out, err := json.Marshal(outputs)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19Road: marshal error: %v", err)))
			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))
		return nil
	}))
}

// rls19RoadShardFunc computes one Worker's share of an RLS-19 road run.
//
// Same request shape as rls19Road, plus a `shard` of {index, count}, and it
// resolves to a JSON array of {chunk, start, outputs} rather than a flat
// receiver list. The client sorts those by `chunk` and concatenates: the
// order four Workers reply in is the order the machine happened to schedule
// them, and docs/policies/determinism.md requires the merge to be
// independent of that.
//
// A separate export rather than a field on rls19Road, although the request
// already carries the shard: the two resolve to different shapes, and an
// export whose return type depends on whether a field was set is a contract
// nobody can read off the call site.
//
// progress reports this shard's own receivers. Summing the shards is the
// client's job, because only it knows the run's total.
func rls19RoadShardFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 && len(args) != 2 {
		return jsReject("rls19RoadShard: expected 1 or 2 arguments (string request JSON, optional progress callback)")
	}

	onProgress := js.Undefined()

	if len(args) == 2 {
		if args[1].Type() != js.TypeFunction {
			return jsReject("rls19RoadShard: expected the second argument to be a progress callback function")
		}

		onProgress = args[1]
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		req, err := prepareComputeRequest(input)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19RoadShard: %v", err)))

			return nil
		}

		if req.Shard == nil {
			reject.Invoke(js.ValueOf("rls19RoadShard: the request carries no shard; use rls19Road for a whole run"))

			return nil
		}

		chunks, err := wasmkernel.ComputeRLS19RoadShard(
			req.Receivers, req.Sources, req.Barriers, req.Config,
			*req.Shard, 0, progressReporter(onProgress),
		)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19RoadShard: computation error: %v", err)))

			return nil
		}

		out, err := json.Marshal(chunks)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19RoadShard: marshal error: %v", err)))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// rls19RoadGridFunc computes an RLS-19 road run whose receivers came as a
// grid descriptor, whole or one Worker's shard of it.
// Signature: (request: string, onProgress?: (done, total) => void)
// => Promise<string> (JSON [{chunk, start, outputs: ReceiverIndicators[]}]).
//
// The request is rls19Road's with `grid` in place of `receivers`, and an
// optional `shard`. It always answers in chunks — one for the whole run, the
// shard's own otherwise — and never echoes a receiver: the caller sent six
// numbers and rebuilds every receiver from them. A separate export, for the
// reason rls19RoadShard is one: its answer has its own shape, and an export
// whose return type depends on a field is a contract nobody can read off the
// call site.
func rls19RoadGridFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 && len(args) != 2 {
		return jsReject("rls19RoadGrid: expected 1 or 2 arguments (string request JSON, optional progress callback)")
	}

	onProgress := js.Undefined()

	if len(args) == 2 {
		if args[1].Type() != js.TypeFunction {
			return jsReject("rls19RoadGrid: expected the second argument to be a progress callback function")
		}

		onProgress = args[1]
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		req, err := prepareComputeRequest(input)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19RoadGrid: %v", err)))

			return nil
		}

		chunks, err := wasmkernel.ComputeRLS19RoadGrid(req, 0, progressReporter(onProgress))
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19RoadGrid: computation error: %v", err)))

			return nil
		}

		out, err := json.Marshal(chunks)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("rls19RoadGrid: marshal error: %v", err)))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// estimateRequest is a run's request plus how the browser would run it.
type estimateRequest struct {
	// Workers is the size of the Worker pool the run would be sharded over.
	Workers int `json:"workers"`

	// BudgetMS is the probe's wall-clock budget; zero takes
	// wasmkernel.EstimateBudget.
	BudgetMS int `json:"budget_ms"`
}

// estimateFunc says what an RLS-19 run will cost before it is started.
// Signature: (request: string) => Promise<string> (runestimate.Estimate JSON)
//
// The request is rls19Road's, plus `workers` and `budget_ms`, and goes
// through the same prepareComputeRequest, so the estimate prices the run that
// request would start. The answer is the JSON `aconiq run --estimate` and
// `POST /api/v1/runs/estimate` answer with, from the same Go code.
func estimateFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("estimate: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		req, err := prepareComputeRequest(input)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("estimate: %v", err)))

			return nil
		}

		var extra estimateRequest
		if err := json.Unmarshal([]byte(input), &extra); err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("estimate: invalid input JSON: %v", err)))

			return nil
		}

		estimate, err := wasmkernel.EstimateRLS19Road(
			req.Receivers, req.Sources, req.Barriers, req.Config,
			extra.Workers, time.Duration(extra.BudgetMS)*time.Millisecond,
		)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("estimate: %v", err)))

			return nil
		}

		out, err := json.Marshal(estimate)
		if err != nil {
			reject.Invoke(js.ValueOf(fmt.Sprintf("estimate: marshal error: %v", err)))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// progressReporter turns the caller's JavaScript callback into the function
// wasmkernel.ComputeRLS19Road reports through, or nil when there was none.
//
// nil rather than a callback that does nothing: the compute loop checks for it
// once per chunk, and a one-argument call should cost nothing at all.
func progressReporter(callback js.Value) func(done, total int) {
	if callback.Type() != js.TypeFunction {
		return nil
	}

	// A listener that threw once will throw again on every chunk for the rest
	// of the run, so it is called until it does and then not again.
	live := true

	return func(done, total int) {
		if !live {
			return
		}

		live = invokeQuietly(callback, done, total)
	}
}

// invokeQuietly calls a JavaScript function and contains an exception, saying
// whether it got through.
//
// Containing it is not defensiveness for its own sake. js.Value.Invoke turns a
// JavaScript exception into a Go panic, and a panic out of a js.Func is caught
// by nothing: wasm_exec.js resumes the Go scheduler and reads `event.result`
// afterwards, with no throw hook in between, so the panic ends the program and
// every later call into the kernel answers "Go program has already exited".
// Progress is cosmetic, and a progress bar must not be able to kill the
// computation it is drawing.
func invokeQuietly(callback js.Value, args ...any) (delivered bool) {
	defer func() {
		if recover() != nil {
			delivered = false
		}
	}()

	callback.Invoke(args...)

	return true
}

// transformFunc projects a batch of coordinates between two CRS.
// Takes a single JSON string argument, returns a Promise<string> (JSON),
// mirroring rls19Road so a caller has one calling convention to learn.
//
// This is what keeps browser mode out of degrees: `internal/geo` is already
// linked into this binary, so exposing the transform costs a registration line
// rather than a second transverse-Mercator implementation in TypeScript — and
// the browser therefore projects through the same series the CLI does, by
// construction.
func transformFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("transform: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.Transform([]byte(input))
		if err != nil {
			// Verbatim: geo.ComputeCRSForGeographic's refusal names the zone and
			// says what to do about it, and browser mode must refuse a site in
			// the same words `aconiq run` does.
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// maskFootprintsFunc answers which receivers stand inside a building.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like transform, for the same reason: a city-sized grid against a
// few thousand footprints is not work to hand back on the caller's stack.
func maskFootprintsFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("maskFootprints: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.MaskFootprints([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// reviewSourcesFunc settles which of a run's sources it computes: a rejected
// source is left out, and a normative run over a proposed one is refused
// unless it opted in (P18 E2).
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like customReceivers, which it precedes in every browser run; a
// refusal rejects with the words `aconiq run` refuses in.
func reviewSourcesFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("reviewSources: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.ReviewSources([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// rls19RoadSceneFunc reads a run's model into the scene the run computes.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like customReceivers: it reads the whole model. A refusal rejects
// with the words `aconiq run` refuses in.
func rls19RoadSceneFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("rls19RoadScene: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	executor := js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.RLS19RoadScene([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	})
	// Released, as in validateModelFunc: every run and every estimate asks this,
	// and the function holds the whole model.
	defer executor.Release()

	return js.Global().Get("Promise").New(executor)
}

// rls19SourceExtentFunc answers the extent an automatic RLS-19 grid is laid
// around, for a model that may not be ready to run.
// Signature: (json: string) => Promise<string> (JSON {extent})
//
// A Promise like validateModel, whose Worker it is asked in: the run dialog
// previews a grid while another run computes.
func rls19SourceExtentFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("rls19SourceExtent: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	executor := js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.RLS19SourceExtent([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	})
	// Released, as in validateModelFunc: the function holds the whole model.
	defer executor.Release()

	return js.Global().Get("Promise").New(executor)
}

// receiverGroundFunc answers the ground a compute request's receivers stand on.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like rls19RoadScene: it reads the whole request.
func receiverGroundFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("receiverGround: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	executor := js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.ReceiverGround([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	})
	// Released, as in validateModelFunc: the function holds the whole request.
	defer executor.Release()

	return js.Global().Get("Promise").New(executor)
}

// customReceiversFunc settles a custom run's receivers: which of the placed
// points a run keeps, and whether it may run at all.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like facadeReceivers, for the same reason: it validates the
// model's facade links against every building. A refusal rejects with the
// words `aconiq run --receiver-mode custom` refuses in.
func customReceiversFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("customReceivers: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.CustomReceivers([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// facadeReceiversFunc places a facade run's receivers.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like maskFootprints: a block of buildings, each storey of each
// facade sampled, is not work to hand back on the caller's stack. A refusal —
// an unconfirmed normative run, an address two buildings share — rejects with
// the words `aconiq run` refuses in.
func facadeReceiversFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("facadeReceivers: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.FacadeReceivers([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// facadeElevationFunc unfolds a building into its facades, storeys and
// windows for the elevation view.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like facadeReceivers: it validates the whole model to say what is
// wrong with each window, which is not work to hand back on the caller's
// stack. A refusal — a building not in the model, a site with no compute CRS —
// rejects with the words POST /api/v1/facades/elevation answers in.
func facadeElevationFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("facadeElevation: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.FacadeElevation([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// placeWindowFunc places a window drawn or moved in the elevation view.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like facadeElevation, which it follows: a refusal — an edge the
// building does not have, a window its edge has no room for — rejects with
// the words POST /api/v1/facades/window answers in.
func placeWindowFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("placeWindow: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.PlaceWindow([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// validateModelFunc checks the workspace for the model editor.
// Signature: (model: string, crs: string) => Promise<string> (JSON {report} or {unreadable})
//
// A Promise like the others, though the check runs inside its executor: on a
// district it takes long enough that the frontend asks it of a Worker of its
// own (validation-kernel.ts), so findings arrive while a run computes.
func validateModelFunc(_ js.Value, args []js.Value) any {
	if len(args) != 2 {
		return jsReject("validateModel: expected 2 arguments (string GeoJSON model, string crs)")
	}

	model, crs := args[0].String(), args[1].String()

	executor := js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.ValidateModel([]byte(model), crs)
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	})
	// Released, because this export is called on every edit for as long as the
	// tab is open, and the function holds the whole model it was called with.
	// The constructor has run it by the time it returns.
	defer executor.Release()

	return js.Global().Get("Promise").New(executor)
}

// splitRoadFunc splits one road source into a feature per direction group.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like placeWindow, which it follows: the request names the CRS the
// feature is in and the answer is in it; a refusal — a source that is no
// LineString road, a lane count below 1, a share outside (0, 1) — rejects
// with the words POST /api/v1/sources/split-road answers in.
func splitRoadFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("splitRoad: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.SplitRoad([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// rectifyFacadeFunc solves the homography that draws a photo of a facade
// onto the elevation view, from the four corners clicked in it.
// Signature: (json: string) => Promise<string> (JSON)
//
// A Promise like placeWindow, which the elevation view awaits beside it: a
// refusal — corners that are no convex quadrilateral, a mirrored photo —
// rejects with the words POST /api/v1/facades/rectify answers in. Only the
// point pairs cross; the photo never reaches the kernel.
func rectifyFacadeFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("rectifyFacade: expected exactly 1 JSON string argument")
	}

	input := args[0].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.RectifyFacade([]byte(input))
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// contoursFunc traces ISO-band contour lines over a run's raster.
// Signature: (payload: Uint8Array, request: string) => Promise<string> (JSON)
//
// The raster values arrive as bytes rather than inside the JSON because a
// 500x500 two-band grid is four megabytes of float64: rendering those as JSON
// numbers and parsing them back would cost more than the tracing does. The
// sidecar metadata that says how to read them travels in the request, which is
// why this entry point takes two arguments where transform takes one.
//
// It answers with a Promise, like rls19Road and transform and unlike
// standards: marching squares over that grid is not work to do inside a
// synchronous call. jsReject is therefore the right refusal here and the wrong
// one for a synchronous export, which has an error channel of its own — see
// syncThrowSource.
func contoursFunc(_ js.Value, args []js.Value) any {
	if len(args) != 2 {
		return jsReject("contours: expected 2 arguments (Uint8Array payload, string request JSON)")
	}

	jsArr := args[0]
	length := jsArr.Get("byteLength").Int()
	payload := make([]byte, length)
	js.CopyBytesToGo(payload, jsArr)

	input := args[1].String()

	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.Contours(payload, []byte(input))
		if err != nil {
			// Verbatim, as in transformFunc: contour.FromRaster's refusals are
			// the ones `aconiq export` and the API print, and a reader
			// comparing browser mode against a bundle has to read the same
			// sentence in both.
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	}))
}

// standardsFunc returns the standards this kernel can run, in the same JSON
// shape `GET /api/v1/standards` answers with.
// Signature: () => string (JSON), throws on failure
//
// Unlike defaultConfig/health/projectStatus below, the marshal error is not
// swallowed: an empty standards list renders the run page unusable, and a
// silent one would look like a kernel that supports nothing. It reaches the
// caller as a thrown Error, which is what `kernel.worker.ts` catches around
// the handshake — see syncThrowSource for how a Go function manages to throw.
func standardsFunc(_ js.Value, _ []js.Value) any {
	out, err := wasmkernel.StandardsJSON()
	if err != nil {
		return jsError(fmt.Sprintf("standards: marshal error: %v", err))
	}

	return js.ValueOf(string(out))
}

// loadTerrainFunc loads a GeoTIFF terrain model from a Uint8Array.
// Signature: (data: Uint8Array, crs: string) => string (terrain.Info JSON),
// throws on failure — see syncThrowSource.
//
// The CRS is a second argument rather than something the kernel works out: the
// file may name none, or a wrong one, and the request that later queries it
// carries coordinates that name no CRS either. terrainCRS answers what the file
// names; the user decides, so the caller states it.
func loadTerrainFunc(_ js.Value, args []js.Value) any {
	if len(args) != 2 {
		return jsError("loadTerrain: expected 2 arguments (Uint8Array data, string crs)")
	}

	jsArr := args[0]
	length := jsArr.Get("byteLength").Int()
	buf := make([]byte, length)
	js.CopyBytesToGo(buf, jsArr)

	info, err := wasmkernel.LoadTerrain(buf, args[1].String())
	if err != nil {
		return jsError(fmt.Sprintf("loadTerrain: %v", err))
	}

	return js.ValueOf(string(info))
}

// terrainCRSFunc answers which CRS a GeoTIFF names, without loading it.
// Signature: (data: Uint8Array) => Promise<string> (JSON {named, choices})
//
// A Promise like validateModel, whose Worker it is asked in: the import form
// needs the answer while a run occupies the compute kernel.
func terrainCRSFunc(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return jsReject("terrainCRS: expected exactly 1 argument (Uint8Array data)")
	}

	data := make([]byte, args[0].Get("byteLength").Int())
	js.CopyBytesToGo(data, args[0])

	executor := js.FuncOf(func(_ js.Value, promArgs []js.Value) any {
		resolve, reject := promArgs[0], promArgs[1]

		out, err := wasmkernel.TerrainCRS(data)
		if err != nil {
			reject.Invoke(js.ValueOf(err.Error()))

			return nil
		}

		resolve.Invoke(js.ValueOf(string(out)))

		return nil
	})
	// Released, as in validateModelFunc: the function holds the whole file.
	defer executor.Release()

	return js.Global().Get("Promise").New(executor)
}

// clearTerrainFunc removes the currently loaded terrain model.
func clearTerrainFunc(_ js.Value, _ []js.Value) any {
	wasmkernel.ClearTerrain()

	return js.Undefined()
}

// defaultConfigFunc returns the default PropagationConfig as a JSON string.
func defaultConfigFunc(_ js.Value, _ []js.Value) any {
	cfg := road.DefaultPropagationConfig()
	out, _ := json.Marshal(cfg)
	return js.ValueOf(string(out))
}

// healthFunc returns a static health response for the WASM demo environment.
// Signature: () => string (JSON)
func healthFunc(_ js.Value, _ []js.Value) any {
	type healthResp struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		Time    string `json:"time"`
	}
	resp := healthResp{
		Status:  "ok",
		Version: "wasm",
		Time:    time.Now().UTC().Format(time.RFC3339),
	}
	out, _ := json.Marshal(resp)
	return js.ValueOf(string(out))
}

// projectStatusFunc returns a stub project status for the WASM demo environment.
// Signature: () => string (JSON)
func projectStatusFunc(_ js.Value, _ []js.Value) any {
	type projectResp struct {
		ProjectID       string `json:"project_id"`
		Name            string `json:"name"`
		ProjectPath     string `json:"project_path"`
		ManifestVersion int    `json:"manifest_version"`
		CRS             string `json:"crs"`
		ScenarioCount   int    `json:"scenario_count"`
		RunCount        int    `json:"run_count"`
	}
	resp := projectResp{
		Name:            "(browser demo)",
		ManifestVersion: 1,
		CRS:             "—",
	}
	out, _ := json.Marshal(resp)
	return js.ValueOf(string(out))
}

func jsReject(msg string) js.Value {
	return js.Global().Get("Promise").Call("reject", js.ValueOf(msg))
}

// jsError is what a *synchronous* export returns in place of its JSON when it
// fails. throwingSyncExport turns it into a throw.
//
// An Error rather than a bare string, unlike jsReject: the string is what the
// asynchronous exports have always rejected with and `kernel-error.ts`
// normalises either, but a value that has to survive a `result instanceof
// Error` test on the way out has to be one.
func jsError(msg string) js.Value {
	return js.Global().Get("Error").New(msg)
}

// syncThrowSource is the JavaScript half of the synchronous exports' error
// channel: given a Go function, it returns one that rethrows what the Go
// function returned, if that turns out to be an Error.
//
// It is in JavaScript because a Go function cannot throw. syscall/js turns a
// JavaScript exception into a Go panic, and a panic out of a js.Func is caught
// by nothing — wasm_exec.js resumes the Go scheduler and then reads
// `event.result`, with no throw hook in between — so the panic ends the
// program, the call evaluates to `undefined`, and every later call into the
// kernel answers "Go program has already exited". One JavaScript frame above
// the Go function is the nearest place a throw can actually happen.
//
// What it replaces is a genuine defect: standards and loadTerrain used to
// report failure with jsReject, a rejected *Promise*. A synchronous caller
// that JSON.parses the result got "[object Promise]" — `kernel-node.ts` does
// exactly that — and the rejection nobody awaited surfaced as an unhandled
// one. Both callers already expect a throw: `kernel.worker.ts` wraps the
// handshake's standards() in a try/catch, and reaches loadTerrain() through an
// async function.
//
// The sentence crosses verbatim. serializeKernelError reads `.message` off an
// Error, and these messages are the ones `aconiq run` prints.
const syncThrowSource = `
	return function () {
		const result = call.apply(null, arguments);
		if (result instanceof Error) {
			throw result;
		}
		return result;
	};
`

// throwingSyncExport wraps a synchronous Go export in syncThrowSource.
//
// Building the wrapper needs the Function constructor, which a Content
// Security Policy without 'unsafe-eval' refuses. Nothing this kernel is served
// from sets one — neither the Vite dev server, the gh-pages build nor `aconiq
// serve` emits a CSP header — but a kernel that failed to start would be a far
// worse outcome than a worse error message, so a refusal is contained and the
// bare Go function is registered instead. A failure then reaches the caller as
// an Error object where JSON was expected: still visible, just less readable,
// which is the side of the old defect to fail on.
func throwingSyncExport(fn js.Func) (wrapped js.Value) {
	defer func() {
		if recover() != nil {
			wrapped = fn.Value
		}
	}()

	rethrow := js.Global().Get("Function").New("call", syncThrowSource)

	return rethrow.Invoke(fn)
}

func main() {
	aconiq := js.Global().Get("Object").New()
	aconiq.Set("rls19Road", js.FuncOf(rls19RoadFunc))
	aconiq.Set("rls19RoadShard", js.FuncOf(rls19RoadShardFunc))
	aconiq.Set("rls19RoadGrid", js.FuncOf(rls19RoadGridFunc))
	aconiq.Set("estimate", js.FuncOf(estimateFunc))
	aconiq.Set("transform", js.FuncOf(transformFunc))
	aconiq.Set("contours", js.FuncOf(contoursFunc))
	aconiq.Set("maskFootprints", js.FuncOf(maskFootprintsFunc))
	aconiq.Set("facadeReceivers", js.FuncOf(facadeReceiversFunc))
	aconiq.Set("customReceivers", js.FuncOf(customReceiversFunc))
	aconiq.Set("rls19RoadScene", js.FuncOf(rls19RoadSceneFunc))
	aconiq.Set("rls19SourceExtent", js.FuncOf(rls19SourceExtentFunc))
	aconiq.Set("receiverGround", js.FuncOf(receiverGroundFunc))
	aconiq.Set("reviewSources", js.FuncOf(reviewSourcesFunc))
	aconiq.Set("facadeElevation", js.FuncOf(facadeElevationFunc))
	aconiq.Set("placeWindow", js.FuncOf(placeWindowFunc))
	aconiq.Set("rectifyFacade", js.FuncOf(rectifyFacadeFunc))
	aconiq.Set("splitRoad", js.FuncOf(splitRoadFunc))
	aconiq.Set("validateModel", js.FuncOf(validateModelFunc))
	aconiq.Set("terrainCRS", js.FuncOf(terrainCRSFunc))
	// The two synchronous exports that can fail go through the rethrowing
	// wrapper; the ones below cannot fail, so they are registered bare.
	aconiq.Set("standards", throwingSyncExport(js.FuncOf(standardsFunc)))
	aconiq.Set("loadTerrain", throwingSyncExport(js.FuncOf(loadTerrainFunc)))
	aconiq.Set("clearTerrain", js.FuncOf(clearTerrainFunc))
	aconiq.Set("defaultConfig", js.FuncOf(defaultConfigFunc))
	aconiq.Set("health", js.FuncOf(healthFunc))
	aconiq.Set("projectStatus", js.FuncOf(projectStatusFunc))
	js.Global().Set("aconiq", aconiq)

	// Block forever to keep registered functions alive.
	select {}
}
