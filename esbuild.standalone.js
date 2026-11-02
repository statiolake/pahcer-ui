const esbuild = require('esbuild');

const production = process.argv.includes('--production');

async function main() {
  const common = {
    bundle: true,
    minify: production,
    sourcemap: !production,
    sourcesContent: false,
    logLevel: 'info',
  };
  await Promise.all([
    esbuild.build({
      ...common,
      entryPoints: ['packages/standalone/src/main/main.ts'],
      format: 'cjs',
      platform: 'node',
      target: 'node22',
      outfile: 'dist/standalone/main.js',
      external: ['electron'],
    }),
    esbuild.build({
      ...common,
      entryPoints: ['packages/standalone/src/renderer/index.tsx'],
      format: 'iife',
      platform: 'browser',
      target: 'es2020',
      jsx: 'automatic',
      jsxImportSource: 'react',
      outfile: 'dist/standalone/public/app.js',
      define: {
        'process.env.NODE_ENV': production ? '"production"' : '"development"',
      },
    }),
  ]);
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
