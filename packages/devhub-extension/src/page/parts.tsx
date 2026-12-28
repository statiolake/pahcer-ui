/** 画面のあちこちで使う小さな部品。見た目はすべて DevHub のもの。 */
import type { OverviewDifference, SeedChange } from '@pahcer/protocol/overview';
import { type ReactNode, useEffect, useRef, useState } from 'react';

export function Icon({ name }: { name: string }) {
  return <span className={`dh-icon dh-icon-${name}`} aria-hidden="true" />;
}

export function IconButton(props: {
  icon: string;
  label: string;
  small?: boolean;
  disabled?: boolean;
  onClick: (event: React.MouseEvent<HTMLButtonElement>) => void;
}) {
  return (
    <button
      type="button"
      className="dh-icon-button"
      data-size={props.small ? 'small' : undefined}
      title={props.label}
      aria-label={props.label}
      disabled={props.disabled}
      onClick={props.onClick}
    >
      <Icon name={props.icon} />
    </button>
  );
}

export function Button(props: {
  children: ReactNode;
  kind?: 'primary' | 'quiet';
  small?: boolean;
  title?: string;
  disabled?: boolean;
  onClick: (event: React.MouseEvent<HTMLButtonElement>) => void;
}) {
  return (
    <button
      type="button"
      className="dh-button"
      data-kind={props.kind}
      data-size={props.small ? 'small' : undefined}
      title={props.title}
      disabled={props.disabled}
      onClick={props.onClick}
    >
      {props.children}
    </button>
  );
}

export function Segmented<T extends string>(props: {
  label: string;
  value: T;
  options: { value: T; label: ReactNode; title?: string; disabled?: boolean }[];
  onChange: (value: T) => void;
}) {
  return (
    <div className="dh-segmented" role="radiogroup" aria-label={props.label}>
      {props.options.map((option) => (
        // biome-ignore lint/a11y/useSemanticElements: DevHub の部品はこの形で書く
        <button
          key={option.value}
          type="button"
          role="radio"
          className="dh-button"
          aria-checked={option.value === props.value}
          title={option.title}
          disabled={option.disabled}
          onClick={() => props.onChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

/** メモ。押すとその場で書き換えられ、Enter か、よそを押すと決まる。 */
export function Note(props: { value: string; onChange: (value: string) => void }) {
  const [draft, setDraft] = useState<string | null>(null);
  const field = useRef<HTMLInputElement>(null);
  const editing = draft !== null;
  useEffect(() => {
    if (editing) {
      field.current?.focus();
    }
  }, [editing]);
  const commit = () => {
    if (draft !== null && draft !== props.value) {
      props.onChange(draft);
    }
    setDraft(null);
  };
  if (draft === null) {
    return (
      <button
        type="button"
        className="dh-hit note"
        data-empty={props.value === '' ? '' : undefined}
        title="メモを書く"
        onClick={() => setDraft(props.value)}
      >
        <Icon name="edit" />
        <span>{props.value === '' ? '何を試したかをメモする' : props.value}</span>
      </button>
    );
  }
  return (
    <input
      ref={field}
      className="dh-field note-field"
      aria-label="メモ"
      placeholder="例: 焼きなましの温度を下げた"
      value={draft}
      onChange={(event) => setDraft(event.target.value)}
      onBlur={commit}
      onKeyDown={(event) => {
        if (event.nativeEvent.isComposing) {
          return;
        }
        if (event.key === 'Enter') {
          commit();
        } else if (event.key === 'Escape') {
          event.stopPropagation();
          setDraft(null);
        }
      }}
    />
  );
}

/** 良くなった seed と悪くなった seed の割合。 */
export function ChangeBar({ difference }: { difference: OverviewDifference }) {
  const { better, recovered, same, worse, failed, commonSeeds } = difference;
  const share = (count: number) => ({ width: `${(count / commonSeeds) * 100}%` });
  return (
    <span className="change-bar" aria-hidden="true">
      <span data-change="better" style={share(better + recovered)} />
      <span data-change="same" style={share(same)} />
      <span data-change="worse" style={share(worse)} />
      <span data-change="failed" style={share(failed)} />
    </span>
  );
}

export function ChangeCounts({ difference }: { difference: OverviewDifference }) {
  const { better, recovered, worse, failed } = difference;
  return (
    <span className="change-counts">
      改善 {better + recovered}・悪化 {worse + failed}
      {failed > 0 ? <span className="bad">（失敗 {failed}）</span> : null}
    </span>
  );
}

export const isWorse = (change: SeedChange): boolean => change === 'worse' || change === 'failed';
export const isBetter = (change: SeedChange): boolean =>
  change === 'better' || change === 'recovered';
