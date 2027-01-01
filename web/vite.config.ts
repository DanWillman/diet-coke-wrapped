import { defineConfig, type Plugin } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { createHash } from 'node:crypto';
import { readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs';
import { join, relative } from 'node:path';

// Emits sw.js with the list of files to precache and a version that changes
// whenever any of them does, so a new build means a new service worker.
function serviceWorker(): Plugin {
  return {
    name: 'dcw-service-worker',
    apply: 'build',
    generateBundle(_opts, bundle) {
      const files = new Map<string, string | Uint8Array>();
      for (const [name, out] of Object.entries(bundle)) {
        if (name.endsWith('.map')) continue;
        files.set(name, out.type === 'chunk' ? out.code : out.source);
      }
      const pub = 'public';
      const walk = (dir: string) => {
        for (const f of readdirSync(dir)) {
          const p = join(dir, f);
          if (statSync(p).isDirectory()) walk(p);
          else files.set(relative(pub, p).split('\\').join('/'), readFileSync(p));
        }
      };
      walk(pub);
      const hash = createHash('sha256');
      for (const name of [...files.keys()].sort()) hash.update(name).update(files.get(name)!);
      const version = hash.digest('hex').slice(0, 12);
      const urls = ['/', ...[...files.keys()].filter((n) => n !== 'index.html').sort().map((n) => '/' + n)];
      const template = readFileSync('src/sw-template.js', 'utf8');
      this.emitFile({
        type: 'asset',
        fileName: 'sw.js',
        source: template.replaceAll('__VERSION__', version).replaceAll('__PRECACHE__', JSON.stringify(urls)),
      });
    },
    closeBundle() {
      // web/embed.go embeds dist; keep the committed placeholder so a fresh
      // clone builds even before the first `npm run build`.
      writeFileSync('dist/.gitkeep', '');
    },
  };
}

export default defineConfig({
  plugins: [svelte(), serviceWorker()],
  build: { outDir: 'dist', emptyOutDir: true, assetsInlineLimit: 0 },
  server: { proxy: { '/api': 'http://localhost:8080', '/reauth': 'http://localhost:8080' } },
  test: { environment: 'node' },
} as any);
