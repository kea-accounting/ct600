import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import react, { reactCompilerPreset } from '@vitejs/plugin-react'
import babel from '@rolldown/plugin-babel'
import tailwindcss from '@tailwindcss/vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    babel({ presets: [reactCompilerPreset()] }),
    tailwindcss(),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    // The API reference route imports docs/swagger.json from outside the
    // frontend root; allow the dev server to serve it.
    fs: { allow: ['..'] },
    proxy: {
      // Versioned JSON API and browser auth flows hit the Go server;
      // everything else is the SPA.
      '/api': 'http://localhost:8080',
      '/auth': 'http://localhost:8080',
    },
  },
})
