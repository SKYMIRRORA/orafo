/** Track A honesty: same-named read-only object select requires disambiguation.
 *
 * soleSelectDefaultId auto-advances only when exactly one option id exists.
 * This helper covers the adjacent knife: when several read-only targets share a
 * display name, do not silently pick one — resolve by name only when unique,
 * and surface colliding option labels with a short id suffix.
 *
 * Distinct from soleSelect: name collision needs ≥2 options. A sole option may
 * still auto-select even if its name is blank.
 */

export type SameNameReadSelectKind = "unique" | "ambiguous" | "missing";

export function selectDisplayName(name: string | null | undefined, emptyFallback = ""): string {
  const trimmed = (name ?? "").trim();
  return trimmed || emptyFallback;
}

export function optionsSharingDisplayName(
  options: ReadonlyArray<{ id: string; name?: string | null }>,
  name: string,
  emptyFallback = "",
): Array<{ id: string; name?: string | null }> {
  const key = selectDisplayName(name, emptyFallback);
  return options.filter(option => selectDisplayName(option.name, emptyFallback) === key);
}

export function classifyNamedReadSelect(input: {
  options: ReadonlyArray<{ id: string; name?: string | null }>;
  name: string;
  emptyFallback?: string;
}): SameNameReadSelectKind {
  const matches = optionsSharingDisplayName(input.options, input.name, input.emptyFallback ?? "");
  if (matches.length === 0) return "missing";
  if (matches.length === 1) return "unique";
  return "ambiguous";
}

/** Return the sole matching id for a display name; "" when missing or ambiguous. */
export function resolveUniqueNamedReadId(input: {
  options: ReadonlyArray<{ id: string; name?: string | null }>;
  name: string;
  emptyFallback?: string;
}): string {
  const matches = optionsSharingDisplayName(input.options, input.name, input.emptyFallback ?? "");
  return matches.length === 1 ? matches[0].id : "";
}

/** True when candidate's display name is shared with another option (blocks silent pick). */
export function sameNameBlocksSilentSelect(input: {
  options: ReadonlyArray<{ id: string; name?: string | null }>;
  candidateId: string;
  emptyFallback?: string;
}): boolean {
  const candidate = input.options.find(option => option.id === input.candidateId);
  if (!candidate) return true;
  const emptyFallback = input.emptyFallback ?? "";
  return optionsSharingDisplayName(input.options, selectDisplayName(candidate.name, emptyFallback), emptyFallback).length > 1;
}

/**
 * Read-only picker default id with same-name honesty.
 * - Keep selectedId (including pending ids absent from the list).
 * - Sole option → that id (soleSelect KEEP).
 * - Among many: never invent, unless preferFirstIfUniqueName and the first
 *   option's display name is unique in the list (legacy first-of-many tightened
 *   only for same-name collisions).
 */
export function readOnlySelectDefaultId(input: {
  options: ReadonlyArray<{ id: string; name?: string | null }>;
  selectedId: string;
  preferFirstIfUniqueName?: boolean;
  emptyFallback?: string;
}): string {
  if (input.selectedId) return input.selectedId;
  if (input.options.length === 1) return input.options[0].id;
  if (input.preferFirstIfUniqueName && input.options.length > 1) {
    const first = input.options[0];
    if (!sameNameBlocksSilentSelect({
      options: input.options,
      candidateId: first.id,
      emptyFallback: input.emptyFallback,
    })) {
      return first.id;
    }
  }
  return "";
}

/** Option label: append short id when this display name collides among options. */
export function sameNameReadOptionLabel(input: {
  options: ReadonlyArray<{ id: string; name?: string | null }>;
  id: string;
  name?: string | null;
  emptyFallback?: string;
}): string {
  const emptyFallback = input.emptyFallback ?? "";
  const raw = selectDisplayName(input.name, emptyFallback) || input.id.slice(0, 8);
  const collisions = optionsSharingDisplayName(input.options, raw, emptyFallback);
  if (collisions.length > 1) return `${raw} · ${input.id.slice(0, 8)}`;
  return raw;
}
