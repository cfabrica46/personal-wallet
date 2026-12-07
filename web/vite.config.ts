import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': {
        target: process.env.WALLET_API_TARGET || 'http://127.0.0.1:8787',
        changeOrigin: true,
        // Preserve the browser Origin: the backend validates its exact allowlist.
      },
    },
  },
})
