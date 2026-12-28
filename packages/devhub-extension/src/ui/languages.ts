const LANGUAGES: Record<string, string> = {
  rs: 'rust',
  cpp: 'cpp',
  cc: 'cpp',
  hpp: 'cpp',
  h: 'cpp',
  c: 'c',
  py: 'python',
  go: 'go',
  java: 'java',
  kt: 'kotlin',
  rb: 'ruby',
  ts: 'typescript',
  js: 'javascript',
  toml: 'ini',
  sh: 'shell',
};

/** エディターの言語の ID。知らない拡張子なら、色を付けない。 */
export function languageOf(file: string): string | undefined {
  return LANGUAGES[file.slice(file.lastIndexOf('.') + 1).toLowerCase()];
}
