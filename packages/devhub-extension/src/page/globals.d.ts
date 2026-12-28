/** DevHub が枠の先頭で用意するもの。 */
declare const devhub: {
  post(message: unknown): void;
  onMessage(fn: (message: unknown) => void): { dispose(): void };
};

declare module '/.devhub/parts.js' {
  export function arrive(element: Element): Animation | undefined;
  export function leave(element: Element): Animation | undefined;
}

interface HTMLElement {
  /** source はメニューを開いたもの。TypeScript の lib にはまだない。 */
  showPopover(options?: { source?: HTMLElement }): void;
}
