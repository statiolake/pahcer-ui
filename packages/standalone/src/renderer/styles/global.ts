import { designTokens } from './tokens';

export const globalStyles = `
${designTokens}

* { box-sizing: border-box; }
*::-webkit-scrollbar { width: 10px; height: 10px; }
*::-webkit-scrollbar-track, *::-webkit-scrollbar-corner { background: transparent; }
*::-webkit-scrollbar-thumb {
  background: var(--scroll-thumb);
  border: 3px solid transparent;
  border-radius: 5px;
  background-clip: padding-box;
}
*::-webkit-scrollbar-thumb:hover { background-color: var(--soft); background-clip: padding-box; }
html, body, #root { height: 100%; }
body {
  -webkit-font-smoothing: antialiased;
  user-select: none;
  cursor: default;
  margin: 0;
  background: var(--bg);
  color: var(--text);
  font-family: var(--font-sans);
  font-size: var(--fs-base);
  line-height: var(--lh-base);
  overflow: hidden;
}
button, .button, input, select, textarea { font: inherit; letter-spacing: 0; }
button, .button {
  min-height: var(--control-base);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
  color: var(--text);
  padding: var(--space-1) var(--space-3);
  cursor: pointer;
  text-decoration: none;
  transition:
    background-color 120ms ease,
    border-color 120ms ease,
    color 120ms ease,
    box-shadow 120ms ease,
    opacity 160ms ease;
}
button:hover, .button:hover { background: var(--surface-muted); border-color: var(--line-strong); }
button:focus-visible, .button:focus-visible, input:focus-visible, select:focus-visible {
  outline: var(--size-focus-ring) solid var(--accent-line);
  outline-offset: var(--size-hairline);
}
.visuallyHidden {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
  border: 0;
}
button:disabled {
  color: var(--soft);
  background: var(--surface-muted);
  cursor: not-allowed;
}
.button.primary {
  border-color: var(--accent);
  background: var(--accent);
  color: var(--on-accent);
  font-weight: 650;
}
.button.primary:hover { background: var(--accent-strong); border-color: var(--accent-strong); }
.button.secondary { background: var(--surface); }
input, select, textarea, pre, code, .selectable {
  user-select: text;
}
input, select, textarea {
  min-height: var(--control-base);
  width: 100%;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
  color: var(--text);
  padding: var(--space-1) var(--space-2);
}
textarea { resize: vertical; line-height: var(--lh-base); }
input::placeholder, textarea::placeholder { color: var(--soft); }
main {
  height: 100vh;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.commandBar {
  flex: 0 0 auto;
  min-height: var(--bar-base);
  border-bottom: 1px solid var(--line);
  background: var(--surface-translucent);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-1) var(--space-3);
  position: relative;
  z-index: var(--z-sticky);
  backdrop-filter: blur(var(--blur-sm));
}
.commandBarCenter { flex: 1 1 auto; min-width: var(--space-5); }
.brand {
  min-width: 0;
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-2);
}
.brand strong { font-size: var(--fs-lg); line-height: var(--lh-tight); }
.brand span {
  color: var(--muted);
  font-size: var(--fs-sm);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 40vw;
}
.topBarActions {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  justify-content: flex-end;
}
.sectionLabel {
  color: var(--muted);
  font-size: var(--fs-xs);
  font-weight: 700;
  letter-spacing: 0;
  text-transform: uppercase;
}
.iconButton {
  min-height: var(--control-md);
  min-width: var(--control-md);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--muted);
  cursor: pointer;
  line-height: var(--lh-solid);
  padding: 0;
  transition:
    background 120ms ease,
    color 120ms ease,
    border-color 120ms ease,
    opacity 160ms ease;
}
.iconButton.sm {
  min-height: var(--control-sm);
  min-width: var(--control-sm);
}
.iconButton.ghost:hover:not(:disabled) {
  border-color: transparent;
  background: var(--surface-muted);
  color: var(--text);
}
.iconButton.ghost.active {
  border-color: transparent;
  background: var(--accent-soft);
  color: var(--accent-text);
}
.iconButton.primary {
  border-color: var(--accent);
  background: var(--accent);
  color: var(--on-accent);
}
.iconButton.primary:hover:not(:disabled) {
  border-color: var(--accent-strong);
  background: var(--accent-strong);
}
.iconButton:disabled {
  opacity: 0.45;
  pointer-events: none;
}
.iconButton:focus-visible {
  outline: var(--size-focus-ring) solid var(--accent-line);
  outline-offset: var(--size-hairline);
}
.commands { display: flex; align-items: center; gap: var(--space-2); flex-wrap: wrap; }
.srOnly {
  position: absolute;
  width: var(--size-hairline);
  height: var(--size-hairline);
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
}
.notice {
  margin: var(--space-2) var(--space-4) 0;
  border: 1px solid var(--accent-line);
  border-left: var(--size-accent-line) solid var(--accent);
  border-radius: var(--radius-md);
  background: var(--surface);
  padding: var(--space-2) var(--space-3);
  color: var(--accent-bg-text);
}
.notice.error {
  border-color: var(--danger-line);
  border-left-color: var(--danger);
  color: var(--danger-text);
  background: var(--danger-soft);
}
.excerptNotice { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); }
.welcome {
  flex: 1;
  width: 100%;
  display: grid;
  place-items: center;
  padding: var(--space-5) var(--space-4);
}
.welcomeCard {
  width: min(var(--width-welcome), 100%);
  padding: var(--space-5);
}
.welcomeIcon {
  width: var(--size-icon-frame);
  height: var(--size-icon-frame);
  display: grid;
  place-items: center;
  margin-bottom: var(--space-4);
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface-muted);
}
.welcomeIcon.accent {
  border-color: var(--accent-line);
  background: var(--accent-soft);
}
.welcomeIcon.danger {
  border-color: var(--danger-line);
  background: var(--danger-soft);
}
.welcomeIcon .treeIcon {
  width: var(--size-icon-lg);
  height: var(--size-icon-lg);
  flex-basis: var(--size-icon-lg);
}
.welcome h1 {
  margin: 0 0 var(--space-2);
  font-size: var(--fs-2xl);
  line-height: var(--lh-tight);
}
.welcomeDescription {
  margin: 0;
  color: var(--muted);
  font-size: var(--fs-base);
}
.welcomeSteps {
  display: grid;
  gap: var(--space-2);
  margin: var(--space-4) 0 0;
  padding-left: var(--space-4);
  color: var(--muted);
}
.welcomeSteps code, .welcomeMeta code {
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--surface-muted);
  color: var(--text);
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
  padding: var(--size-hairline) var(--space-1);
}
.welcomeActions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-top: var(--space-5);
}
.welcomeMeta {
  display: grid;
  gap: var(--space-1);
  margin-top: var(--space-5);
  color: var(--muted);
  font-size: var(--fs-sm);
}
.welcomeMeta code {
  display: block;
  width: 100%;
  overflow-wrap: anywhere;
}
.initializationShell {
  flex: 1;
  min-height: 0;
  display: flex;
  justify-content: center;
  padding: var(--space-3);
}
.initializationMainPanel {
  width: min(var(--width-panel-narrow), 100%);
}
.globalLoading {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  z-index: var(--z-loading);
  height: var(--size-loading-line);
  overflow: hidden;
  background: var(--loading-track);
}
.globalLoading::before {
  content: "";
  position: absolute;
  top: 0;
  left: 0;
  bottom: 0;
  width: 45%;
  background: var(--accent);
  opacity: 0.82;
  animation: globalLoadingSweep 1.2s ease-in-out infinite;
}
@keyframes globalLoadingSweep {
  0% { transform: translateX(-120%); }
  100% { transform: translateX(260%); }
}
.toastContainer {
  position: fixed;
  right: var(--space-4);
  bottom: var(--space-4);
  z-index: var(--z-toast);
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  width: min(var(--width-toast), calc(100vw - (var(--space-4) * 2)));
}
.toast {
  position: relative;
  min-height: var(--control-lg);
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-2);
  overflow: hidden;
  border: 1px solid var(--line);
  border-left: var(--size-accent-line) solid var(--accent);
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
  color: var(--text);
  padding: var(--space-2);
  animation: toastEnter 160ms ease-out;
  transition:
    opacity 160ms ease,
    transform 160ms ease;
}
.toast span {
  min-width: 0;
  overflow-wrap: anywhere;
}
.toast.success {
  border-color: var(--accent-line);
  border-left-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent-text);
}
.toast.error {
  border-color: var(--danger-line);
  border-left-color: var(--danger);
  background: var(--danger-soft);
  color: var(--danger-text);
}
.toast.closing {
  opacity: 0;
  transform: translateY(calc(var(--space-2) * 0.75));
}
.toastClose {
  min-height: var(--control-sm);
  width: var(--control-sm);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  padding: 0;
}
.toastClose:hover {
  border-color: transparent;
  background: var(--danger-hover-bg);
}
@keyframes toastEnter {
  from {
    opacity: 0;
    transform: translateY(calc(var(--space-2) * 0.75));
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
.workbench {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: var(--sidebar-w, 320px) minmax(0, 1fr);
  overflow: hidden;
}
.sideBar, .mainPanel {
  min-height: 0;
  background: var(--surface);
  overflow: hidden;
}
.sideBar {
  position: relative;
  display: flex;
  flex-direction: column;
  border-right: 1px solid var(--line);
}
.sideBarResizer {
  position: absolute;
  top: 0;
  right: -3px;
  bottom: 0;
  width: 5px;
  z-index: 3;
  cursor: col-resize;
}
.sideBarResizer:hover, .sideBarResizer.active { background: var(--accent); opacity: 0.5; }
.titleDrag {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  height: var(--bar-base);
}
/* Room for the native traffic lights. */
.titleBar {
  flex: none;
  height: var(--bar-base);
  display: flex;
  align-items: center;
  padding: 0 var(--space-3) 0 84px;
  border-bottom: 1px solid var(--line);
}
.titleBar .workspaceName {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 600;
}
.panelHeader p {
  margin: var(--space-1) 0 0;
  color: var(--muted);
  font-size: var(--fs-sm);
}
.treeToolbar {
  min-height: var(--control-lg);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-1) var(--space-2);
}
.treeToolbar > .toggleGroup {
  flex: 0 0 auto;
}
.treeToolbar > .sortControl {
  flex: 1 1 0;
  min-width: 0;
}
.treeToolbar select {
  flex: 1 1 0;
  width: 100%;
  min-width: 0;
}
.sortControl {
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--muted);
}
.sortControl .treeIcon {
  color: var(--muted);
}
.panelTabs button {
  min-height: var(--control-base);
  border: 0;
  border-bottom: var(--size-tree-line) solid transparent;
  border-radius: 0;
  background: transparent;
  color: var(--muted);
  padding: var(--space-1) var(--space-2);
  font-weight: 500;
}
.panelTabs button:hover:not([aria-disabled="true"]):not(.active) {
  background: var(--surface-muted);
  color: var(--text);
}
.panelTabs button.active {
  border-bottom-color: var(--accent);
  background: transparent;
  color: var(--accent-text);
  font-weight: 650;
}
.panelTabs button[aria-disabled="true"] {
  opacity: 0.45;
  cursor: not-allowed;
}
.panelTabsActions .button {
  padding: var(--space-1) var(--space-3);
}
.tree {
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: scroll;
  scrollbar-gutter: stable;
  list-style: none;
  margin: 0;
  padding: var(--space-1) 0;
}
.treeGroup {
  border: 0;
  border-radius: 0;
  padding: 0;
}
.executionTreeGroup {
  --execution-commit-lane-x: 16px;
  --execution-commit-row-center-y: calc(var(--control-md) / 2);
  --execution-commit-dot-color: var(--accent);
  position: relative;
}
.executionTreeGroup > .treeRow,
.executionTreeGroup > .children {
  position: relative;
  z-index: 1;
}
.commitGraphGroup.commitGraphStatus-success {
  --execution-commit-dot-color: var(--success);
}
.commitGraphGroup.commitGraphStatus-warning {
  --execution-commit-dot-color: var(--warn);
}
.commitGraphGroup.commitGraphStatus-danger {
  --execution-commit-dot-color: var(--danger);
}
.commitGraphGroup::before,
.commitGraphGroup::after {
  content: "";
  position: absolute;
  left: var(--execution-commit-lane-x);
  z-index: 0;
  width: 1px;
  transform: translateX(-50%);
  background: var(--execution-commit-dot-color);
  pointer-events: none;
}
.commitGraphGroup::before {
  top: 0;
  height: calc(var(--control-md) / 2);
}
.commitGraphGroup.connectsPrevious::before {
  top: 0;
  height: calc(var(--control-md) / 2);
}
.commitGraphGroup::after {
  top: var(--execution-commit-row-center-y);
  bottom: calc(100% - var(--control-md));
}
.commitGraphGroup.connectsNext::after {
  bottom: 0;
}
.treeRow {
  position: relative;
  min-height: var(--control-md);
  width: 100%;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  text-align: left;
  border: 0;
  background: transparent;
  padding: 0 var(--space-2);
  border-radius: 0;
  color: var(--text);
}
.treeRow:hover { background: var(--bg-hover); }
.treeRow.selected, .treeRow.selected:hover { background: var(--bg-selected); }
.treeRow.latest .treeLabel {
  font-weight: 600;
}
.caseRow.failed { color: var(--danger-text); }
.caseRow.failed .description {
  color: var(--danger-text);
}
.seedExecutionRow.failed .treeLabel {
  color: var(--danger-text);
}
.leadSlot {
  position: relative;
  z-index: 1;
  width: 16px;
  height: 16px;
  flex: none;
  display: grid;
  place-items: center;
}
.leadSlot > * { grid-area: 1 / 1; }
.treeCheckbox {
  width: 14px;
  height: 14px;
  min-height: 14px;
  margin: 0;
  accent-color: var(--accent);
  opacity: 0;
}
/* The checkbox takes over the status icon's slot on hover and while selected. */
.treeRow:hover .treeCheckbox, .treeCheckbox:checked, .treeCheckbox:focus-visible { opacity: 1; }
.treeRow:hover .leadSlot > :not(.treeCheckbox),
.leadSlot:has(:checked) > :not(.treeCheckbox) { visibility: hidden; }
.commitDot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: var(--execution-commit-dot-color);
}
.treeIcon {
  width: var(--size-icon-sm);
  height: var(--size-icon-sm);
  flex: 0 0 var(--size-icon-sm);
}
.executionStatusIcon {
  position: relative;
  align-self: stretch;
  width: var(--size-icon-sm);
  min-height: var(--size-icon-sm);
  flex: 0 0 var(--size-icon-sm);
  display: grid;
  place-items: center;
}
.executionStatusIcon .treeIcon {
  position: relative;
  z-index: 1;
}
.treeLabel {
  min-width: 0;
  flex: 1 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  text-align: left;
  color: inherit;
  font-weight: 500;
}
button.treeLabel {
  justify-content: flex-start;
  border: 0;
  background: transparent;
  padding: 0;
  min-height: var(--control-sm);
}
button.treeLabel:hover {
  background: transparent;
  border-color: transparent;
  color: var(--text);
}
.description {
  min-width: 0;
  flex: 0 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--muted);
  font-size: var(--fs-sm);
}
.executionRow .description {
  color: var(--muted);
}
.rowActions {
  position: absolute;
  top: 50%;
  right: var(--space-2);
  transform: translateY(-50%);
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding-left: var(--space-4);
  opacity: 0;
  pointer-events: none;
  background: linear-gradient(
    to right,
    transparent,
    var(--surface) 30%,
    var(--surface) 100%
  );
  border-radius: var(--radius-md);
  transition: opacity 120ms ease;
}
.treeRow:hover .rowActions,
.treeRow:has(:focus-visible) .rowActions {
  opacity: 1;
  pointer-events: auto;
}
.treeRow:hover .rowActions {
  background: linear-gradient(
    to right,
    transparent,
    var(--bg-hover) 30%,
    var(--bg-hover) 100%
  );
}
.rowActions button {
  min-height: var(--control-sm);
  width: var(--control-sm);
  display: inline-grid;
  place-items: center;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--muted);
  padding: 0;
}
.rowActions button:hover {
  background: var(--surface-muted);
  border-color: transparent;
  color: var(--text);
}
.children {
  list-style: none;
  margin: 0;
  padding: 0 0 var(--space-1) var(--space-4);
}
.summaryRow { color: var(--muted); font-size: var(--fs-sm); }
.summaryRow .treeLabel { color: var(--muted); font-weight: 400; }
.mainPanel { min-width: 0; display: flex; flex-direction: column; }
.viewBody { flex: 1; min-height: 0; overflow: auto; display: flex; flex-direction: column; }
.viewTitle { display: inline-flex; align-items: baseline; gap: var(--space-2); margin-right: var(--space-3); white-space: nowrap; min-width: 0; overflow: hidden; }
.viewSubtitle { color: var(--muted); font-size: var(--fs-sm); }
.viewSubtitle.danger { color: var(--danger-text); }
.toolbarDivider { width: 1px; align-self: stretch; margin: 10px var(--space-1); background: var(--line); }
.viewMessage { margin: auto; padding: var(--space-5); display: grid; gap: var(--space-1); text-align: center; color: var(--muted); max-width: 520px; }
.viewMessage strong { color: var(--text); font-weight: 600; }
.viewMessage.error strong { color: var(--danger-text); }
.viewMessage span { overflow-wrap: anywhere; }
.fill { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.hidden { display: none; }
.visualizer { position: relative; flex: 1; min-height: 0; display: flex; }
.visualizer iframe { flex: 1; border: 0; background: #fff; }
.setupForm { margin: auto; width: min(560px, 90%); display: grid; gap: var(--space-2); }
.inlineFields { display: flex; gap: var(--space-2); }
.inlineFields input { flex: 1; }
.chips { display: flex; flex-wrap: wrap; gap: var(--space-1); align-items: center; }
.chip { display: inline-flex; align-items: center; gap: var(--space-1); min-height: 22px; padding: 0 var(--space-2); border: 1px solid var(--line); border-radius: var(--radius-pill); background: var(--surface); font-size: var(--fs-sm); color: var(--text); }
button.chip:hover { background: var(--bg-hover); }
.chip button { min-height: 0; padding: 0 2px; border: 0; background: none; color: var(--muted); }
.sourceLayout { flex: 1; min-height: 0; display: grid; grid-template-columns: 220px minmax(0, 1fr); }
.fileList { list-style: none; margin: 0; padding: var(--space-1) 0; border-right: 1px solid var(--line); overflow: auto; }
.fileList button { width: 100%; justify-content: flex-start; border: 0; border-radius: 0; min-height: var(--control-md); padding: 0 var(--space-3); background: none; }
.fileList button:hover { background: var(--bg-hover); }
.fileList button.selected { background: var(--bg-selected); }
.sourceContent { min-width: 0; overflow: auto; padding: var(--space-3); }
.viewBody > .codeBlock, .diffList { margin: var(--space-3); }
.comparisonEntry { flex: none; min-width: 64px; min-height: var(--control-base); padding: 0 var(--space-2); font-variant-numeric: tabular-nums; }
.comparisonEntry.selected { background: var(--bg-selected); border-color: var(--accent-line); }
.caseResult { min-width: 220px; text-align: right; color: var(--muted); font-size: var(--fs-sm); font-variant-numeric: tabular-nums; white-space: nowrap; }
.caseResult.danger { color: var(--danger-text); }
.treeRow { gap: 4px; padding-left: 4px; }
/* One guide per ancestor, under the middle of its twisty (VS Code's indent guides). */
.treeRow .indent { flex: none; align-self: stretch; margin-right: -4px; background-image: repeating-linear-gradient(to right, transparent 0 7.5px, var(--line-strong) 7.5px 8.5px, transparent 8.5px 16px); }
.twisty { width: 16px; height: 16px; flex: none; display: grid; place-items: center; color: var(--muted); }
.twisty svg { width: 12px; height: 12px; transition: transform 100ms; }
.twisty.open svg { transform: rotate(90deg); }
.commitBadge { flex: none; display: inline-flex; align-items: center; gap: 2px; color: var(--muted); font-family: var(--font-mono); font-size: var(--fs-xs); }
.commitBadge svg { width: 12px; height: 12px; }
.contextMenu { position: fixed; z-index: var(--z-modal); min-width: 200px; padding: var(--space-1); border: 1px solid var(--line); border-radius: var(--radius-lg); background: var(--surface); box-shadow: 0 4px 16px rgba(0, 0, 0, 0.2); display: grid; }
.contextMenu button { justify-content: flex-start; min-height: 26px; border: 0; border-radius: var(--radius-sm); background: none; padding: 0 var(--space-2); }
.contextMenu button:hover { background: var(--accent); color: var(--on-accent); }
.contextMenu hr { width: 100%; margin: var(--space-1) 0; border: 0; border-top: 1px solid var(--line); }
.panelTabsActions .chips { flex-wrap: nowrap; overflow: hidden; }
.tree:focus { outline: none; }
.tree:focus .treeRow.selected { background: var(--accent-soft); box-shadow: inset 2px 0 0 var(--accent); }
.treeRow { cursor: default; }
.treeRow.inert .treeLabel { color: var(--muted); }
.treeRow.failed .treeLabel, .treeRow.failed .description { color: var(--danger-text); }
.treeEmpty { padding: var(--space-4); color: var(--muted); }
.runningLabel { color: var(--muted); font-size: var(--fs-sm); margin-right: var(--space-1); }
.panelView {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.panelViewHidden { display: none; }
.panelTabs {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: 0 var(--space-3);
  height: var(--bar-base);
  flex: none;
  border-bottom: 1px solid var(--line);
  background: var(--surface);
  position: relative;
  z-index: var(--z-sticky);
}
.panelTabsList {
  display: inline-flex;
  gap: var(--space-1);
  align-items: center;
}
.panelTabsActions {
  display: inline-flex;
  gap: var(--space-2);
  align-items: center;
}
.panelContent {
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: auto;
  overflow-y: scroll;
  scrollbar-gutter: stable;
  padding: var(--space-3);
}
.panelContent.narrow { max-width: var(--width-panel-narrow); }
.panelHeader {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-4);
  margin: 0 0 var(--space-3);
}
.panelHeader > div { min-width: 0; }
h2, h3 { margin: 0; letter-spacing: 0; }
h2 { font-size: var(--fs-xl); line-height: var(--lh-tight); }
h3 { font-size: var(--fs-base); line-height: var(--lh-tight); }
label {
  display: grid;
  gap: var(--space-1);
  color: var(--muted);
  font-size: var(--fs-sm);
  font-weight: 600;
}
.form {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  max-width: var(--width-form);
  margin-top: var(--space-4);
}
.formIntro {
  margin: 0 0 var(--space-3);
  color: var(--muted);
  font-size: var(--fs-sm);
  max-width: var(--width-form);
}
.formIntro + .form {
  margin-top: 0;
}
.runSplit {
  position: relative;
  display: inline-flex;
  align-items: center;
}
.runSplit .iconButton.sm { min-width: 18px; width: 18px; margin-left: -4px; }
.runSplit .iconButton:first-child:not(:disabled) { color: var(--accent); }
.popover {
  position: absolute;
  top: calc(100% + var(--space-1));
  right: 0;
  z-index: var(--z-modal);
  width: 300px;
  padding: var(--space-3);
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.18);
  -webkit-app-region: no-drag;
}
.runOptionsPanel { display: grid; gap: var(--space-2); }
.runOptionsSeeds { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-2); }
.runOptionsPanel .formField > label { color: var(--muted); font-size: var(--fs-sm); font-weight: 500; }
.runOptionsPanel .checkboxControl { min-height: var(--control-md); }
.runOptionsPanel .checkboxControl label { font-weight: 400; }
.runOptionsPanel .formActions { margin-top: var(--space-1); justify-content: flex-end; }
.formField {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}
.formField > label,
.checkboxControl label {
  display: block;
  color: var(--text);
  font-size: var(--fs-base);
  font-weight: 600;
  line-height: var(--lh-tight);
}
.checkboxControl {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: var(--control-base);
}
.checkboxControl input {
  flex: 0 0 auto;
  width: auto;
  margin: 0;
}
.checkboxControl label { cursor: pointer; }
.formActions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-top: var(--space-3);
}
.checkLabel {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: start;
  gap: var(--space-2);
  min-height: var(--control-base);
  color: var(--text);
  font-weight: 500;
}
.checkLabel input { width: auto; }
.checkLabel span { display: grid; gap: var(--space-1); }
.fieldHelp, label small {
  color: var(--muted);
  font-size: var(--fs-xs);
  font-weight: 400;
  line-height: var(--lh-base);
}
.comparisonControlPanel {
  margin: 0;
  padding: 0;
  border: 0;
}
.comparisonControlRows {
  display: grid;
  gap: var(--space-2);
}
.comparisonControlPanel .formField { gap: 2px; }
.comparisonControlRow {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
  align-items: start;
}
.comparisonDataRow {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) max-content;
}
.comparisonSkipFailed {
  align-self: end;
  padding-bottom: var(--space-1);
}
.comparisonControlPanel .formField > label {
  color: var(--muted);
  font-size: var(--fs-sm);
  font-weight: 500;
}
.formField.invalid input,
.formField.invalid select,
.formField.invalid textarea {
  border-color: var(--danger-line);
  background: var(--danger-soft);
}
.formField .fieldError {
  color: var(--danger-text);
  font-size: var(--fs-xs);
  margin-top: var(--space-1);
}
.comparisonStatsSection { margin-bottom: var(--space-3); }
.comparisonStatsControls {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-2);
}
.comparisonStatsControls label {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  white-space: nowrap;
  font-size: var(--fs-sm);
  font-weight: 500;
}
.comparisonStatsControls input {
  min-width: 220px;
}
.fieldInvalid input,
.fieldInvalid select,
.fieldInvalid textarea {
  border-color: var(--danger-line);
  background: var(--danger-soft);
  outline: var(--size-focus-ring) solid var(--danger);
  outline-offset: 0;
}
.fieldError {
  color: var(--danger-text);
  font-size: var(--fs-xs);
  font-weight: 500;
  line-height: var(--lh-tight);
}
.comparisonDetails {
  color: var(--muted);
  margin-top: var(--space-2);
}
.comparisonDetails summary {
  cursor: pointer;
  user-select: none;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--muted);
  font-size: var(--fs-sm);
  list-style: none;
}
.comparisonDetails summary::-webkit-details-marker {
  display: none;
}
.comparisonDetails .chevronIcon {
  transition: transform 160ms ease;
}
.comparisonDetails[open] .chevronIcon {
  transform: rotate(180deg);
}
.comparisonDetailsBody {
  margin-top: var(--space-2);
  padding-left: var(--space-4);
  color: var(--muted);
  font-size: var(--fs-sm);
}
.comparisonDetailsBody p {
  margin: 0 0 var(--space-2);
}
.comparisonDetailsBody p:last-child {
  margin-bottom: 0;
}
.comparisonDetailsBody ul {
  margin: var(--space-1) 0 var(--space-2);
  padding-left: var(--space-4);
}
.comparisonDetailsBody code {
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--surface-muted);
  color: var(--text);
  font-family: var(--font-mono);
  font-size: 0.92em;
  padding: var(--size-hairline) var(--space-1);
}
.comparisonChart {
  position: relative;
  height: var(--height-chart);
  margin-top: var(--space-3);
}
.comparisonPopupBackdrop {
  position: fixed;
  inset: 0;
  z-index: var(--z-modal-backdrop);
  min-height: 0;
  width: 100%;
  border: 0;
  border-radius: 0;
  background: transparent;
  cursor: default;
  padding: 0;
}
.comparisonPopupBackdrop:hover {
  border-color: transparent;
  background: transparent;
}
.comparisonPopup {
  position: fixed;
  z-index: var(--z-modal);
  max-width: calc(100vw - var(--space-4));
  max-height: min(var(--height-popup), calc(100vh - var(--space-4)));
  overflow-y: auto;
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--surface);
  box-shadow: var(--shadow-popover);
  padding: var(--space-2);
}
.comparisonPopupHeader {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  margin-bottom: var(--space-2);
}
.comparisonPopupTitle {
  min-width: 0;
  color: var(--text);
  font-weight: 700;
}
.comparisonPopupClose {
  min-height: var(--control-sm);
  width: var(--control-sm);
  flex: 0 0 auto;
  border: 0;
  background: transparent;
  color: var(--muted);
  padding: 0;
}
.comparisonPopupClose:hover {
  border-color: transparent;
  background: var(--surface-muted);
  color: var(--text);
}
.comparisonPopupList {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}
.comparisonPopupItem {
  min-height: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--accent-text);
  cursor: pointer;
  font: inherit;
  padding: var(--space-1) var(--space-2);
  text-align: left;
}
.comparisonPopupItem:hover {
  border-color: transparent;
  background: var(--accent-soft);
  text-decoration: underline;
}
.comparisonSectionTitle {
  margin-bottom: var(--space-1);
  color: var(--text);
  font-size: var(--fs-sm);
  font-weight: 600;
}
.comparisonStatsTableViewport {
  max-width: 100%;
  overflow-x: auto;
}
.comparisonStatsTable {
  width: 100%;
  min-width: max-content;
  border-collapse: collapse;
}
.comparisonStatsTable th,
.comparisonStatsTable td {
  text-align: left;
  border-bottom: 1px solid var(--line-soft);
  padding: var(--space-1) var(--space-2);
  font-size: var(--fs-md);
}
.comparisonStatsTable th {
  color: var(--muted);
  font-weight: 500;
  border-bottom-color: var(--line-strong);
}
.comparisonStatsTable th:not(:first-child),
.comparisonStatsTable td:not(:first-child) {
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.comparisonStatsTable tr:last-child td { border-bottom: 0; }
.toggleGroup {
  display: inline-flex;
  align-items: stretch;
  min-inline-size: 0;
  max-width: 100%;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
  padding: 0;
}
fieldset.toggleGroup {
  margin: 0;
  padding: 0;
  min-inline-size: 0;
}
fieldset.toggleGroup > legend.srOnly {
  margin: 0;
  padding: 0;
}
.panelContent > .toggleGroup { margin: 0 0 var(--space-2); }
.toggleGroup button {
  min-height: var(--control-md);
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  border: 0;
  border-radius: 0;
  background: transparent;
  color: var(--muted);
  font-size: var(--fs-md);
  padding: 0 var(--space-3);
}
.toggleGroup button + button { border-left: 1px solid var(--line); }
.toggleGroup button:hover {
  background: var(--surface-muted);
  color: var(--text);
}
.toggleGroup button.active,
.toggleGroup button[aria-pressed="true"] {
  background: var(--surface-muted);
  color: var(--text);
  font-weight: 600;
}
.sourceFileSelect {
  width: min(var(--width-source-select), 100%);
  margin-bottom: var(--space-4);
}
.codeBlock {
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  margin-bottom: var(--space-4);
  overflow: hidden;
  background: var(--surface);
}
.codeBlockHeader {
  min-height: var(--control-lg);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
}
.codeBlockTitle {
  flex: 1;
  min-width: 0;
  margin: 0;
  overflow: hidden;
  color: var(--text);
  font-size: var(--fs-md);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.codeBlockActions {
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
}
.codeBlockSubtitle {
  overflow: hidden;
  border-bottom: 1px solid var(--line);
  background: var(--surface);
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: var(--fs-xs);
  padding: var(--space-1) var(--space-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.codeBlock pre {
  max-height: 60vh;
  margin: 0;
  padding: var(--space-3);
  overflow: auto;
  background: var(--surface);
  color: var(--text);
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
  line-height: var(--lh-base);
  white-space: pre;
}
.codeBlock pre.flow {
  max-height: none;
  overflow: visible;
}
.codeBlock pre.wrap {
  white-space: pre-wrap;
  word-break: break-word;
  overflow-wrap: anywhere;
}
.diffLine {
  display: block;
  min-height: var(--line-box-base);
  margin: 0 calc(var(--space-3) * -1);
  padding: 0 var(--space-3);
}
.codeBlock pre .diff-add {
  display: block;
  background: var(--success-soft);
  color: var(--success);
}
.codeBlock pre .diff-remove {
  display: block;
  background: var(--danger-soft);
  color: var(--danger);
}
.codeBlock pre .diff-hunk {
  display: block;
  color: var(--muted);
  font-weight: 600;
}
.diffList {
  display: grid;
  gap: var(--space-2);
}
.diffFile {
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
}
.diffFileHeader {
  position: sticky;
  top: 0;
  z-index: var(--z-sticky);
  min-height: var(--control-lg);
  display: flex;
  align-items: center;
  justify-content: flex-start;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--line);
  border-radius: var(--radius-lg) var(--radius-lg) 0 0;
  background: var(--surface-muted);
  color: var(--text);
  font-weight: 650;
  overflow-wrap: anywhere;
}
.diffFileName {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.diffFile .codeBlock {
  margin: 0;
  border: 0;
  border-radius: 0;
}
.diffStats {
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  color: var(--muted);
  font-size: var(--fs-sm);
}
.diffAdded {
  color: var(--success);
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}
.diffRemoved {
  color: var(--danger);
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}
.empty {
  min-height: var(--height-empty);
  display: grid;
  place-items: center;
  padding: var(--space-5);
  color: var(--muted);
  text-align: center;
}
.empty > * + * { margin-top: var(--space-2); }
.emptyIcon { color: var(--soft); }
.emptyIcon .treeIcon {
  width: var(--size-icon-lg);
  height: var(--size-icon-lg);
  flex-basis: var(--size-icon-lg);
}
.emptyText { font-size: var(--fs-base); color: var(--muted); font-weight: 600; }
.emptyHint {
  font-size: var(--fs-sm);
  color: var(--soft);
  max-width: 38ch;
  line-height: var(--lh-base);
  font-weight: 400;
}
.visualizerPanel {
  position: relative;
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}
.visualizerPending {
  position: absolute;
  top: calc(var(--control-lg) + var(--space-2));
  right: var(--space-2);
  z-index: 1;
  border: 1px solid var(--accent-line);
  border-radius: var(--radius-sm);
  background: var(--surface-translucent);
  color: var(--accent-text);
  padding: var(--space-1) var(--space-2);
  font-size: var(--fs-xs);
}
.visualizerToolbar {
  min-height: var(--control-lg);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  font-size: var(--fs-sm);
  color: var(--muted);
}
.visualizerMeta {
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
}
.visualizerMeta span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.visualizerToolbar .visualizerTitle {
  color: var(--text);
  font-weight: 600;
}
.visualizerActions {
  display: inline-flex;
  flex: 0 0 auto;
  gap: var(--space-1);
}
.visualizer {
  flex: 1;
  min-height: 0;
  width: 100%;
  border: 0;
  background: var(--surface);
}
.visualizerUrlDescription {
  margin: 0 0 var(--space-3);
  color: var(--muted);
}
.visualizerUrlError {
  margin-top: var(--space-1);
}
.modalLayer {
  position: fixed;
  inset: 0;
  z-index: var(--z-modal);
  display: grid;
  place-items: center;
  padding: var(--space-4);
}
.modalBackdrop {
  position: absolute;
  inset: 0;
  min-height: 0;
  width: 100%;
  height: 100%;
  display: block;
  border: 0;
  border-radius: 0;
  padding: 0;
  background: var(--overlay-bg);
  animation: modalBackdropEnter 120ms ease-out;
}
.modalBackdrop:hover {
  border-color: transparent;
  background: var(--overlay-bg);
}
.modalDialog {
  position: relative;
  z-index: 1;
  width: min(var(--width-modal), 100%);
  max-height: calc(100vh - (var(--space-5) * 2));
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  animation: modalEnter 160ms cubic-bezier(.2, .7, .3, 1);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
}
.modalHeader {
  min-height: var(--control-lg);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--line);
}
.modalHeader h3 {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.modalClose {
  min-height: var(--control-md);
  width: var(--control-md);
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--muted);
}
.modalClose:hover {
  background: var(--surface-muted);
  border-color: transparent;
  color: var(--text);
}
.modalBody {
  overflow: auto;
  padding: var(--space-3);
}
.modalBody label {
  color: var(--text);
}
.modalFooter {
  display: flex;
  justify-content: flex-end;
  gap: var(--space-2);
  padding: var(--space-3);
  border-top: 1px solid var(--line);
  background: var(--surface-muted);
}
@keyframes modalBackdropEnter {
  from { opacity: 0; }
  to { opacity: 1; }
}
@keyframes modalEnter {
  from { opacity: 0; transform: translateY(8px) scale(0.98); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}
@media (max-width: 51.25rem) {
  .commandBar { align-items: stretch; flex-direction: column; }
  .commandBarCenter { display: none; }
  .topBarActions { justify-content: space-between; }
  .brand span { max-width: 100%; }
  .welcome { padding: var(--space-4) var(--space-2); }
  .welcomeCard { padding: var(--space-4); }
  .welcomeActions .button { width: 100%; }
  .toastContainer { right: var(--space-2); bottom: var(--space-2); width: calc(100vw - (var(--space-2) * 2)); }
  .initializationShell { padding: var(--space-2); }
  .workbench {
    grid-template-columns: 1fr;
    grid-template-rows: minmax(0, 48vh) minmax(0, 1fr);
    padding: var(--space-2);
  }
  .sideBar { max-height: none; }
  .panelHeader { align-items: flex-start; flex-direction: column; }
  .diffFile summary { align-items: flex-start; }
}
@media (max-width: 45rem) {
  .comparisonControlRow,
  .comparisonDataRow {
    grid-template-columns: 1fr;
  }
  .comparisonSkipFailed {
    align-self: start;
    padding-bottom: 0;
  }
}
`;
