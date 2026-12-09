import path from 'node:path'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

const backend = 'http://127.0.0.1:18090'

// v1.5.0: VITE_DEMO=1 builds the static GitHub Pages demo (no server; see src/lib/demo.ts). The flag is a
// literal at build time, so a normal build drops the demo code and its data entirely.
const demo = process.env.VITE_DEMO === '1'

export default defineConfig({
  base: demo ? './' : '/static/',
  define: { __PICHAT_DEMO__: JSON.stringify(demo) },
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': path.resolve(import.meta.dirname, './src') },
  },
  build: {
    outDir: demo ? '../dist-demo' : '../web/dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 800,
  },
  server: {
    proxy: {
      '/api': { target: backend, changeOrigin: false },
      '/skill.md': backend,
      '/pichat-listen.mjs': backend,
    },
  },
})
