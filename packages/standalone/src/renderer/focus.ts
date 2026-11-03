/** What the main area shows. There is exactly one, so nothing can disagree with it. */
export type Focus =
  | { kind: 'case'; executionId: string; seed: number }
  | { kind: 'execution'; executionId: string }
  | { kind: 'comparison' };

export function sameFocus(a: Focus | null, b: Focus | null): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}
