/**
 * The local API answers a refused request with an error envelope — `code`,
 * `message`, `details` and `hint` — and the code is the only part of it a UI
 * may branch on. Collapsing that envelope into `new Error(message)` (as every
 * caller used to) throws away exactly the fields that let a page explain a
 * refusal instead of reporting a generic failure.
 */

import type { APIError, APIValidationIssue } from "./client";

/**
 * A run against a scaffold-tier standard was refused because the request did
 * not acknowledge the tier. Mirrors `errorCodeExperimentalOptInRequired` in
 * `backend/internal/api/httpv1/handler.go`.
 */
export const ERROR_CODE_EXPERIMENTAL_OPT_IN_REQUIRED =
  "experimental_opt_in_required";

/**
 * The project the request needs does not exist. Mirrors `errorCodeNotFound`
 * in `backend/internal/api/httpv1/handler.go`; the API answers with 404.
 */
export const ERROR_CODE_NOT_FOUND = "not_found";

/**
 * A request the server refused as malformed or invalid — for
 * `POST /api/v1/sources/review`, the run's own refusal of its sources.
 */
export const ERROR_CODE_BAD_REQUEST = "bad_request";

/**
 * A site or a pair of CRS the projector does not cover. Mirrors
 * `errorCodeCRSNotProjectable` in the transform handler.
 */
export const ERROR_CODE_CRS_NOT_PROJECTABLE = "crs_not_projectable";

/**
 * The project loaded but holds no model yet. Mirrors `errorCodeModelNotFound`
 * in `backend/internal/api/httpv1/handler.go`, which answers 404 with it.
 *
 * Deliberately not `not_found`: a missing project and a project without a
 * model want different answers from the UI — the first is the welcome page,
 * the second an empty map that is empty because the project is.
 */
export const ERROR_CODE_MODEL_NOT_FOUND = "model_not_found";

/**
 * The model failed schema validation and was not saved. Mirrors
 * `errorCodeModelInvalid` in `backend/internal/api/httpv1/handler.go`; the
 * findings travel under `details.errors`.
 */
export const ERROR_CODE_MODEL_INVALID = "model_invalid";

/**
 * The run's directory is still being written, so it cannot be deleted yet.
 * Mirrors `errorCodeRunNotFinished` in
 * `backend/internal/api/httpv1/handler.go`; the API answers 409 with it.
 */
export const ERROR_CODE_RUN_NOT_FINISHED = "run_not_finished";

/**
 * An export bundle was written inside the run's own directory, so deleting the
 * run would take the bundle with it. Mirrors `errorCodeExportInsideRun`; the
 * API answers 409 and its hint says to move the bundle out first.
 */
export const ERROR_CODE_EXPORT_INSIDE_RUN = "export_inside_run";

/**
 * The box handed to `POST /api/v1/import/lgln` covers more 1 km LoD2 tiles
 * than the server loads for one request (9). Mirrors the LGLN handler's code.
 */
export const ERROR_CODE_LGLN_TOO_MANY_TILES = "lgln_too_many_tiles";

/**
 * The LGLN download service could not be reached, or answered with an error.
 * Mirrors the LGLN handler's code.
 */
export const ERROR_CODE_LGLN_UNAVAILABLE = "lgln_unavailable";

/** An error envelope from the local API, kept whole. */
export class APIRequestError extends Error {
  readonly code: string;
  readonly hint: string | undefined;
  readonly details: Record<string, unknown> | undefined;

  constructor(error: APIError) {
    super(error.message);
    this.name = "APIRequestError";
    this.code = error.code;
    this.hint = error.hint;
    this.details = error.details;
  }
}

/**
 * The run's own refusal of its sources, as `reviewSources` answers it: a
 * source it can neither compute nor leave out, or a normative run over a
 * proposed source without the opt-in — in the words `aconiq run` refuses
 * with.
 *
 * Its own type because the caller has to tell it from a failure to ask: a
 * refusal holds the run until the model changes, while a server restarting,
 * a dropped connection or a kernel that would not load says nothing about the
 * run and is asked again. The API's 400 `bad_request` and the kernel's
 * rejection of the call are refusals; everything else is not.
 */
export class SourceReviewRefusal extends Error {
  constructor(message: string) {
    super(message);
    this.name = "SourceReviewRefusal";
  }
}

/** Whether `error` is the run's own refusal of its sources. */
export function isSourceReviewRefusal(
  error: unknown,
): error is SourceReviewRefusal {
  return error instanceof Error && error.name === "SourceReviewRefusal";
}

/**
 * The kernel's own refusal of a projection, in its words: a CRS it does not
 * know, or a coordinate that has no place in the target. Browser mode's
 * counterpart to the envelope `POST /api/v1/transform` refuses with; ask
 * {@link isTransformRefusal}, which knows both.
 */
