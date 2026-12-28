/** 見えているところだけを描く一覧。実行が何百、seed が何千あっても重くならない。 */
import { type ReactNode, useEffect, useLayoutEffect, useRef, useState } from 'react';

const OVERSCAN = 6;

interface RowsProps<T> {
  items: T[];
  keyOf: (item: T) => string;
  /** 行の高さを決めるトークン。 */
  size: 'row' | 'double';
  label: string;
  /** 開いているもの。 */
  selected?: string;
  /** いくつも選べる一覧で、選ばれているか。 */
  isSelected?: (key: string) => boolean;
  onOpen: (item: T) => void;
  onContextMenu?: (item: T, at: { x: number; y: number }) => void;
  render: (item: T) => ReactNode;
  className?: string;
}

export function Rows<T>(props: RowsProps<T>) {
  const {
    items,
    keyOf,
    size,
    label,
    selected,
    isSelected,
    onOpen,
    onContextMenu,
    render,
    className,
  } = props;
  const box = useRef<HTMLDivElement>(null);
  const [view, setView] = useState({ top: 0, height: 0, row: 28 });
  /** キーのある行。 */
  const [current, setCurrent] = useState<string | null>(null);
  const [focused, setFocused] = useState(false);

  useLayoutEffect(() => {
    const element = box.current;
    if (element === null) {
      return;
    }
    const measure = () => {
      const token = size === 'row' ? '--dh-row-height' : '--dh-row-height-double';
      const probe = document.createElement('div');
      probe.style.height = `var(${token})`;
      element.append(probe);
      const row = probe.getBoundingClientRect().height || 28;
      probe.remove();
      setView((before) => ({ ...before, height: element.clientHeight, row }));
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, [size]);

  const indexOf = (key: string | null | undefined) =>
    key === null || key === undefined ? -1 : items.findIndex((item) => keyOf(item) === key);

  const reveal = (index: number) => {
    const element = box.current;
    if (element === null || index < 0) {
      return;
    }
    const top = index * view.row;
    if (top < element.scrollTop) {
      element.scrollTop = top;
    } else if (top + view.row > element.scrollTop + element.clientHeight) {
      element.scrollTop = top + view.row - element.clientHeight;
    }
  };

  // 開き直したときや、ほかの場所から選ばれたときに、選んでいる行を見せる。
  const shownSelection = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (selected !== shownSelection.current && view.height > 0) {
      shownSelection.current = selected;
      reveal(indexOf(selected));
    }
  });

  const move = (event: React.KeyboardEvent, to: number) => {
    event.preventDefault();
    const index = Math.max(0, Math.min(items.length - 1, to));
    const item = items[index];
    if (item !== undefined) {
      setCurrent(keyOf(item));
      reveal(index);
    }
  };

  const at = Math.max(0, indexOf(current ?? selected));
  const page = Math.max(1, Math.floor(view.height / view.row) - 1);
  const onKeyDown = (event: React.KeyboardEvent) => {
    if (event.ctrlKey || event.metaKey || event.altKey) {
      return;
    }
    switch (event.key) {
      case 'ArrowDown':
      case 'j':
        return move(event, at + 1);
      case 'ArrowUp':
      case 'k':
        return move(event, at - 1);
      case 'PageDown':
        return move(event, at + page);
      case 'PageUp':
        return move(event, at - page);
      case 'Home':
        return move(event, 0);
      case 'End':
        return move(event, items.length - 1);
      case 'Enter': {
        event.preventDefault();
        const item = items[at];
        if (item !== undefined) {
          onOpen(item);
        }
        return;
      }
      case 'ContextMenu':
      case 'F10': {
        const item = items[at];
        const element = box.current;
        if (
          onContextMenu !== undefined &&
          item !== undefined &&
          element !== null &&
          (event.key === 'ContextMenu' || event.shiftKey)
        ) {
          event.preventDefault();
          const edge = element.getBoundingClientRect();
          onContextMenu(item, {
            x: edge.left + 24,
            y: edge.top + (at + 1) * view.row - element.scrollTop,
          });
        }
      }
    }
  };

  const first = Math.max(0, Math.floor(view.top / view.row) - OVERSCAN);
  const last = Math.min(items.length, Math.ceil((view.top + view.height) / view.row) + OVERSCAN);
  const activeKey = items[at] === undefined ? undefined : keyOf(items[at]);
  return (
    <div
      ref={box}
      className={`rows ${className ?? ''}`}
      role="listbox"
      aria-multiselectable={isSelected !== undefined}
      tabIndex={0}
      aria-label={label}
      aria-activedescendant={focused && activeKey !== undefined ? `row-${activeKey}` : undefined}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
      onKeyDown={onKeyDown}
      onScroll={(event) => {
        const top = event.currentTarget.scrollTop;
        setView((before) => ({ ...before, top }));
      }}
    >
      <div style={{ height: items.length * view.row, position: 'relative' }}>
        {items.slice(first, last).map((item, offset) => {
          const key = keyOf(item);
          return (
            // biome-ignore lint/a11y/useKeyWithClickEvents: キーは一覧が受け取る
            // biome-ignore lint/a11y/useFocusableInteractive: フォーカスは一覧が持ち、行には移さない
            <div
              key={key}
              id={`row-${key}`}
              className="dh-row virtual-row"
              data-lines={size === 'double' ? '2' : undefined}
              role="option"
              aria-selected={isSelected === undefined ? key === selected : isSelected(key)}
              data-current={focused && key === activeKey ? '' : undefined}
              style={{ top: (first + offset) * view.row, height: view.row }}
              onClick={() => {
                setCurrent(key);
                onOpen(item);
              }}
              onContextMenu={(event) => {
                if (onContextMenu !== undefined) {
                  event.preventDefault();
                  setCurrent(key);
                  onContextMenu(item, { x: event.clientX, y: event.clientY });
                }
              }}
            >
              {render(item)}
            </div>
          );
        })}
      </div>
    </div>
  );
}
