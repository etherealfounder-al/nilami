import { useState } from "react";
import { aanaToSqm, formatRopaniAana, parseLandArea } from "../lib/nepal/land-area";
import { Field } from "./form";

/**
 * Land area, in the measure the paperwork uses and in the one the public page
 * prints beside it.
 *
 * Nepali hill-region land is written ropani-aana-paisa-daam, and a notice that
 * says "1-0-0-0" is a different document from one that says "16". It is stored
 * as a decimal number of aana either way, so both forms are accepted here and
 * the entry is echoed back in both as it is typed — which is also how a typo
 * gets caught before it is saved.
 *
 * The two boxes live in one component because the second follows the first.
 * They were separate, and the square-metre box was simply left empty: nobody
 * filling in a lalpurja knows 4 aana as 127.18 m², and asking them to work it
 * out by hand is asking for the arithmetic to be wrong on the public page.
 */
export function LandAreaFields({
  aana: loadedAana,
  sqm: loadedSqm,
}: {
  aana: number | null | undefined;
  sqm: number | null | undefined;
}) {
  const [text, setText] = useState(loadedAana == null ? "" : String(loadedAana));
  const [sqm, setSqm] = useState(loadedSqm == null ? "" : String(loadedSqm));

  /*
   * Whether the square-metre box has been taken off the conversion.
   *
   * A stored area that does not match what the aana would give was measured
   * rather than converted — a surveyed figure off a lalpurja — and recomputing
   * it the moment someone corrects a typo in the aana box would quietly throw
   * away the better number. A record that matches, or a blank new form, keeps
   * following along.
   */
  const [detached, setDetached] = useState(
    loadedSqm != null &&
      (loadedAana == null || Math.abs(aanaToSqm(loadedAana) - loadedSqm) > 0.01)
  );

  const aana = parseLandArea(text);
  const invalid = text.trim() !== "" && aana === null;

  function onAana(next: string) {
    setText(next);
    if (detached) return;
    const parsed = parseLandArea(next);
    setSqm(parsed === null ? "" : String(aanaToSqm(parsed)));
  }

  return (
    <>
      <Field
        label="Land area"
        hint={
          invalid
            ? "Enter aana (8.5) or ropani-aana-paisa-daam (1-0-0-0)."
            : aana === null
              ? "Aana, or ropani-aana-paisa-daam."
              : `${aana} aana · ${formatRopaniAana(aana)} ropani-aana-paisa-daam`
        }
      >
        <input
          name="land_area_aana"
          value={text}
          onInput={(e) => onAana((e.target as HTMLInputElement).value)}
          placeholder="8.5 aana or 1-0-0-0"
          aria-invalid={invalid}
          class={`field mt-1.5 ${invalid ? "!border-bad" : ""}`}
        />
      </Field>

      <Field
        label="Land area (m²)"
        hint={
          detached
            ? "Entered by hand; it no longer follows the aana."
            : "Filled in from the aana. Type to override."
        }
      >
        <input
          name="land_area_sqm"
          type="number"
          step="0.01"
          min={0}
          value={sqm}
          onInput={(e) => {
            setDetached(true);
            setSqm((e.target as HTMLInputElement).value);
          }}
          class="field mt-1.5"
        />
      </Field>
    </>
  );
}
