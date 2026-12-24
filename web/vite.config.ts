import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// el build queda dentro del modulo de Go, que lo embebe en el binario con go:embed
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../core/internal/web/dist/app',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      // en desarrollo la API la sirve "msm serve" en el 8080. el panel rechaza
      // las requests con Origin de otro sitio, y el de Vite es otro puerto
      '/api': {
        target: 'http://127.0.0.1:8080',
        configure: (proxy) => {
          proxy.on('proxyReq', (request) => request.removeHeader('origin'))
        },
      },
      // las paginas de las integraciones, como el mapa de BlueMap
      '/embed': 'http://127.0.0.1:8080',
    },
  },
})
