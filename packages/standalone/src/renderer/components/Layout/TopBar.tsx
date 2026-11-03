import { useEffect, useRef, useState } from 'react';

import type { RunOptions } from '../../types';
import { IconButton } from '../common/IconButton';
import { RunOptionsPanel } from '../Panels/RunOptionsPanel';
import { IconChevronDown, IconPlay } from '../Tree/icons';

/** Title bar over the sidebar: the workspace name, next to the native traffic lights. */
export function TitleBar(props: { workspaceRoot: string }) {
  const workspaceName =
    props.workspaceRoot.split(/[\\/]/).filter(Boolean).pop() || props.workspaceRoot;

  return (
    <header className="titleBar">
      <span className="workspaceName" title={props.workspaceRoot}>
        {workspaceName}
      </span>
    </header>
  );
}

type ToolbarActionsProps = {
  running: boolean;
  gitIntegration: boolean | null;
  onRun: (options: RunOptions) => void;
  onGitIntegration: (enabled: boolean) => void;
};

/** Actions on the whole workspace, at the right end of the title bar. */
export function ToolbarActions(props: ToolbarActionsProps) {
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) {
      return undefined;
    }
    function onPointerDown(event: PointerEvent) {
      if (!containerRef.current?.contains(event.target as Node)) {
        setOpen(false);
      }
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setOpen(false);
      }
    }
    window.addEventListener('pointerdown', onPointerDown);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  return (
    <div className="runSplit" ref={containerRef}>
      {props.running && <span className="runningLabel">実行中…</span>}
      <IconButton
        icon={<IconPlay />}
        label="テストを実行 (⌘R)"
        disabled={props.running}
        onClick={() => props.onRun({ freezeBestScores: false })}
      />
      <IconButton
        icon={<IconChevronDown />}
        label="実行オプション"
        size="sm"
        expanded={open}
        disabled={props.running}
        onClick={() => setOpen((current) => !current)}
      />
      {open && (
        <div className="popover">
          <RunOptionsPanel
            onRun={(options) => {
              setOpen(false);
              props.onRun(options);
            }}
          >
            <label className="checkboxControl">
              <input
                type="checkbox"
                checked={props.gitIntegration === true}
                onChange={(event) => props.onGitIntegration(event.target.checked)}
              />
              <span title="実行の前後にコミットし、実行ごとのソースと差分を見られるようにします">
                Git 連携 (このワークスペースの設定)
              </span>
            </label>
          </RunOptionsPanel>
        </div>
      )}
    </div>
  );
}
