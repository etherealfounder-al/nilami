import { useState } from "react";

/**
 * One or more contact numbers for an institution.
 *
 * A recovery department publishes a desk line and an officer's mobile, and
 * with one box the second was written into the first — "9851132732 / 01-
 * 4412345" — which the public page then rendered as a single tel: link that
 * dials neither. The numbers are kept in the one text column they have always
 * been kept in, separated by commas, because a phone number contains no comma
 * and a migration to an array would touch every read path to solve a problem
 * the column can already hold. The page splits them again and links each one.
 *
 * Only the hidden input is named, so the form submits one value exactly as it
 * did when this was a single box.
 */
export function PhoneFields({
  value,
  name = "contact_phone",
  inputClass,
  labelClass,
  label = "Contact phone",
}: {
  value: string | null | undefined;
  name?: string;
  inputClass: string;
  labelClass: string;
  label?: string;
}) {
  const [phones, setPhones] = useState<string[]>(() => splitPhones(value));

  const set = (i: number, v: string) =>
    setPhones((xs) => xs.map((x, j) => (j === i ? v : x)));
  const add = () => setPhones((xs) => [...xs, ""]);
  // Removing the only row empties it rather than leaving nothing to type in.
  const remove = (i: number) =>
    setPhones((xs) => (xs.length === 1 ? [""] : xs.filter((_, j) => j !== i)));

  return (
    <div class="block space-y-1.5">
      <span class={labelClass}>{label}</span>
      <input type="hidden" name={name} value={joinPhones(phones)} />

      <div class="space-y-2">
        {phones.map((phone, i) => (
          <div key={i} class="flex items-center gap-2">
            <input
              type="tel"
              value={phone}
              onInput={(e) => set(i, (e.target as HTMLInputElement).value)}
              placeholder={i === 0 ? "9851132732" : "Another number"}
              aria-label={`${label} ${i + 1}`}
              class={`${inputClass} flex-1`}
            />
            <button
              type="button"
              onClick={() => remove(i)}
              aria-label={`Remove ${label.toLowerCase()} ${i + 1}`}
              title="Remove"
              disabled={phones.length === 1 && phone === ""}
              class="grid size-9 shrink-0 place-items-center rounded-lg border border-line text-content-faint transition-colors hover:border-bad hover:text-bad disabled:cursor-not-allowed disabled:opacity-30 disabled:hover:border-line disabled:hover:text-content-faint"
            >
              <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6"
                   stroke-linecap="round" class="size-4" aria-hidden="true">
                <path d="M4 4l8 8M12 4l-8 8" />
              </svg>
            </button>
          </div>
        ))}
      </div>

      <button
        type="button"
        onClick={add}
        class="text-sm text-content-soft underline-offset-4 transition-colors hover:text-accent hover:underline"
      >
        + Add another number
      </button>
    </div>
  );
}

/** Splits a stored value into numbers, tolerating the separators people type. */
export function splitPhones(value: string | null | undefined): string[] {
  const parts = (value ?? "")
    .split(/[,;\n]/)
    .map((p) => p.trim())
    .filter(Boolean);
  // Always at least one box, so there is somewhere to type.
  return parts.length ? parts : [""];
}

/** Joins numbers back into the single column, dropping the blanks. */
export function joinPhones(phones: string[]): string {
  return phones.map((p) => p.trim()).filter(Boolean).join(", ");
}
