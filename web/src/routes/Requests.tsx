import type { ComponentChildren } from "preact";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";
import { api } from "../lib/api";
import { ErrorNote, Loading, PageHeader } from "../components/ui";

/**
 * The triage queue.
 *
 * This is the one screen in the panel showing work that arrived rather than
 * work somebody here created, which is why it is a queue and not a table: the
 * question it answers is "what is waiting", not "what do we have".
 *
 * Unaddressed requests appear for every institution until one of them moves
 * one out of 'new', which stamps it as theirs — so reviewing a lead is the act
 * of claiming it, and two institutions cannot quietly work the same one. That
 * rule lives in UpdateSaleRequest, not here; this screen only has to make it
 * legible, which is what the "open to anyone" marker is for.
 */

type Request = {
  id: string;
  token: string;
  kind: "property" | "vehicle";
  status: Status;
  full_name: string;
  phone: string;
  email: string;
  district: string;
  municipality: string;
  address: string;
  headline: string;
  details: string;
  expected_price: number | null;
  staff_note: string;
  organization_id: string | null;
  organization_name: string | null;
  property_id: string | null;
  property_slug: string | null;
  property_title: string | null;
  created_at: string;
  updated_at: string;
};

type Status = "new" | "reviewing" | "accepted" | "declined";

const STATUSES: { key: Status; label: string }[] = [
  { key: "new", label: "New" },
  { key: "reviewing", label: "Reviewing" },
  { key: "accepted", label: "Accepted" },
  { key: "declined", label: "Declined" },
];

const TONE: Record<Status, string> = {
  new: "bg-accent-wash text-accent",
  reviewing: "bg-warn-wash text-warn",
  accepted: "bg-surface-sunken text-content",
  declined: "bg-bad-wash text-bad",
};

/** How long it has been waiting, which is the thing this queue is read for. */
function age(iso: string): string {
  const ms = Date.now() - new Date(iso).getTime();
  const hours = Math.floor(ms / 3_600_000);
  if (hours < 1) return "just now";
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  return days === 1 ? "yesterday" : `${days}d ago`;
}

function rupees(n: number): string {
  return `Rs ${n.toLocaleString("en-IN")}`;
}

export function Requests() {
  const [filter, setFilter] = useState<Status | "all">("new");
  const [open, setOpen] = useState<string | null>(null);

  const requests = useQuery({
    queryKey: ["sale-requests"],
    queryFn: () => api<Request[]>("/v1/admin/sale-requests"),
  });

  if (requests.isPending) return <Loading />;
  if (requests.error) return <ErrorNote message={requests.error.message} />;

  const rows = requests.data ?? [];
  const counts = rows.reduce<Record<string, number>>((acc, r) => {
    acc[r.status] = (acc[r.status] ?? 0) + 1;
    return acc;
  }, {});
  const shown = filter === "all" ? rows : rows.filter((r) => r.status === filter);

  return (
    <div class="space-y-6">
      <PageHeader title="Sale requests" />

      <p class="max-w-2xl text-sm leading-relaxed text-content-soft">
        Owners asking an institution to sell something for them, filed on the public form. Nothing
        here is published. Moving a request out of <em>New</em> claims it for your institution if it
        was open to anyone.
      </p>

      {/* The states, as counted tabs. Links would be better — they would be
          addresses — but this panel is a bundle behind a sign-in and nobody
          shares a URL into it. */}
      <div class="flex flex-wrap gap-1.5 border-b border-line pb-3">
        {[{ key: "all" as const, label: "All" }, ...STATUSES].map((s) => {
          const n = s.key === "all" ? rows.length : (counts[s.key] ?? 0);
          const active = filter === s.key;
          return (
            <button
              key={s.key}
              type="button"
              onClick={() => setFilter(s.key)}
              class={`rounded-md px-3 py-1.5 text-sm font-medium transition-colors ${
                active ? "bg-accent text-on-accent" : "text-content-soft hover:bg-surface-sunken hover:text-content"
              }`}
            >
              {s.label}
              <span class={`ml-2 text-xs ${active ? "text-on-accent/70" : "text-content-faint"}`}>{n}</span>
            </button>
          );
        })}
      </div>

      {shown.length === 0 ? (
        <div class="border-y-2 border-content py-16 text-center">
          <p class="display text-xl text-content">Nothing {filter === "all" ? "yet" : `marked ${filter}`}.</p>
          <p class="mx-auto mt-2 max-w-sm text-sm leading-relaxed text-content-soft">
            Requests arrive from the public form at <code class="text-content">/sell</code>.
          </p>
        </div>
      ) : (
        <ul class="border-t-2 border-content">
          {shown.map((r) => (
            <Row key={r.id} request={r} open={open === r.id} onToggle={() => setOpen(open === r.id ? null : r.id)} />
          ))}
        </ul>
      )}
    </div>
  );
}

