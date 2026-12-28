/** メニューはページに 1 つだけ置き、開くたびに中身と場所を変える。 */
import { useEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';

export type MenuEntry =
  | {
      label: string;
      run: () => void;
      /** 選べない理由。 */
      disabled?: string;
      checked?: boolean;
    }
  | 'separator';

let show: ((entries: MenuEntry[], from: HTMLElement | { x: number; y: number }) => void) | null =
  null;

let pressed = false;
window.addEventListener('pointerdown', () => (pressed = true), true);
window.addEventListener('pointerup', () => (pressed = false), true);
window.addEventListener('pointercancel', () => (pressed = false), true);

/** from のボタンの下、または右クリックした場所に開く。 */
export function openMenu(entries: MenuEntry[], from: HTMLElement | { x: number; y: number }): void {
  if (!pressed) {
    show?.(entries, from);
    return;
  }
  // 右クリックは押した時点で届く。離す前に開くと、離したことで閉じてしまう。
  window.addEventListener('pointerup', () => setTimeout(() => show?.(entries, from)), {
    once: true,
  });
}

export function MenuHost() {
  const [entries, setEntries] = useState<MenuEntry[]>([]);
  const [place, setPlace] = useState({ x: 0, y: 0 });
  const menu = useRef<HTMLDivElement>(null);
  const pointer = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    show = (next, from) => {
      menu.current?.hidePopover();
      flushSync(() => {
        setEntries(next);
        if (!(from instanceof HTMLElement)) {
          setPlace(from);
        }
      });
      const source = from instanceof HTMLElement ? from : pointer.current;
      if (source !== null) {
        menu.current?.showPopover({ source });
      }
    };
    return () => {
      show = null;
    };
  }, []);

  return (
    <>
      <span ref={pointer} className="pointer-anchor" style={{ left: place.x, top: place.y }} />
      <div ref={menu} className="dh-float dh-menu" popover="auto" role="menu">
        {entries.map((entry, index) =>
          entry === 'separator' ? (
            // biome-ignore lint/suspicious/noArrayIndexKey: 並びは開いている間に変わらない
            <hr key={index} />
          ) : (
            // biome-ignore lint/a11y/useAriaPropsSupportedByRole: aria-checked は menuitemcheckbox のときだけ付く
            <button
              key={entry.label}
              type="button"
              className="dh-row"
              role={entry.checked === undefined ? 'menuitem' : 'menuitemcheckbox'}
              aria-checked={entry.checked}
              aria-disabled={entry.disabled !== undefined}
              title={entry.disabled}
              onClick={() => {
                if (entry.disabled === undefined) {
                  menu.current?.hidePopover();
                  entry.run();
                }
              }}
            >
              {entry.checked === undefined ? null : <span className="dh-row-glyph dh-menu-check" />}
              <span className="dh-row-text">
                <span className="dh-row-title">{entry.label}</span>
              </span>
            </button>
          ),
        )}
      </div>
    </>
  );
}
