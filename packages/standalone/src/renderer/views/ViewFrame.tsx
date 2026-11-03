import { createContext, type ReactNode, useContext } from 'react';

/** The app-wide actions shown at the right end of every view's bar. */
export const ToolbarContext = createContext<ReactNode>(null);

export type Tab<T extends string> = { id: T; label: string; disabled?: string };

type ViewFrameProps<T extends string> = {
  title: ReactNode;
  tabs?: Tab<T>[];
  activeTab?: T;
  onTab?: (tab: T) => void;
  actions?: ReactNode;
  children: ReactNode;
};

/** A view: its bar (title, tabs, actions) over its content. */
export function ViewFrame<T extends string>(props: ViewFrameProps<T>) {
  const toolbar = useContext(ToolbarContext);
  return (
    <section className="mainPanel">
      <nav className="panelTabs">
        <div className="panelTabsList">
          <span className="viewTitle">{props.title}</span>
          {props.tabs?.map((tab) => (
            <button
              type="button"
              key={tab.id}
              className={props.activeTab === tab.id ? 'active' : ''}
              aria-disabled={tab.disabled ? 'true' : undefined}
              title={tab.disabled}
              onClick={() => !tab.disabled && props.onTab?.(tab.id)}
            >
              {tab.label}
            </button>
          ))}
        </div>
        <div className="panelTabsActions">
          {props.actions}
          {props.actions && toolbar && <span className="toolbarDivider" aria-hidden="true" />}
          {toolbar}
        </div>
      </nav>
      <div className="viewBody">{props.children}</div>
    </section>
  );
}

/** What every view shows while loading, after failing, or when empty. */
export function ViewMessage(props: { text: string; detail?: string; error?: boolean }) {
  return (
    <div
      className={props.error ? 'viewMessage error' : 'viewMessage'}
      role={props.error ? 'alert' : undefined}
    >
      <strong>{props.text}</strong>
      {props.detail && <span>{props.detail}</span>}
    </div>
  );
}
