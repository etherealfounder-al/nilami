import { useState } from "react";
import { npr } from "../lib/format";
import { Field, inputCls } from "./form";

/** What a notice asks for unless it says otherwise. */
const DEFAULT_SECURITY_PCT = 10;

const toNum = (s: string) => {
  const n = Number(s.trim());
  return s.trim() !== "" && Number.isFinite(n) ? n : null;
};

/**
 * The money on a notice: what the property was valued at, what bidding opens
 * at, and what must be lodged to bid.
 *
 * Bid security is entered as a percentage, not an amount.
 *
 * It is a percentage on every notice these officers transcribe — "दश प्रतिशत
 * धरौटी" — and asking for the rupees instead asked them to do the arithmetic
 * by hand, once per notice, with no second pair of eyes on it. The column for
 * the percentage has existed since the first migration and was never written
 * to, because nothing sent it; the amount is still stored and still what the
 * public page prints, but it is now derived here and the percentage is kept
 * beside it, so a notice can say ten per cent and mean exactly that.
 *
 * The base is the appraised value. A notice that carries no valuation falls
 * back to the minimum bid, because a security of nothing would otherwise be
 * saved against a column that cannot be null — and the hint below says which
 * of the two it used rather than leaving it to be inferred.
 */
export function MoneyFields({
  appraised: loadedAppraised,
  minimum: loadedMinimum,
  pct: loadedPct,
  amount: loadedAmount,
}: {
  appraised: number | null | undefined;
  minimum: number | null | undefined;
  pct: number | null | undefined;
  amount: number | null | undefined;
}) {
  const [appraised, setAppraised] = useState(loadedAppraised == null ? "" : String(loadedAppraised));
  const [minimum, setMinimum] = useState(loadedMinimum == null ? "" : String(loadedMinimum));
  /*
   * An existing notice may predate the percentage column, in which case the
   * share it actually charged is recoverable from the two amounts. Reading it
   * back that way means opening an old notice shows what it charged rather
   * than silently re-rating it at ten per cent on the next save.
   */
  const [pct, setPct] = useState(() => {
    if (loadedPct != null) return String(loadedPct);
    const base = loadedAppraised ?? loadedMinimum;
    if (loadedAmount != null && base) return String(Math.round((loadedAmount / base) * 1e4) / 1e2);
    return String(DEFAULT_SECURITY_PCT);
  });

  const appraisedNum = toNum(appraised);
  const minimumNum = toNum(minimum);
  const pctNum = toNum(pct);

  const base = appraisedNum ?? minimumNum;
  const security = base != null && pctNum != null ? Math.round(base * pctNum) / 100 : null;

  // A minimum bid under the valuation is the one combination that is always a
  // mistake: it offers the property for less than it was judged to be worth.
  const minimumTooLow =
    appraisedNum != null && minimumNum != null && minimumNum < appraisedNum;

  return (
    <>
      <Field label="Appraised value (NPR)">
        <input
          name="appraised_value" type="number" step="1" min={0} class={inputCls}
          value={appraised}
          onInput={(e) => setAppraised((e.target as HTMLInputElement).value)}
        />
      </Field>

      <Field
        label="Minimum bid (NPR)"
        hint={
          minimumTooLow
            ? `Below the appraised value of ${npr(appraisedNum)}. A notice cannot open under its valuation.`
            : appraisedNum != null
              ? `At or above the appraised value of ${npr(appraisedNum)}.`
              : undefined
        }
      >
        <input
          name="minimum_bid" type="number" step="1" min={0} required class={`${inputCls} ${minimumTooLow ? "!border-bad" : ""}`}
          aria-invalid={minimumTooLow}
          value={minimum}
          onInput={(e) => setMinimum((e.target as HTMLInputElement).value)}
        />
      </Field>

      <Field
        label="Bid security (%)"
        hint={
          security == null
            ? "A percentage of the appraised value."
            : `${npr(security)} — ${pct}% of the ${appraisedNum != null ? "appraised value" : "minimum bid"}.`
        }
      >
        {/* The rupees are what the public notice prints and what every existing
            record holds, so they are still what is saved; this box only decides
            them. */}
        <input type="hidden" name="bid_security_amount" value={security == null ? "" : String(security)} />
        <input
          name="bid_security_pct" type="number" step="0.01" min={0} max={100} required class={inputCls}
          value={pct}
          onInput={(e) => setPct((e.target as HTMLInputElement).value)}
        />
      </Field>
    </>
  );
}

/** Whether the form may be submitted, used by the editor around these fields. */
export function minimumBelowAppraised(form: HTMLFormElement): boolean {
  const read = (n: string) => Number((form.elements.namedItem(n) as HTMLInputElement | null)?.value ?? "");
  const appraised = read("appraised_value");
  const minimum = read("minimum_bid");
  return Number.isFinite(appraised) && appraised > 0 && Number.isFinite(minimum) && minimum < appraised;
}
