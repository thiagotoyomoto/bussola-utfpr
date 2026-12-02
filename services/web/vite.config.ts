import path from "path"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      // `process.cwd()` em vez de `__dirname`: o config é ESM
      // (`"type": "module"`), onde `__dirname` não existe.
      "@": path.resolve(process.cwd(), "./src"),
    },
  },
  server: {
    proxy: {
      // Mesma origem da prod (/api -> api): permite rodar o front dev com
      // API_BASE_URL=/api e sem CORS. O rewrite remove o prefixo porque a
      // API escuta em /search, /registry (o Traefik faz o strip na prod).
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
      '/auth': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/search': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/registry': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
})
