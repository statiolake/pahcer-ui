const esbuild = require('esbuild');

// The renderer is embedded into the Go binary; see internal/server/server.go.
esbuild
  .build({
    entryPoints: ['packages/standalone/src/renderer/index.tsx'],
    bundle: true,
    minify: true,
    format: 'iife',
    platform: 'browser',
    target: 'es2020',
    jsx: 'automatic',
    jsxImportSource: 'react',
    outfile: 'internal/server/assets/app.js',
    define: { 'process.env.NODE_ENV': '"production"' },
    logLevel: 'info',
  })
  .catch(() => process.exit(1));
