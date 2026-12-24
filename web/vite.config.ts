import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: { host: '127.0.0.1', port: 18121, proxy: { '/api': 'http://127.0.0.1:18120', '/healthz': 'http://127.0.0.1:18120' } },
  // The preview server is for static checks and must not reach a running instance.
  preview: { proxy: {} },
  build: { target: 'es2022', sourcemap: false, chunkSizeWarningLimit: 1100, rollupOptions: { output: { manualChunks: { echarts: ['echarts'], react: ['react', 'react-dom', 'react-router-dom'] } } } },
})
