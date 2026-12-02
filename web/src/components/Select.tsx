import { useSelect } from "downshift";
import { useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

export type Option = {
  value: string;
  label: string;
  hint?: string;
  /** A heading this option sits under. Options sharing a group must be
   *  adjacent, since the heading is emitted when the value changes rather
   *  than by collecting the list into buckets — which would reorder it, and
   *  the order of these lists is deliberate. */
  group?: string;
};

/** How far the list sits from the control, and how much air it leaves at the
 *  edge of the window before it decides to open upwards instead. */
const GAP = 6;
const EDGE = 8;
const MAX_HEIGHT = 256;

/**
 * A select whose open list belongs to the page.
 *
 * A native <select> can be styled shut but not open: the popup is drawn by the
 * operating system, down to the highlight colour, and no CSS reaches it.
 *
 * The behaviour comes from downshift rather than from here. What a native
 * select gives for free — keyboard navigation, type-ahead, the ARIA roles a
 * screen reader needs, focus handling — is genuinely hard to rebuild
 * correctly, and getting it subtly wrong produces a control that looks right
 * and is unusable without a mouse. downshift is 15 KB and headless, so the
 * behaviour is borrowed and the appearance stays ours; react-select is twice
 * that, brings its own styling layer, and would have to be fought back into
 * this design system.
 *
 * A hidden input carries the value, so every form around this submits exactly
 * as it did when these were native controls.
 *
 * The list is rendered into <body> rather than beside the control, and placed
 * with fixed coordinates measured from the control each time it opens.
 *
 * An absolutely-positioned list is governed by its ancestors, and on the
 * property form it lost to both of them: Leaflet gives its map panes
 * z-index 400 and its zoom buttons 800, so a list at z-50 opened *underneath
 * the map*, and any ancestor that clips its overflow cuts the list off at the
 * section boundary. Neither is fixable by raising the number — the next
 * component with an opinion about z-index starts the argument again. Taking
 * the list out of the document's flow ends the class of bug rather than this
 * instance of it, which is why the measuring below is worth its cost.
 */
export function Select({
  name,
  value,
  options,
  placeholder = "Choose…",
  required,
  disabled,
  onChange,
  class: cls = "",
}: {
  name: string;
  value: string;
  options: Option[];
  placeholder?: string;
  required?: boolean;
  disabled?: boolean;
  onChange: (value: string) => void;
  class?: string;
}) {
  const selected = options.find((o) => o.value === value) ?? null;
  const anchor = useRef<HTMLDivElement>(null);
  const [box, setBox] = useState<{
    top: number;
    left: number;
    width: number;
    maxHeight: number;
  } | null>(null);

  const {
    isOpen,
    getToggleButtonProps,
    getMenuProps,
    getItemProps,
    highlightedIndex,
  } = useSelect<Option>({
    items: options,
    selectedItem: selected,
    itemToString: (o) => o?.label ?? "",
    onSelectedItemChange: ({ selectedItem }) => {
      if (selectedItem) onChange(selectedItem.value);
    },
  });

  /*
   * Fixed coordinates have to be re-measured, because nothing moves them for
   * us: the page scrolling under an open list would otherwise leave it behind.
   * The scroll listener is capturing so it also hears a scrollable panel
   * between the control and the window, which does not bubble.
   */
  useLayoutEffect(() => {
    if (!isOpen) return;

    const place = () => {
      const el = anchor.current;
      if (!el) return;
      const r = el.getBoundingClientRect();
      const below = window.innerHeight - r.bottom - GAP - EDGE;
      const above = r.top - GAP - EDGE;
      // Only flip when there is genuinely more room the other way; a list that
      // jumps above the control for the sake of twenty pixels reads as a bug.
      const up = below < Math.min(MAX_HEIGHT, above) && above > below;
      const maxHeight = Math.max(120, Math.min(MAX_HEIGHT, up ? above : below));
      setBox({
        left: r.left,
        width: r.width,
        top: up ? r.top - GAP - maxHeight : r.bottom + GAP,
        maxHeight,
      });
    };

    place();
    window.addEventListener("scroll", place, true);
    window.addEventListener("resize", place);
    return () => {
      window.removeEventListener("scroll", place, true);
      window.removeEventListener("resize", place);
    };
  }, [isOpen, options.length]);

  /* The list is always rendered so downshift keeps its ref; it is only
     populated when open, which is what keeps a 753-item municipality list
     from being in the DOM the rest of the time. */
  const menu = (
    <ul
      {...getMenuProps()}
      style={
        isOpen && box
          ? {
              position: "fixed",
              top: `${box.top}px`,
              left: `${box.left}px`,
              width: `${box.width}px`,
              maxHeight: `${box.maxHeight}px`,
            }
          : undefined
      }
      class={
        isOpen && box
          ? "z-[3000] overflow-y-auto rounded-lg border border-line bg-surface p-1 shadow-lift"
          : "hidden"
      }
    >
      {isOpen && options.length === 0 && (
        <li class="px-3 py-2 text-sm text-content-faint">Nothing to choose</li>
      )}
      {/* Headings are interleaved rather than nesting the options inside
          them: downshift indexes a flat list, and wrapping each group in its
          own <ul> would renumber the items and break type-ahead across a
          group boundary. The heading is aria-hidden and not an <option>
          equivalent, so a screen reader reads the list downshift describes. */}
      {isOpen &&
        options.map((o, i) => (
          <>
            {o.group && o.group !== options[i - 1]?.group && (
              <li
                aria-hidden="true"
                class={`px-3 pb-1 text-[0.6875rem] font-semibold uppercase tracking-[0.08em] text-content-faint ${
                  i === 0 ? "pt-1.5" : "mt-1.5 border-t border-line-soft pt-2.5"
                }`}
              >
                {o.group}
              </li>
            )}
            <li
              key={o.value}
              {...getItemProps({ item: o, index: i })}
              class={`flex cursor-pointer items-center gap-2 rounded-md py-2 pr-3 text-sm ${
                o.group ? "pl-5" : "pl-3"
              } ${highlightedIndex === i ? "bg-accent-wash text-accent" : "text-content"}`}
            >
              <span class="flex-1 truncate">{o.label}</span>
              {o.hint && <span class="shrink-0 text-xs text-content-faint">{o.hint}</span>}
              {o.value === value && (
                <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2"
                     stroke-linecap="round" stroke-linejoin="round" class="size-3.5 shrink-0" aria-hidden="true">
                  <path d="M3 8.5l3.5 3.5L13 5" />
                </svg>
              )}
            </li>
          </>
        ))}
    </ul>
  );

  return (
    <div ref={anchor} class={`relative ${cls}`}>
      {/* The form still sees a plain value, so nothing around this changes.
          It stays here, in the form, while the list above does not. */}
      <input type="hidden" name={name} value={value} required={required} />

      <button
        type="button"
        disabled={disabled}
        {...getToggleButtonProps()}
        class={`field flex items-center justify-between gap-2 text-left ${
          disabled ? "cursor-not-allowed opacity-55" : "cursor-pointer"
        }`}
      >
        <span class={`truncate ${selected ? "" : "text-content-faint"}`}>
          {selected?.label ?? placeholder}
        </span>
        <svg
          viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6"
          stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"
          class={`size-4 shrink-0 text-content-faint transition-transform duration-150 ${isOpen ? "rotate-180" : ""}`}
        >
          <path d="M4 6.5l4 4 4-4" />
        </svg>
      </button>

      {createPortal(menu, document.body)}
    </div>
  );
}
