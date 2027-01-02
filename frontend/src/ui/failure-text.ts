import { isKernelLoadFailure } from "@/api/backend";
import { m } from "@/i18n/messages";

/**
 * What to tell the user about a failed call of the backend: what the error says
 * itself, or `otherwise` where the place has a sentence of its own.
 *
 * Not for a kernel that could not be loaded. What that error says is for whoever
 * builds the app, and a user is told to try again: the next call loads the kernel
 * anew.
 */
export function failureText(
  error: unknown,
  otherwise = error instanceof Error ? error.message : String(error),
): string {
  return isKernelLoadFailure(error) ? m.error_kernel_not_loaded() : otherwise;
}
