import { Checkbox } from "@/ui/components/checkbox";
import { Label } from "@/ui/components/label";
import { m } from "@/i18n/messages";

/**
 * The "traced from the orthophoto" tick (P18 E2, E1), shared by the new
 * feature dialog, the road split and a road's lane or line correction; the
 * evidence it records is `useTracedEvidence`'s. What ticking it does is said
 * below it.
 */
export function TracedFromOrthophotoField({
  id,
  checked,
  onCheckedChange,
  disabled = false,
}: {
  id: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <div className="flex items-start gap-2.5">
      <Checkbox
        id={id}
        className="mt-0.5"
        checked={checked}
        disabled={disabled}
        onCheckedChange={(value) => {
          onCheckedChange(value === true);
        }}
      />
      <div className="space-y-1">
        <Label htmlFor={id} className="text-xs">
          {m.label_traced_from_orthophoto()}
        </Label>
        <p className="text-2xs leading-relaxed text-muted-foreground">
          {m.msg_traced_from_orthophoto_help()}
        </p>
      </div>
    </div>
  );
}
