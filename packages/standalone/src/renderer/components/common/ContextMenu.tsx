import { useEffect, useRef } from 'react';

export type MenuItem = { label: string; onSelect: () => void } | 'separator';

export type MenuRequest = { x: number; y: number; items: MenuItem[] };

/** A right-click menu at the pointer. Any click elsewhere or Esc closes it. */
export function ContextMenu(props: { request: MenuRequest | null; onClose: () => void }) {
  const menu = useRef<HTMLDivElement>(null);
  const { request, onClose } = props;

  useEffect(() => {
    if (!request) {
      return undefined;
    }
    const close = (event: Event) => {
      if (!(event.target instanceof Node && menu.current?.contains(event.target))) {
        onClose();
      }
    };
    const onEscape = (event: KeyboardEvent) => event.key === 'Escape' && onClose();
    window.addEventListener('pointerdown', close);
    window.addEventListener('keydown', onEscape);
    window.addEventListener('blur', onClose);
    return () => {
      window.removeEventListener('pointerdown', close);
      window.removeEventListener('keydown', onEscape);
      window.removeEventListener('blur', onClose);
    };
  }, [request, onClose]);

  if (!request) {
    return null;
  }
  // Keep the menu inside the window.
  const left = Math.min(request.x, window.innerWidth - 240);
  const top = Math.min(request.y, window.innerHeight - request.items.length * 28 - 12);
  return (
    <div className="contextMenu" role="menu" ref={menu} style={{ left, top }}>
      {request.items.map((item, index) =>
        item === 'separator' ? (
          // biome-ignore lint/suspicious/noArrayIndexKey: separators have no identity
          <hr key={index} />
        ) : (
          <button
            type="button"
            role="menuitem"
            key={item.label}
            onClick={() => {
              onClose();
              item.onSelect();
            }}
          >
            {item.label}
          </button>
        ),
      )}
    </div>
  );
}
