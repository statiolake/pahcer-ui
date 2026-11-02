import * as path from 'node:path';
import { app, BrowserWindow, dialog, Menu, nativeTheme, shell } from 'electron';
import { startWorkspaceServer, type WorkspaceServer } from './server';
import { resolveWorkspaceRoot } from './workspaceRoot';

interface WorkspaceWindow {
  window: BrowserWindow;
  server: WorkspaceServer;
}

/** One window per workspace root; opening the same workspace again brings it forward. */
const workspaceWindows = new Map<string, WorkspaceWindow>();
/** Workspaces whose window is still starting, so concurrent requests do not open two. */
const opening = new Map<string, Promise<void>>();

const PUBLIC_DIR = path.join(__dirname, 'public');

function directoriesFromArgv(argv: string[], cwd: string): string[] {
  // Dev: [electron, main.js, ...args]; packaged: [executable, ...args].
  const args = argv.slice(process.defaultApp ? 2 : 1).filter((arg) => !arg.startsWith('-'));
  return args.length > 0 ? args.map((arg) => path.resolve(cwd, arg)) : [];
}

async function openWorkspace(directory: string): Promise<void> {
  const root = resolveWorkspaceRoot(directory);
  const pending = opening.get(root);
  if (pending) {
    return pending;
  }
  const task = openWorkspaceWindow(root).finally(() => opening.delete(root));
  opening.set(root, task);
  return task;
}

async function openWorkspaceWindow(root: string): Promise<void> {
  const existing = workspaceWindows.get(root);
  if (existing) {
    if (existing.window.isMinimized()) {
      existing.window.restore();
    }
    existing.window.focus();
    return;
  }

  const server = await startWorkspaceServer(root, { publicDir: PUBLIC_DIR });
  const origin = new URL(server.url).origin;
  const window = new BrowserWindow({
    width: 1280,
    height: 860,
    title: `${path.basename(root)} — Pahcer UI`,
    // The UI draws its own title bar; only the traffic lights stay native.
    titleBarStyle: 'hiddenInset',
    trafficLightPosition: { x: 16, y: 13 },
    backgroundColor: nativeTheme.shouldUseDarkColors ? '#17181b' : '#ffffff',
    webPreferences: { contextIsolation: true, sandbox: true, nodeIntegration: false },
  });
  workspaceWindows.set(root, { window, server });

  window.webContents.setWindowOpenHandler(({ url }) => {
    openExternal(url);
    return { action: 'deny' };
  });
  window.webContents.on('will-navigate', (event, url) => {
    if (new URL(url).origin !== origin) {
      event.preventDefault();
      openExternal(url);
    }
  });
  window.on('closed', () => {
    workspaceWindows.delete(root);
    void server.close();
  });

  await window.loadURL(server.url);
}

function openExternal(url: string): void {
  const { protocol } = new URL(url);
  if (protocol === 'http:' || protocol === 'https:') {
    void shell.openExternal(url);
  }
}

async function chooseAndOpenWorkspace(): Promise<void> {
  const result = await dialog.showOpenDialog({
    title: 'Pahcer のワークスペースを開く',
    properties: ['openDirectory'],
  });
  for (const directory of result.filePaths) {
    await openWorkspace(directory);
  }
}

function installMenu(): void {
  const openItem = {
    label: 'フォルダを開く…',
    accelerator: 'CmdOrCtrl+O',
    click: () => void chooseAndOpenWorkspace(),
  };
  Menu.setApplicationMenu(
    Menu.buildFromTemplate([
      { role: 'appMenu' },
      { label: 'ファイル', submenu: [openItem, { role: 'close' }] },
      { role: 'editMenu' },
      {
        label: '表示',
        // No reload item: ⌘R runs pahcer in the UI.
        submenu: [
          { role: 'toggleDevTools' },
          { type: 'separator' },
          { role: 'resetZoom' },
          { role: 'zoomIn' },
          { role: 'zoomOut' },
          { type: 'separator' },
          { role: 'togglefullscreen' },
        ],
      },
      { role: 'windowMenu' },
    ]),
  );
}

async function openRequested(argv: string[], cwd: string): Promise<void> {
  const directories = directoriesFromArgv(argv, cwd);
  if (directories.length === 0) {
    await chooseAndOpenWorkspace();
    return;
  }
  for (const directory of directories) {
    await openWorkspace(directory);
  }
}

// Failures must reach the user instead of leaving a silent, windowless app.
process.on('uncaughtException', (error) => {
  dialog.showErrorBox(
    'Pahcer UI',
    error instanceof Error ? (error.stack ?? error.message) : String(error),
  );
  app.exit(1);
});
process.on('unhandledRejection', (reason) => {
  throw reason;
});

if (!app.requestSingleInstanceLock()) {
  // Another instance owns the app; it receives our argv via `second-instance`.
  app.quit();
} else {
  app.on('second-instance', (_event, argv, workingDirectory) => {
    void openRequested(argv, workingDirectory);
  });
  app.on('window-all-closed', () => {
    // Stay resident like other macOS apps; ⌘Q quits.
    if (process.platform !== 'darwin') {
      app.quit();
    }
  });
  app.on('activate', () => {
    if (BrowserWindow.getAllWindows().length === 0) {
      void chooseAndOpenWorkspace();
    }
  });
  void app.whenReady().then(() => {
    installMenu();
    return openRequested(process.argv, process.cwd());
  });
}
