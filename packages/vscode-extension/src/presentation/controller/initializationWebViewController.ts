import * as vscode from 'vscode';
import type { InitializeOptions, PahcerCore } from '../../core/pahcerCore';
import type { VSCodeUIContext } from '../vscodeUIContext';

/**
 * pahcer init を実行するための初期化WebView
 */
export class InitializationWebViewController implements vscode.WebviewViewProvider {
  constructor(
    private readonly context: vscode.ExtensionContext,
    private readonly vscodeUIContext: VSCodeUIContext,
    private readonly core: PahcerCore,
  ) {}

  async resolveWebviewView(
    webviewView: vscode.WebviewView,
    _context: vscode.WebviewViewResolveContext,
    _token: vscode.CancellationToken,
  ): Promise<void> {
    webviewView.webview.options = {
      enableScripts: true,
      localResourceRoots: [this.context.extensionUri],
    };

    webviewView.webview.html = await this.getHtmlContent(webviewView.webview);

    webviewView.webview.onDidReceiveMessage(async (message) => {
      switch (message.command) {
        case 'initialize':
          await this.handleInitialize(message.options);
          break;
      }
    });
  }

  private async handleInitialize(options: InitializeOptions): Promise<void> {
    try {
      if (options.testerUrl) {
        vscode.window.showInformationMessage('ローカルテスターをダウンロード中...');
      }

      await this.core.initialize(options);

      await this.vscodeUIContext.setShowInitialization(false);

      if (options.testerUrl) {
        void vscode.window.showInformationMessage('ローカルテスターのダウンロードが完了しました。');
      }

      await vscode.commands.executeCommand('pahcer-ui.refresh');
    } catch (error) {
      const errorMessage = error instanceof Error ? error.message : String(error);
      vscode.window.showErrorMessage(`初期化に失敗しました: ${errorMessage}`);
    }
  }

  private async getHtmlContent(webview: vscode.Webview): Promise<string> {
    const scriptUri = webview.asWebviewUri(
      vscode.Uri.joinPath(this.context.extensionUri, 'dist', 'initialization.js'),
    );

    const defaultProjectName = await this.core.defaultProjectName();

    return `<!DOCTYPE html>
<html lang="ja">
<head>
	<meta charset="UTF-8">
	<meta name="viewport" content="width=device-width, initial-scale=1.0">
	<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src ${webview.cspSource}; style-src ${webview.cspSource} 'unsafe-inline';">
	<title>Pahcer 初期化</title>
</head>
<body>
	<div id="root" data-default-project-name="${defaultProjectName}"></div>
	<script src="${scriptUri}"></script>
</body>
</html>`;
  }
}
