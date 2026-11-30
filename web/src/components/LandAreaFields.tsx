import { useState } from "react";
import { aanaToSqm, formatRopaniAana, parseLandArea, sqmToAana } from "../lib/nepal/land-area";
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
 * The two boxes fill each other in, whichever one is typed into. They were
 * separate and both were left empty: nobody transcribing a lalpurja knows 4
 * aana as 127.18 m², and nobody reading a surveyor's metric figure knows it as
 * 4 aana. Asking for the arithmetic by hand, once per notice, is asking for it
 * to be wrong on the public page.
 *
 * Neither box is recomputed on load. A record whose two figures disagree was
 * saved that way — a surveyed area beside a transcribed one — and opening it
 * should show what it holds. Typing into either box is what makes them agree,
 * because at that point someone is stating which figure is the real one.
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

  const aana = parseLandArea(text);
  const invalid = text.trim() !== "" && aana === null;

  // Typing aana sets the metric figure.
  function onAana(next: string) {
    setText(next);
    const parsed = parseLandArea(next);
    setSqm(parsed === null ? "" : String(aanaToSqm(parsed)));
  }

  /*
   * Typing metres sets the aana, but does not then re-derive the metres from
   * it. The aana shown is rounded to the nearest daam, so feeding it back
   * would quietly rewrite a surveyor's 100 m² as 99.36 — the rounding belongs
   * to the display of the traditional figure, not to the measurement.
   */
  function onSqm(next: string) {
    setSqm(next);
    const n = Number(next.trim());
    if (next.trim() === "" || !Number.isFinite(n) || n < 0) {
      setText("");
      return;
    }
    setText(String(sqmToAana(n)));
  }

  return (
    <>
      <Field
        label="Land area"
        hint={
          invalid
            ? "Enter aana (8.5) or ropani-aana-paisa-daam (1-0-0-0)."
            : aana === null
              ? "Aana, or ropani-aana-paisa-daam. Fills in the metres."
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
          aana === null
            ? "Square metres. Fills in the aana."
            : `${formatRopaniAana(aana)} ropani-aana-paisa-daam.`
        }
      >
        <input
          name="land_area_sqm"
          type="number"
          step="0.01"
          min={0}
          value={sqm}
          onInput={(e) => onSqm((e.target as HTMLInputElement).value)}
          placeholder="127.18"
          class="field mt-1.5"
        />
      </Field>
    </>
  );
}
