import { useState } from "react";
import { Field, inputCls } from "./form";
import { Select } from "./Select";

/**
 * A vehicle's particulars.
 *
 * Mounted only while the chosen type is a vehicle, which is what keeps a plot
 * of land from submitting an odometer reading: `readForm` reads the form's own
 * DOM, so a field that is not on the page is a field the request does not
 * carry. The property specifications opposite work the same way round.
 *
 * The three vocabularies are controlled selects following the pattern the rest
 * of this form uses — null means "not touched", which is how the loaded record
 * and a deliberate choice stay distinguishable. Preact re-asserts a *defined*
 * value prop on every render, so a plain `value={record ?? ""}` would wipe
 * what somebody had just chosen the next time anything above re-rendered.
 */

export type VehicleRecord = {
  make: string;
  model: string;
  manufacture_year: number | null;
  registration_no: string;
  chassis_no: string;
  engine_no: string;
  engine_cc: number | null;
  odometer_km: number | null;
  seats: number | null;
  fuel: string | null;
  transmission: string | null;
  colour: string;
  condition: string | null;
  insurance_until: string | null;
  tax_cleared_until: string | null;
  inspection_at: string;
};

const FUELS = [
  { value: "petrol", label: "Petrol" },
  { value: "diesel", label: "Diesel" },
  { value: "electric", label: "Electric" },
  { value: "hybrid", label: "Hybrid" },
  { value: "lpg", label: "LPG" },
  { value: "cng", label: "CNG" },
];

const TRANSMISSIONS = [
  { value: "manual", label: "Manual" },
  { value: "automatic", label: "Automatic" },
];

const CONDITIONS = [
  { value: "running", label: "Running" },
  { value: "needs_repair", label: "Needs repair" },
  { value: "not_running", label: "Not running" },
];

export function VehicleFields({ vehicle }: { vehicle?: VehicleRecord | null }) {
  const [fuel, setFuel] = useState<string | null>(null);
  const [transmission, setTransmission] = useState<string | null>(null);
  const [condition, setCondition] = useState<string | null>(null);

  return (
    <div class="space-y-5">
      <div class="grid gap-4 sm:grid-cols-3">
        <Field label="Make" hint="Required — a notice that does not say what the vehicle is cannot be bid on.">
          <input name="v_make" required defaultValue={vehicle?.make} placeholder="Toyota" class={inputCls} />
        </Field>
        <Field label="Model">
          <input name="v_model" defaultValue={vehicle?.model} placeholder="Hilux Double Cab" class={inputCls} />
        </Field>
        <Field label="Manufacture year">
          <input name="v_manufacture_year" type="number" min="1900" max="2100"
                 defaultValue={vehicle?.manufacture_year ?? ""} class={inputCls} />
        </Field>
      </div>

      <div class="grid gap-4 sm:grid-cols-3">
        <Field label="Odometer (km)">
          <input name="v_odometer_km" type="number" min="0"
                 defaultValue={vehicle?.odometer_km ?? ""} class={inputCls} />
        </Field>
        <Field label="Engine (cc)">
          <input name="v_engine_cc" type="number" min="0"
                 defaultValue={vehicle?.engine_cc ?? ""} class={inputCls} />
        </Field>
        <Field label="Seats">
          <input name="v_seats" type="number" min="0" defaultValue={vehicle?.seats ?? ""} class={inputCls} />
        </Field>
      </div>

      <div class="grid gap-4 sm:grid-cols-4">
        <Field label="Fuel" as="div">
          <Select name="v_fuel" value={fuel ?? vehicle?.fuel ?? ""} onChange={setFuel}
                  placeholder="Not stated" options={FUELS} />
        </Field>
        <Field label="Transmission" as="div">
          <Select name="v_transmission" value={transmission ?? vehicle?.transmission ?? ""}
                  onChange={setTransmission} placeholder="Not stated" options={TRANSMISSIONS} />
        </Field>
        <Field label="Condition" as="div">
          <Select name="v_condition" value={condition ?? vehicle?.condition ?? ""}
                  onChange={setCondition} placeholder="Not stated" options={CONDITIONS} />
        </Field>
        <Field label="Colour">
          <input name="v_colour" defaultValue={vehicle?.colour} class={inputCls} />
        </Field>
      </div>

      {/* The three numbers the transfer paperwork is checked against. A bidder
          reads these off the vehicle in the yard before putting a security
          down, so they belong on the notice. */}
      <div class="grid gap-4 sm:grid-cols-3">
        <Field label="Registration number" hint="As stamped on the plate.">
          <input name="v_registration_no" defaultValue={vehicle?.registration_no}
                 placeholder="BA 2 CHA 1234" class={`${inputCls} uppercase`} />
        </Field>
        <Field label="Chassis number">
          <input name="v_chassis_no" defaultValue={vehicle?.chassis_no} class={`${inputCls} uppercase`} />
        </Field>
        <Field label="Engine number">
          <input name="v_engine_no" defaultValue={vehicle?.engine_no} class={`${inputCls} uppercase`} />
        </Field>
      </div>

      {/* Both clearances follow the vehicle to whoever wins it, so an unpaid
          year is part of the price. Omitting them asks a bidder to discover
          the liability afterwards. */}
      <div class="grid gap-4 sm:grid-cols-3">
        <Field label="Insured until">
          <input name="v_insurance_until" type="date" defaultValue={vehicle?.insurance_until ?? ""} class={inputCls} />
        </Field>
        <Field label="Road tax cleared until">
          <input name="v_tax_cleared_until" type="date" defaultValue={vehicle?.tax_cleared_until ?? ""} class={inputCls} />
        </Field>
        <Field label="Where to inspect it" hint="The yard, not the owner's address.">
          <input name="v_inspection_at" defaultValue={vehicle?.inspection_at} class={inputCls} />
        </Field>
      </div>
    </div>
  );
}

/** Reads the vehicle half out of the form, for the request body. */
export function readVehicle(f: {
  str: (k: string) => string;
  strOrNull: (k: string) => string | null;
  int: (k: string) => number | null;
}) {
  return {
    make: f.str("v_make"),
    model: f.str("v_model"),
    manufacture_year: f.int("v_manufacture_year"),
    registration_no: f.str("v_registration_no"),
    chassis_no: f.str("v_chassis_no"),
    engine_no: f.str("v_engine_no"),
    engine_cc: f.int("v_engine_cc"),
    odometer_km: f.int("v_odometer_km"),
    seats: f.int("v_seats"),
    fuel: f.strOrNull("v_fuel"),
    transmission: f.strOrNull("v_transmission"),
    colour: f.str("v_colour"),
    condition: f.strOrNull("v_condition"),
    insurance_until: f.strOrNull("v_insurance_until"),
    tax_cleared_until: f.strOrNull("v_tax_cleared_until"),
    inspection_at: f.str("v_inspection_at"),
  };
}
