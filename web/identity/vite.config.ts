import path from "path"
import tailwindcss from "@tailwindcss/vite"
import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    /** Tailwind/Shadcn */
    tailwindcss(),
  ],
  /** Tailwind/shadcn */
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  /** Production build configuration */
  build: {
    // Do not ship source maps to production — they expose original source.
    sourcemap: false,
    rollupOptions: {
      output: {
        // Split large third-party dependencies into a dedicated vendor chunk
        // so the app shell and lazily-loaded route chunks stay small.
        manualChunks: {
          'react-vendor': ['react', 'react-dom', 'react-router-dom'],
          // The message layer (UIX-018, UIX-117): cached apart from app code.
          'i18n-vendor': ['i18next', 'react-i18next', 'i18next-icu', 'intl-messageformat'],
          // The English catalog: one cacheable chunk, apart from app code.
          'i18n-catalog': ['./src/i18n/locales/en/index.ts'],
        },
      },
    },
  },
  /** Development server configuration */
  server: {
    port: 5174,
    strictPort: false,
    allowedHosts: ['.auth.maintainerd.local'],
    watch: {
      ignored: ['**/coverage/**'],
    },
    proxy: {
      // Proxy API requests to the public API via nginx during development.
      // nginx routes public-api.auth.maintainerd.local → auth:8081 (public surface).
      '/api': {
        target: 'https://public-api.auth.maintainerd.local',
        changeOrigin: true,
        secure: false,
        configure: (proxy) => {
          proxy.on('error', (err) => {
            console.log('Proxy error:', err);
          });
          proxy.on('proxyReq', (_proxyReq, req) => {
            console.log('Sending Request to the Target:', req.method, req.url);
          });
          proxy.on('proxyRes', (proxyRes, req) => {
            console.log('Received Response from the Target:', proxyRes.statusCode, req.url);
          });
        },
      }
    }
  },
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    testTimeout: 15000,
    coverage: {
      provider: 'v8',
      reporter: ['text', 'text-summary', 'lcov'],
      include: [
        'src/components/**',
        'src/pages/**',
        'src/hooks/**',
        'src/services/**',
        'src/utils/**',
        'src/lib/**',
        'src/app/**',
      ],
      exclude: [
        '**/*.test.{ts,tsx}',
        '**/*.d.ts',
        'src/test/**',
        'src/components/ui/**',
      ],
      // The floor CI enforces through `npm run test:cov` (TST-022 case 12): the
      // numbers measured on 2026-12-06, rounded down, with 90 on the OAuth flow
      // and the HTTP client. Raise them as coverage grows; never lower them.
      thresholds: {
        statements: 70,
        branches: 78,
        functions: 61,
        lines: 70,
        'src/utils/oauth*.ts': { statements: 90, branches: 90, functions: 90, lines: 90 },
        'src/services/api/client.ts': { statements: 90, branches: 90, functions: 90, lines: 90 },
      },
    },
  },
})
