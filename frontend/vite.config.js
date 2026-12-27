import { writeFileSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite-plus'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

// The go-astaro console.
// - vp build → ../web/dist (embedded in the Go binary through go:embed)
// - vp dev   → proxies /api to the Go server (`go-astaro server`, 127.0.0.1:4444)
export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    // go:embed needs at least one file in web/dist even without a build: recreate the versioned placeholder
    { name: 'gitkeep', closeBundle: () => writeFileSync(fileURLToPath(new URL('../web/dist/.gitkeep', import.meta.url)), '') },
  ],
  build: { outDir: '../web/dist', emptyOutDir: true },
  server: { port: 5173, proxy: { '/api': { target: 'https://127.0.0.1:4444', secure: false } } },
  test: { environment: 'node', include: ['src/**/*.test.js'] },
  fmt: { singleQuote: true, semi: false, printWidth: 140 },
})
