// Builds the Go core for the VS Code extension: dist/core.wasm and Go's loader.
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

fs.mkdirSync('dist', { recursive: true });
execFileSync(
  'go',
  ['build', '-trimpath', '-ldflags=-s -w', '-o', 'dist/core.wasm', './cmd/corewasm'],
  {
    env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' },
    stdio: 'inherit',
  },
);
const goroot = execFileSync('go', ['env', 'GOROOT']).toString().trim();
fs.copyFileSync(path.join(goroot, 'lib', 'wasm', 'wasm_exec.js'), 'dist/wasm_exec.js');