export class TransformRefusal extends Error {
  constructor(message: string) {
    super(message);
    this.name = "TransformRefusal";
  }
}

/**
 * Whether `error` says that these coordinates cannot be projected, and not
 * that nobody could be asked: a dropped connection, a failing server and a
 * lost Worker say nothing about a coordinate.
 */
export function isTransformRefusal(error: unknown): boolean {
  const code = asAPIRequestError(error)?.code;
  return (
    error instanceof TransformRefusal ||
    code === ERROR_CODE_BAD_REQUEST ||
    code === ERROR_CODE_CRS_NOT_PROJECTABLE
  );
}

/** `Error.name` of a `fetch` that got no answer, as `http-backend.ts` sets it. */
export const ServerUnreachableErrorName = "ServerUnreachable";

/** Whether the local API could not be reached, rather than having answered. */
export function isServerUnreachable(error: unknown): boolean {
  return error instanceof Error && error.name === ServerUnreachableErrorName;
}

/**
 * The local API took a request and did not answer it in the time there was. It
 * is not {@link isServerUnreachable}: the server may well be there.
 */
export class ServerTimeout extends Error {
  constructor(limitMs: number) {
    super(`The server did not answer within ${String(limitMs)} ms`);
    this.name = "ServerTimeout";
  }
}

/**
 * Narrow an unknown error — react-query types a mutation error as `Error` —
 * to an API envelope. Returns `null` for anything else: a network failure or
 * a thrown string carries no code, and must not be treated as if it did.
 */
export function asAPIRequestError(error: unknown): APIRequestError | null {
  return error instanceof APIRequestError ? error : null;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/**
 * Read an error envelope out of a parsed response body.
 *
 * Returns `null` unless both required fields are present and are strings: a
 * body that is not an envelope must not be dressed up as one, because a
 * fabricated `code` would be branched on downstream.
 */
export function parseErrorEnvelope(payload: unknown): APIError | null {
  if (!isRecord(payload)) return null;

  const error: unknown = payload.error;
  if (!isRecord(error)) return null;

  const { code, message, hint, details } = error;
  if (typeof code !== "string" || typeof message !== "string") return null;

  return {
    code,
    message,
    ...(typeof hint === "string" ? { hint } : {}),
    ...(isRecord(details) ? { details } : {}),
  };
}

/**
 * Build the error to throw for a non-OK response: the envelope when the body
 * carries one, and a plain status error otherwise.
 */
export async function errorFromResponse(response: Response): Promise<Error> {
  const payload: unknown = await response.json().catch(() => null);
  const envelope = parseErrorEnvelope(payload);
  if (envelope !== null) return new APIRequestError(envelope);
  return new Error(`Request failed: ${String(response.status)}`);
}

/**
 * A finding's params with only the values the contract allows: strings,
 * finite numbers and booleans. Anything else is dropped, and a sentence that
 * needed it falls back to the finding's message.
 */
function findingParams(
  value: unknown,
): NonNullable<APIValidationIssue["params"]> | undefined {
  if (!isRecord(value) || Array.isArray(value)) return undefined;
  const params: NonNullable<APIValidationIssue["params"]> = {};
  for (const [name, param] of Object.entries(value)) {
    if (
      typeof param === "string" ||
      typeof param === "boolean" ||
      (typeof param === "number" && Number.isFinite(param))
    ) {
      params[name] = param;
    }
  }
  return Object.keys(params).length > 0 ? params : undefined;
}

/**
 * The validation findings a `model_invalid` refusal carries, or `null` when
 * there is nothing to list — the error is something else, or the envelope
 * names no findings. Each entry is checked field by field: the details
 * object is untyped on the wire, and a finding without a code and a message
 * is not something the UI can list. The empty case is `null` rather than
 * `[]` so a caller never offers details it cannot show.
 */
export function modelValidationIssues(
  error: unknown,
): APIValidationIssue[] | null {
  const apiError = asAPIRequestError(error);
  if (apiError === null || apiError.code !== ERROR_CODE_MODEL_INVALID) {
    return null;
  }
  const errors: unknown = apiError.details?.errors;
  if (!Array.isArray(errors)) return null;

  const issues: APIValidationIssue[] = [];
  for (const entry of errors) {
    if (!isRecord(entry)) continue;
    const { code, message, feature_id: featureId } = entry;
    if (typeof code !== "string" || typeof message !== "string") continue;
    const params = findingParams(entry.params);
    issues.push({
      code,
      message,
      ...(typeof featureId === "string" ? { feature_id: featureId } : {}),
      ...(params === undefined ? {} : { params }),
    });
  }
  return issues.length > 0 ? issues : null;
}
