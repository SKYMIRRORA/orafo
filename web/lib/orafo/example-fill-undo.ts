/** Snapshot / restore helpers for local-utility example fill so edited input is recoverable. */

export type ExampleFillSnapshot<TOptions extends Record<string, string> = Record<string, string>> = {
  input: string;
  options: TOptions;
};

/** True when current fields differ from the tool example (user has something worth keeping). */
export function exampleFillHasPriorContent(
  current: ExampleFillSnapshot,
  example: ExampleFillSnapshot,
): boolean {
  // Non-empty input that differs from the example is always worth keeping.
  if (current.input.length > 0 && current.input !== example.input) return true;
  // Empty input (or input already equal to example) still keeps option edits.
  const keys = new Set([...Object.keys(current.options), ...Object.keys(example.options)]);
  for (const key of keys) {
    if ((current.options[key] ?? '') !== (example.options[key] ?? '')) return true;
  }
  return false;
}

/** Capture prior state only when it would be overwritten by a different example fill. */
export function captureExampleFillPrior(
  current: ExampleFillSnapshot,
  example: ExampleFillSnapshot,
): ExampleFillSnapshot | null {
  if (!exampleFillHasPriorContent(current, example)) return null;
  return { input: current.input, options: { ...current.options } };
}
