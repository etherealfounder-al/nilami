import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate, useParams } from "react-router";
import { api, ApiError } from "../lib/api";
import { VehicleFields, readVehicle, type VehicleRecord } from "../components/VehicleFields";
import { Actions, Field, FormCard, Section, inputCls, labelCls, readForm } from "../components/form";
import { ImageUploader } from "../components/ImageUploader";
import { LandAreaFields } from "../components/LandAreaFields";
import { VideoField } from "../components/VideoField";
import { Select } from "../components/Select";
import { parseLandArea } from "../lib/nepal/land-area";
import { LocationSelects } from "../components/LocationSelects";
import { MapPicker } from "../components/MapPicker";
import { RoadAccessFields } from "../components/RoadAccessFields";
import { ErrorNote, Loading, PageHeader } from "../components/ui";

type PropertyDetail = {
  id: string;
  slug: string;
  title: string;
  type: string;
  province: string;
  district: string;
  municipality: string;
  ward: number | null;
  address: string;
  land_area_aana: number | null;
  land_area_sqm: number | null;
  building_floors: number | null;
  built_year: number | null;
  bedrooms: number | null;
  bathrooms: number | null;
  road_access: string | null;
  facing: string | null;
  description: string;
  latitude: number | null;
  longitude: number | null;
  video_url: string | null;
  is_published: boolean;
  organization_id: string;
  images: { url: string; sort_order: number }[];
  /** Null on real estate, rather than an object of blanks — which is what
   *  lets this form pick its fieldset from the record instead of guessing. */
  vehicle: VehicleRecord | null;
};

/** The lead this listing is being created from, when it is. */
type SaleRequest = {
  id: string;
  kind: string;
  headline: string;
  details: string;
  district: string;
  municipality: string;
  address: string;
  full_name: string;
  phone: string;
  expected_price: number | null;
};

/*
 * The two vocabularies `type` is written in.
 *
 * The server derives `kind` from whichever is chosen and refuses a type from
 * neither list, so this array decides what the form offers and nothing more —
 * it is not a second source of truth about which types exist. See
 * KindForType in the db package, which is the one that is.
 */
const PROPERTY_TYPES = ["land", "house", "apartment", "commercial"];
const VEHICLE_TYPES = ["car", "suv", "van", "motorcycle", "truck", "bus", "tractor", "machinery"];

const TYPE_LABELS: Record<string, string> = {
  land: "Land", house: "House", apartment: "Apartment", commercial: "Commercial",
  car: "Car", suv: "SUV / Jeep", van: "Van / Microbus", motorcycle: "Motorcycle",
  truck: "Truck", bus: "Bus", tractor: "Tractor", machinery: "Heavy equipment",
};

const TYPE_OPTIONS = [
  ...PROPERTY_TYPES.map((t) => ({ value: t, label: TYPE_LABELS[t], group: "Property" })),
  ...VEHICLE_TYPES.map((t) => ({ value: t, label: TYPE_LABELS[t], group: "Vehicle" })),
];

const isVehicleType = (t: string) => VEHICLE_TYPES.includes(t);

const FACINGS = ["North", "North-East", "East", "South-East", "South", "South-West", "West", "North-West"];

