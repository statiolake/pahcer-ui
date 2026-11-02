// Packages the standalone app (dist/standalone) as "Pahcer UI.app" under dist/app.
const fs = require('node:fs');
const path = require('node:path');
const { packager } = require('@electron/packager');
const { execFileSync } = require('node:child_process');

const root = path.resolve(__dirname, '..');
const staging = path.join(root, 'dist', 'app-staging');
const version = require(path.join(root, 'package.json')).version;

async function main() {
  execFileSync('node', ['esbuild.standalone.js', '--production'], { cwd: root, stdio: 'inherit' });

  fs.rmSync(staging, { recursive: true, force: true });
  fs.cpSync(path.join(root, 'dist', 'standalone'), staging, { recursive: true });
  fs.writeFileSync(
    path.join(staging, 'package.json'),
    JSON.stringify({ name: 'pahcer-ui', productName: 'Pahcer UI', version, main: 'main.js' }),
  );

  const [out] = await packager({
    dir: staging,
    out: path.join(root, 'dist', 'app'),
    name: 'Pahcer UI',
    platform: process.platform,
    arch: process.arch,
    overwrite: true,
    prune: false,
    appVersion: version,
  });
  fs.rmSync(staging, { recursive: true, force: true });
  console.log(`Packaged: ${out}`);
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
