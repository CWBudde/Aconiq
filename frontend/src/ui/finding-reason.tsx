import { findingText, type BackendFinding } from "@/model/backend-finding";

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

/**
 * What one finding says: its sentence from the catalogue, with the validator's
 * English reason below it where it has one. A finding the catalogue cannot
 * word, such as one from a newer server, keeps its English message.
 */
export function FindingBody({
  finding,
  className,
}: {
  finding: BackendFinding & { message: string };
  className?: string;
}) {
  const { text, reason, english } = findingText(finding);
  return (
    <>
      <p className={className} lang={english ? "en" : undefined}>
        {text}
      </p>
      <FindingReason reason={reason} />
    </>
  );
}