export function PropertyEditor({ mode }: { mode: "new" | "edit" }) {
  const { id } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  /* Creating a listing from a lead somebody filed on the public form.
     The id travels in the query string rather than in the path, because this
     is the same editor doing the same job — the request only pre-fills it,
     and the listing is valid whether or not it came from one. */
  const fromRequest = new URLSearchParams(window.location.search).get("from");
  const [images, setImages] = useState<string[] | null>(null);
  // The selects are controlled now, so their values live here. null means
  // "not touched", which is how the loaded record and a deliberate change
  // stay distinguishable — the same pattern the logo uploader uses.
  const [type_, setTypeState] = useState<string | null>(null);
  const [orgId, setOrgIdState] = useState<string | null>(null);
  const [facing, setFacingState] = useState<string | null>(null);

  const existing = useQuery({
    queryKey: ["property", id],
    queryFn: () => api<PropertyDetail>(`/v1/admin/properties/${encodeURIComponent(id!)}`),
    enabled: mode === "edit" && !!id,
  });

  const lead = useQuery({
    queryKey: ["sale-request", fromRequest],
    queryFn: () => api<SaleRequest>(`/v1/admin/sale-requests/${encodeURIComponent(fromRequest!)}`),
    enabled: mode === "new" && !!fromRequest,
  });

  // Which institutions this account may file under. A platform administrator
  // sees several; everyone else sees their own, and the API ignores the field
  // either way unless the caller is entitled to choose.
  const orgs = useQuery({
    queryKey: ["institutions"],
    queryFn: () => api<{ id: string; name: string }[]>("/v1/admin/institutions"),
  });

  /* Removing a property an officer should not have created — a duplicate, or
     one entered against the wrong institution. Offered only on an existing
     record, and it asks first. The server refuses while an auction still
     references the property, so the usual answer to "it would not delete" is
     that a notice is still attached to it. */
  const remove = useMutation({
    mutationFn: () =>
      api(`/v1/admin/properties/${encodeURIComponent(id!)}`, { method: "DELETE" }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["properties"] });
      navigate("/properties");
    },
  });

  const save = useMutation({
    mutationFn: async (body: Record<string, unknown>) => {
      const saved = await (mode === "edit"
        ? api<{ id: string }>(`/v1/admin/properties/${encodeURIComponent(id!)}`, { method: "PUT", body })
        : api<{ id: string }>("/v1/admin/properties", { method: "POST", body }));

      /* Linking the lead is a second call rather than a field on the form.
         The editor is the ordinary one and has no business knowing about
         requests, and this way a listing that saved but failed to link is
         still a listing — which is the right way round for it to fail. The
         officer sees the error and the request is still in the queue. */
      if (fromRequest) {
        await api(`/v1/admin/sale-requests/${encodeURIComponent(fromRequest)}/listing`, {
          method: "POST",
          body: { property_id: saved.id },
        });
      }
      return saved;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["properties"] });
      queryClient.invalidateQueries({ queryKey: ["property", id] });
      queryClient.invalidateQueries({ queryKey: ["sale-requests"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      navigate(fromRequest ? "/requests" : "/properties");
    },
  });

  if (mode === "edit" && existing.isPending) return <Loading />;
  if (mode === "edit" && existing.error) return <ErrorNote message={existing.error.message} />;
  // Waited for rather than filled in afterwards: these are uncontrolled
  // inputs reading defaultValue once, so a record that arrives after the
  // first render would never reach them.
  if (mode === "new" && fromRequest && lead.isPending) return <Loading />;

  const r = lead.data;
  /* The lead, shaped like the record this form already knows how to read, so
     there is one path through the markup rather than a ternary on every
     field. Only what an owner can reasonably assert: their own description
     and where the thing is. Never the price — an asking price is what they
     hope for, and the appraised value on the notice is the institution's
     own judgement. */
  const p: Partial<PropertyDetail> | undefined = existing.data ??
    (r
      ? {
          title: r.headline,
          description: [r.details, `Filed by ${r.full_name} · ${r.phone}`]
            .filter(Boolean)
            .join("\n\n"),
          district: r.district,
          municipality: r.municipality,
          address: r.address,
          type: r.kind === "vehicle" ? "car" : "land",
        }
      : undefined);
  const photos = images ?? (p?.images ?? []).slice().sort((a, b) => a.sort_order - b.sort_order).map((i) => i.url);

  // Which half of the form is on the page. The chosen type decides it, the
  // same way the server derives the kind from the type.
  const activeType = type_ ?? p?.type ?? "house";
  const vehicle = isVehicleType(activeType);

  function onSubmit(e: Event) {
    e.preventDefault();
    const f = readForm(e.currentTarget as HTMLFormElement);
    save.mutate({
      organization_id: f.strOrNull("organization_id"),
      title: f.str("title"),
      slug: f.str("slug"),
      type: f.str("type"),
      province: f.str("province"),
      district: f.str("district"),
      municipality: f.str("municipality"),
      ward: f.int("ward"),
      address: f.str("address"),
      // The land-area field accepts "1-0-0-0" as well as "8.5", so it is
      // parsed here rather than read as a plain number — f.num would turn the
      // ropani form into nothing and save a null over a real area.
      land_area_aana: parseLandArea(f.str("land_area_aana")),
      land_area_sqm: f.num("land_area_sqm"),
      building_floors: f.int("building_floors"),
      built_year: f.int("built_year"),
      bedrooms: f.int("bedrooms"),
      bathrooms: f.int("bathrooms"),
      road_access: f.strOrNull("road_access"),
      facing: f.strOrNull("facing"),
      description: f.str("description"),
      latitude: f.num("latitude"),
      longitude: f.num("longitude"),
      video_url: f.strOrNull("video_url"),
      is_published: f.bool("is_published"),
      image_urls: photos,
      // Null for real estate. The server would drop it anyway — the type
      // decides, and a vehicle sent against type 'land' is refused — but
      // sending it would be claiming something this form does not mean.
      vehicle: isVehicleType(f.str("type")) ? readVehicle(f) : null,
    });
  }

  return (
    <div class="space-y-8">
      <PageHeader
        title={
          mode === "edit"
            ? "Edit listing"
            : fromRequest
              ? "New listing from a request"
              : "New listing"
        }
      />

      {/* Where the fields came from, said plainly: an officer editing a
          pre-filled form should know which parts somebody else wrote. */}
      {r && (
        <div class="rounded-lg border border-accent/40 bg-accent-wash p-4">
          <p class="text-sm font-semibold text-content">
            Filed by {r.full_name} · {r.phone}
          </p>
          <p class="mt-1.5 text-sm leading-relaxed text-content-soft">
            The title, description and location below are their words, not ours — check them against
            the documents before publishing. Saving this listing marks the request accepted and shows
            the owner a link to it.
            {r.expected_price != null && (
              <>
                {" "}They hoped for about Rs {r.expected_price.toLocaleString("en-IN")}, which is not
                carried into the notice: the appraised value is the institution's own judgement.
              </>
            )}
          </p>
        </div>
      )}

      {remove.error && <ErrorNote message={remove.error.message} />}
        {save.error && (
        <ErrorNote
          message={
            save.error instanceof ApiError
              ? save.error.message
              : "The listing could not be saved."
          }
        />
      )}

      <FormCard onSubmit={onSubmit}>
        <Section title="Identity">
          <div class="grid gap-4 sm:grid-cols-2">
            <Field label="Title" className="sm:col-span-2">
              <input name="title" required defaultValue={p?.title} class={inputCls} />
            </Field>
            <Field label="Slug" hint="Leave blank to build one from the title.">
              <input name="slug" defaultValue={p?.slug} class={inputCls} />
            </Field>
            <Field label="Type">
              <Select
                  name="type"
                  value={activeType}
                  onChange={setTypeState}
                  class="mt-1.5"
                  options={TYPE_OPTIONS}
                />
            </Field>
            <Field label="Institution">
              <Select
                  name="organization_id"
                  value={orgId ?? p?.organization_id ?? ""}
                  onChange={setOrgIdState}
                  placeholder="Choose an institution"
                  class="mt-1.5"
                  options={(orgs.data ?? []).map((o) => ({ value: o.id, label: o.name }))}
                />
            </Field>
            <label class="flex items-center gap-3 self-end pb-2 sm:col-span-2">
              <input type="checkbox" name="is_published" defaultChecked={p?.is_published ?? false}
                     class="size-4 accent-gilt-deep" />
              <span class="text-sm font-medium text-content">Published on the public site</span>
            </label>
          </div>
        </Section>

        <Section title="Location">
          <div class="grid gap-4 sm:grid-cols-3">
            <LocationSelects
              province={p?.province}
              district={p?.district}
              municipality={p?.municipality}
              ward={p?.ward}
            />
            <Field label="Address / tole" className="sm:col-span-2">
              <input name="address" defaultValue={p?.address} class={inputCls} />
            </Field>
            <MapPicker latitude={p?.latitude} longitude={p?.longitude} />
          </div>
        </Section>

        {/* One schedule or the other, mounted rather than hidden: `readForm`
            reads the form's own DOM, so a field that is not on the page is a
            field the request does not carry — which is what stops a plot of
            land saving an odometer reading, and a bus a bedroom count. */}
        {vehicle ? (
          <Section title="Vehicle particulars">
            <VehicleFields vehicle={existing.data?.vehicle} />
          </Section>
        ) : (
        <Section title="Specifications">
          <div class="grid gap-4 sm:grid-cols-4">
            <LandAreaFields aana={p?.land_area_aana} sqm={p?.land_area_sqm} />
            <Field label="Floors"><input name="building_floors" type="number" defaultValue={p?.building_floors ?? ""} class={inputCls} /></Field>
            <Field label="Built year"><input name="built_year" type="number" defaultValue={p?.built_year ?? ""} class={inputCls} /></Field>
            <Field label="Bedrooms"><input name="bedrooms" type="number" defaultValue={p?.bedrooms ?? ""} class={inputCls} /></Field>
            <Field label="Bathrooms"><input name="bathrooms" type="number" defaultValue={p?.bathrooms ?? ""} class={inputCls} /></Field>
            <RoadAccessFields value={p?.road_access} />
            <Field label="Facing">
              <Select
                  name="facing"
                  value={facing ?? p?.facing ?? ""}
                  onChange={setFacingState}
                  placeholder="Not specified"
                  class="mt-1.5"
                  options={FACINGS.map((f) => ({ value: f, label: f }))}
                />
            </Field>
          </div>
        </Section>
        )}

        <Section title="Narrative and media">
          <Field label="Description">
            <textarea name="description" rows={5} defaultValue={p?.description}
                      class="w-full border border-line bg-surface p-3.5 text-sm text-content outline-none transition-colors focus:border-accent" />
          </Field>
          <VideoField value={p?.video_url} />
          <div class="space-y-1.5">
            <span class={labelCls}>Photographs</span>
            <ImageUploader urls={photos} onChange={setImages} />
          </div>
        </Section>

        {/* "Listing", not "property": this form creates buses too. Cancelling
            out of a conversion goes back to the queue it came from, because
            that is where the officer still has work. */}
        <Actions busy={save.isPending} label={mode === "edit" ? "Save changes" : "Create listing"}
                 pendingLabel={mode === "edit" ? "Saving…" : "Creating…"}
                 cancelTo={fromRequest ? "/admin/requests" : "/admin/properties"}>
          {mode === "edit" && (
            <button
              type="button"
              disabled={remove.isPending}
              onClick={() => {
                if (confirm("Delete this listing? This cannot be undone."))
                  remove.mutate();
              }}
              class="ml-auto text-sm text-content-faint underline-offset-4 transition-colors hover:text-bad hover:underline disabled:opacity-40"
            >
              {remove.isPending ? "Deleting…" : "Delete listing"}
            </button>
          )}
        </Actions>
      </FormCard>
    </div>
  );
}