function Row({ request: r, open, onToggle }: { request: Request; open: boolean; onToggle: () => void }) {
  const queryClient = useQueryClient();
  const [note, setNote] = useState<string | null>(null);

  const update = useMutation({
    mutationFn: (status: Status) =>
      api(`/v1/admin/sale-requests/${encodeURIComponent(r.id)}`, {
        method: "PATCH",
        body: { status, staff_note: note ?? r.staff_note },
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sale-requests"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
    },
  });

  const where = [r.municipality, r.district].filter(Boolean).join(", ");

  return (
    <li class="border-b border-line-soft">
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        class="flex w-full items-start gap-4 px-1 py-4 text-left transition-colors hover:bg-surface"
      >
        <span
          class={`mt-0.5 grid size-9 shrink-0 place-items-center rounded-md ${
            r.kind === "vehicle" ? "bg-warn-wash text-warn" : "bg-accent-wash text-accent"
          }`}
          title={r.kind === "vehicle" ? "Vehicle" : "Property"}
        >
          {r.kind === "vehicle" ? (
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" class="size-5" aria-hidden="true">
              <path d="M3 13.5l1.4-4.7A2 2 0 0 1 6.3 7.4h11.4a2 2 0 0 1 1.9 1.4l1.4 4.7" />
              <path d="M2.5 13.5h19v3.2h-19z" /><circle cx="6.8" cy="18.4" r="1.6" /><circle cx="17.2" cy="18.4" r="1.6" />
            </svg>
          ) : (
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" class="size-5" aria-hidden="true">
              <path d="M3.5 10.5 12 3.5l8.5 7" /><path d="M5.5 9.8V20h13V9.8" /><path d="M10 20v-5.5h4V20" />
            </svg>
          )}
        </span>

        <span class="min-w-0 flex-1">
          <span class="block truncate font-semibold text-content">{r.headline}</span>
          <span class="mt-1 block text-sm text-content-soft">
            {r.full_name}
            {where && <> · {where}</>}
            {r.expected_price != null && <> · {rupees(r.expected_price)}</>}
          </span>
        </span>

        <span class="flex shrink-0 flex-col items-end gap-1.5">
          <span class={`chip ${TONE[r.status]}`}>{r.status}</span>
          <span class="text-xs text-content-faint">{age(r.created_at)}</span>
          {/* Visible because it changes what this row means: nobody has
              claimed it, and the first institution to review it will. */}
          {!r.organization_id && (
            <span class="text-[0.6875rem] font-semibold uppercase tracking-[0.1em] text-warn">open to anyone</span>
          )}
        </span>
      </button>

      {open && (
        <div class="space-y-5 border-t border-line-soft bg-surface px-1 py-5 sm:px-4">
          <div class="grid gap-5 sm:grid-cols-2">
            <div class="space-y-3 text-sm">
              <Detail label="Telephone">
                <a href={`tel:${r.phone}`} class="text-content transition-colors hover:text-accent">{r.phone}</a>
              </Detail>
              {r.email && (
                <Detail label="Email">
                  <a href={`mailto:${r.email}`} class="break-all text-content transition-colors hover:text-accent">{r.email}</a>
                </Detail>
              )}
              {r.address && <Detail label="Address">{r.address}</Detail>}
              <Detail label="Institution">
                {r.organization_name ?? <span class="text-warn">Open to any institution</span>}
              </Detail>
              {/* Read out over the telephone when an owner has lost their
                  link, which is the support call this feature generates. */}
              <Detail label="Their reference">
                <code class="figure tracking-wider text-content">{r.token.replace(/(.{4})/g, "$1 ").trim()}</code>
              </Detail>
            </div>

            <div class="space-y-3">
              {r.details && (
                <div>
                  <span class="eyebrow">What they wrote</span>
                  <p class="mt-1.5 whitespace-pre-line text-sm leading-relaxed text-content-soft">{r.details}</p>
                </div>
              )}
              {r.property_id && (
                <div>
                  <span class="eyebrow">Became</span>
                  <p class="mt-1.5 text-sm">
                    <Link to={`/properties/${r.property_id}`} class="text-accent hover:underline">
                      {r.property_title ?? "this listing"}
                    </Link>
                  </p>
                </div>
              )}
            </div>
          </div>

          <label class="block">
            <span class="eyebrow">Internal note</span>
            <textarea
              rows={2}
              value={note ?? r.staff_note}
              onInput={(e) => setNote((e.currentTarget as HTMLTextAreaElement).value)}
              placeholder="Rang them, waiting on the lalpurja…"
              class="field mt-1.5 resize-y"
            />
            <span class="mt-1 block text-xs text-content-soft">
              Staff only. The owner's own page never shows this.
            </span>
          </label>

          {update.error && <ErrorNote message={update.error.message} />}

          <div class="flex flex-wrap items-center gap-2.5 border-t border-line-soft pt-4">
            {STATUSES.filter((s) => s.key !== r.status && s.key !== "accepted").map((s) => (
              <button
                key={s.key}
                type="button"
                disabled={update.isPending}
                onClick={() => update.mutate(s.key)}
                class="btn btn-quiet"
              >
                Mark {s.label.toLowerCase()}
              </button>
            ))}

            {/* Accepting is not a status button: a request is accepted by a
                listing existing, so this goes to the editor and the link is
                made when that saves. A request marked accepted with nothing
                to point at would show the owner a promise and no notice. */}
            {!r.property_id && (
              <Link to={`/properties/new?from=${encodeURIComponent(r.id)}`} class="btn btn-primary ml-auto">
                Create a listing from this
              </Link>
            )}
          </div>
        </div>
      )}
    </li>
  );
}

function Detail({ label, children }: { label: string; children: ComponentChildren }) {
  return (
    <div>
      <span class="eyebrow">{label}</span>
      <p class="mt-0.5">{children}</p>
    </div>
  );
}
