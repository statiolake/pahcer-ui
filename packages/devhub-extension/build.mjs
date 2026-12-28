// DevHub の拡張機能を作る。`--pack` を付けると、リリースに載せる
// devhub-extension.tgz まで作る。
import { execFileSync } from 'node:child_process';
import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  utimesSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, '../..');
const pack = process.argv.includes('--pack');
const TARGETS = ['darwin-amd64', 'darwin-arm64', 'linux-amd64', 'linux-arm64'];

const common = {
  bundle: true,
  minify: true,
  logLevel: 'warning',
  absWorkingDir: root,
  tsconfig: join(here, 'tsconfig.json'),
};
await Promise.all([
  build({
    ...common,
    entryPoints: [join(here, 'src/toolchain/index.ts')],
    outfile: join(here, 'dist/toolchain.js'),
    platform: 'node',
    format: 'cjs',
    target: 'node22',
    external: ['@devhub/api'],
  }),
  build({
    ...common,
    entryPoints: [join(here, 'src/ui/index.ts')],
    outfile: join(here, 'dist/ui.js'),
    platform: 'neutral',
    format: 'cjs',
    target: 'es2022',
    external: ['@devhub/api'],
  }),
  build({
    ...common,
    entryPoints: [join(here, 'src/page/main.tsx')],
    outfile: join(here, 'dist/page/page.js'),
    platform: 'browser',
    format: 'esm',
    target: 'es2022',
    jsx: 'automatic',
    define: { 'process.env.NODE_ENV': '"production"' },
    // 部品は DevHub が枠の中で配る。
    external: ['/.devhub/*'],
  }),
]);

for (const target of TARGETS) {
  const [os, arch] = target.split('-');
  execFileSync(
    'go',
    [
      'build',
      '-trimpath',
      '-ldflags=-s -w',
      '-o',
      join(here, 'bin', target, 'pahcer-core'),
      './cmd/pahcer-core',
    ],
    {
      cwd: root,
      stdio: 'inherit',
      env: { ...process.env, GOOS: os, GOARCH: arch, CGO_ENABLED: '0' },
    },
  );
}

if (pack) {
  const stage = mkdtempSync(join(tmpdir(), 'pahcer-devhub-'));
  try {
    const put = (from, to) => {
      mkdirSync(dirname(join(stage, to)), { recursive: true });
      cpSync(join(here, from), join(stage, to), { recursive: true });
    };
    // 版は package.json の 1 か所にだけ書く。
    const read = (file) => JSON.parse(readFileSync(file, 'utf8'));
    const { name, title, ...rest } = read(join(here, 'manifest.json'));
    const { version } = read(join(root, 'package.json'));
    writeFileSync(
      join(stage, 'manifest.json'),
      `${JSON.stringify({ name, title, version, ...rest }, null, 2)}\n`,
    );
    put('dist/toolchain.js', 'dist/toolchain.js');
    put('dist/ui.js', 'dist/ui.js');
    put('page', 'page');
    put('dist/page/page.js', 'page/page.js');
    put('bin', 'bin');
    // 中身が同じなら同じファイルになるように、順番と持ち主と時刻をそろえる。
    const entries = readdirSync(stage, { recursive: true }).sort();
    for (const entry of entries) {
      utimesSync(join(stage, entry), 0, 0);
    }
    const isGNU = execFileSync('tar', ['--version'], { encoding: 'utf8' }).includes('GNU');
    const tar = join(root, 'devhub-extension.tar');
    execFileSync(
      'tar',
      [
        ...(isGNU
          ? ['--format=ustar', '--owner=0', '--group=0', '--numeric-owner']
          : ['--format=ustar', '--uid=0', '--gid=0', '--uname=', '--gname=']),
        '--no-recursion',
        '-cf',
        tar,
        ...entries,
      ],
      // macOS の tar は、拡張属性があると ._ で始まるファイルを混ぜる。
      { cwd: stage, env: { ...process.env, COPYFILE_DISABLE: '1' } },
    );
    writeFileSync(join(root, 'devhub-extension.tgz'), gzipSync(readFileSync(tar), { level: 9 }));
    rmSync(tar);
    console.log(join(root, 'devhub-extension.tgz'));
  } finally {
    rmSync(stage, { recursive: true, force: true });
  }
}
