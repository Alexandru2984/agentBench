import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

// The translation test reads the error messages in the Go sources.
export default defineConfig({ plugins: [react()], server: { fs: { allow: ['..'] } }, test: { environment: 'jsdom', setupFiles: './src/test/setup.ts', css: true, exclude: ['**/node_modules/**', '**/dist/**', 'e2e/**'] } })
