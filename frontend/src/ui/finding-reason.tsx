/**
 * The Go validator's own words for what is wrong, below a finding's sentence.
 * They are English whatever the interface speaks, so they are marked `en` for
 * a screen reader and set back as a detail.
 */
export function FindingReason({ reason }: { reason: string | undefined }) {
  if (reason === undefined) return null;
  return (
    <span lang="en" className="block text-xs text-muted-foreground">
      {reason}
    </span>
  );
}
