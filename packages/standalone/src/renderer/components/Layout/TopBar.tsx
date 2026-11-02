import type { PahcerStatusView } from '@pahcer/core/application/dtos/pahcerUIState';
import { useEffect, useRef, useState } from 'react';

import type { RunOptions } from '../../types';
import { IconButton } from '../common/IconButton';
import { RunOptionsPanel } from '../Panels/RunOptionsPanel';
import { IconChevronDown, IconPlay, IconRefresh } from '../Tree/icons';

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
  status: PahcerStatusView | undefined;
  onRun: (options: RunOptions) => void;
  onReload: () => void;
};

/** Actions that apply to the whole workspace, at the right end of the title bar. */
export function ToolbarActions(props: ToolbarActionsProps) {
  const ready = props.status === 'ready';

  return (
    <>
      <RunSplitButton disabled={!ready} onRun={props.onRun} />
      <IconButton icon={<IconRefresh />} label="結果を更新 (⌘⇧R)" onClick={props.onReload} />
    </>
  );
}

/** Play runs with the config's defaults; the chevron opens the detailed options in a popover. */
function RunSplitButton(props: { disabled: boolean; onRun: (options: RunOptions) => void }) {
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
      <IconButton
        icon={<IconPlay />}
        label="テストを実行 (⌘R)"
        disabled={props.disabled}
        onClick={() => props.onRun({ freezeBestScores: false })}
      />
      <IconButton
        icon={<IconChevronDown />}
        label="実行オプション"
        size="sm"
        expanded={open}
        disabled={props.disabled}
        onClick={() => setOpen((current) => !current)}
      />
      {open && (
        <div className="popover">
          <RunOptionsPanel
            onRun={(options) => {
              setOpen(false);
              props.onRun(options);
            }}
          />
        </div>
      )}
    </div>
  );
}
