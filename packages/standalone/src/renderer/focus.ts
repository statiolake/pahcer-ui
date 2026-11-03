/**
 * What the main area shows. There is exactly one, so nothing can disagree with it.
 * Runs: the checked runs (one or more); `anchor` is the row the tree's cursor is on.
 */
export type Focus =
  | { kind: 'case'; executionId: string; seed: number }
  | { kind: 'runs'; anchor: string };

export function sameFocus(a: Focus | null, b: Focus | null): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}
