import { writeFileSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite-plus'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import { server as es } from './src/es.js'
import { server as ptBR } from './src/pt-BR.js'

// The BrickGate console.
// - vp build → ../web/dist (embedded in the Go binary through go:embed)
// - vp dev   → proxies /api to the Go server (`brickgate server`, 127.0.0.1:4444)
export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    // the server writes mails with the same translations
    {
      name: 'messages',
      generateBundle() {
        this.emitFile({ type: 'asset', fileName: 'messages.pt-BR.json', source: JSON.stringify(ptBR) })
        this.emitFile({ type: 'asset', fileName: 'messages.es.json', source: JSON.stringify(es) })
      },
    },
    // go:embed needs at least one file in web/dist even without a build: recreate the versioned placeholder
    { name: 'gitkeep', closeBundle: () => writeFileSync(fileURLToPath(new URL('../web/dist/.gitkeep', import.meta.url)), '') },
  ],
  build: { outDir: '../web/dist', emptyOutDir: true },
  server: { port: 5173, proxy: { '/api': { target: 'https://127.0.0.1:4444', secure: false } } },
  test: { environment: 'node', include: ['src/**/*.test.js'] },
  // a name without its import leaves the whole console blank, and nothing else would tell
  lint: {
    env: { browser: true, node: true, es2024: true },
    globals: Object.fromEntries(['defineProps', 'defineEmits', 'defineExpose', 'defineModel'].map((n) => [n, 'readonly'])),
    rules: { 'no-undef': 'error' },
  },
  fmt: { singleQuote: true, semi: false, printWidth: 140 },
})
