import type { FeatureKind } from "@/model/types";
import { m } from "@/i18n/messages";

// Message functions resolve against the *current* locale, so they are called
// during render rather than held in a module-scope table — the mistake
// `feature-editor.tsx` documents, which froze its labels to whatever locale
// was active at import time.
export function kindLabel(kind: FeatureKind | "receiver"): string {
  switch (kind) {
    case "source":
      return m.option_source();
    case "building":
      return m.option_building();
    case "barrier":
      return m.option_barrier();
    case "ground-zone":
      return m.option_ground_zone();
    case "window":
      return m.option_window();
    case "receiver":
      return m.option_receiver();
  }
}
