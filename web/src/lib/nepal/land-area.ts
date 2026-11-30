/**
 * Nepali hill-region land measure: ropani – aana – paisa – daam.
 *
 *   1 ropani = 16 aana,  1 aana = 4 paisa,  1 paisa = 4 daam
 *
 * Areas are stored as a decimal number of aana, so a "1-0-0-0" entry becomes
 * 16 and can be rendered back in ropani-aana-paisa-daam form exactly.
 */

export const AANA_PER_ROPANI = 16;
export const PAISA_PER_AANA = 4;
export const DAAM_PER_PAISA = 4;

/**
 * One aana in square metres.
 *
 * A ropani is 5,476 square feet and holds 16 aana, so an aana is 342.25 square
 * feet — 31.7961 m² at 0.09290304 m² to the square foot. It is written out
 * rather than derived from those steps so the constant in the code is the
 * figure that appears on the paperwork, and so a reader can check it against a
 * notice without running anything.
 */
export const SQM_PER_AANA = 31.7961;

/**
 * Converts aana to square metres, to two decimal places.
 *
 * Rounded because the result is offered as a starting value in a form a person
 * may overwrite: 127.1844 reads as a measurement nobody took, where 127.18
 * reads as the conversion it is.
 */
export function aanaToSqm(aana: number): number {
  return Math.round(aana * SQM_PER_AANA * 100) / 100;
}

/**
 * Converts square metres back to aana, rounded to the nearest daam.
 *
 * A daam is a sixty-fourth of an aana and the smallest unit this measure has,
 * so rounding to it is rounding to a figure the system can actually express.
 * It also tidies the arithmetic: 127.18 m² is 3.99986 aana, which is 4 aana
 * written by someone who typed a rounded metric figure, and showing them
 * 3.99986 would invite them to "correct" an exact answer.
 */
export function sqmToAana(sqm: number): number {
  const perAana = PAISA_PER_AANA * DAAM_PER_PAISA;
  return Math.round((sqm / SQM_PER_AANA) * perAana) / perAana;
}

/**
 * Accepts either a plain number of aana ("8.5") or ropani-aana-paisa-daam
 * ("1-0-0-0", "1-4-2", "2 - 8 - 0 - 0"). Returns aana, or null if unparseable.
 */
export function parseLandArea(input: string): number | null {
  const raw = input.trim();
  if (!raw) return null;

  if (raw.includes("-")) {
    const parts = raw.split("-").map((p) => p.trim());
    if (parts.length < 2 || parts.length > 4) return null;
    // Every segment must be a plain non-negative number, so "-5" is rejected
    // rather than read as an empty ropani followed by 5 aana.
    if (!parts.every((p) => /^\d+(?:\.\d+)?$/.test(p))) return null;
    const [ropani = 0, aana = 0, paisa = 0, daam = 0] = parts.map(Number);
    return (
      ropani * AANA_PER_ROPANI +
      aana +
      paisa / PAISA_PER_AANA +
      daam / (PAISA_PER_AANA * DAAM_PER_PAISA)
    );
  }

  const n = Number(raw);
  return Number.isFinite(n) && n >= 0 ? n : null;
}

/** Renders aana back as "ropani-aana-paisa-daam", e.g. 16 → "1-0-0-0". */
export function formatRopaniAana(aana: number): string {
  const totalDaam = Math.round(aana * PAISA_PER_AANA * DAAM_PER_PAISA);
  const daamPerRopani = AANA_PER_ROPANI * PAISA_PER_AANA * DAAM_PER_PAISA;

  const ropani = Math.floor(totalDaam / daamPerRopani);
  let rest = totalDaam % daamPerRopani;
  const a = Math.floor(rest / (PAISA_PER_AANA * DAAM_PER_PAISA));
  rest %= PAISA_PER_AANA * DAAM_PER_PAISA;
  const paisa = Math.floor(rest / DAAM_PER_PAISA);
  const daam = rest % DAAM_PER_PAISA;

  return `${ropani}-${a}-${paisa}-${daam}`;
}
