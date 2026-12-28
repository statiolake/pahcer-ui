import type { PageNode } from '@devhub/api';

export interface InitForm {
  /** 開いているフォルダからの相対パス。 */
  folder: string;
  /** 空なら、フォルダの名前から決める。 */
  problemName: string;
  objective: 'max' | 'min';
  language: string;
  interactive: 'detect' | 'no' | 'yes';
  testerUrl: string;
  error: string;
}

export function emptyInitForm(folder: string): InitForm {
  return {
    folder,
    problemName: '',
    objective: 'max',
    language: 'rust',
    interactive: 'detect',
    testerUrl: '',
    error: '',
  };
}

export function withField(form: InitForm, id: string, value: string | number | boolean): InitForm {
  return { ...form, error: '', [id]: typeof value === 'string' ? value.trim() : value };
}

/** フォームの内容を initialize の要求にする。問題名が空なら、フォルダの名前になる。 */
export function initRequest(form: InitForm) {
  return {
    problemName: form.problemName,
    objective: form.objective,
    language: form.language,
    testerUrl: form.testerUrl,
    isInteractive: form.interactive === 'yes',
    useDetectedInteractive: form.interactive === 'detect',
  };
}

export function initRegions(form: InitForm, cancellable: boolean): PageNode[] {
  const ready = form.folder !== '';
  return [
    {
      type: 'markdown',
      id: 'initIntro',
      text: '### コンテストを始める\n\npahcer の設定ファイルを作り、公式のテスターをダウンロードします。',
    },
    ...(form.error === ''
      ? []
      : [{ type: 'text', id: 'initError', tone: 'error', text: form.error } as const]),
    {
      type: 'form',
      id: 'init',
      change: 'initField',
      fields: [
        {
          kind: 'text',
          id: 'folder',
          label: 'フォルダ (. は開いているフォルダ)',
          value: form.folder,
          placeholder: 'ahc001',
        },
        {
          kind: 'text',
          id: 'problemName',
          label: '問題名 (空ならフォルダの名前)',
          value: form.problemName,
          placeholder: 'ahc001',
        },
        {
          kind: 'text',
          id: 'testerUrl',
          label: 'ローカル版テスターの ZIP の URL (なくてもよい)',
          value: form.testerUrl,
          placeholder: 'https://img.atcoder.jp/ahc001/….zip',
        },
        {
          kind: 'select',
          id: 'objective',
          label: 'スコア',
          value: form.objective,
          options: [
            { value: 'max', label: '大きいほど良い' },
            { value: 'min', label: '小さいほど良い' },
          ],
        },
        {
          kind: 'select',
          id: 'language',
          label: '言語',
          value: form.language,
          options: [
            { value: 'rust', label: 'Rust' },
            { value: 'cpp', label: 'C++' },
            { value: 'python', label: 'Python' },
            { value: 'go', label: 'Go' },
          ],
        },
        {
          kind: 'select',
          id: 'interactive',
          label: 'インタラクティブ問題',
          value: form.interactive,
          options: [
            { value: 'detect', label: 'テスターから判断' },
            { value: 'no', label: 'いいえ' },
            { value: 'yes', label: 'はい' },
          ],
        },
        {
          kind: 'button',
          action: 'initSubmit',
          label: '初期化',
          ...(ready ? {} : { disabled: 'フォルダを入力してください' }),
        },
        ...(cancellable
          ? [{ kind: 'button', action: 'initCancel', label: 'キャンセル' } as const]
          : []),
      ],
    },
  ];
}
