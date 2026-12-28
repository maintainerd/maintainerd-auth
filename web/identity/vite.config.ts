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
    alias: [
      { find: /^@(?=\/)/, replacement: path.resolve(__dirname, "./src") },
      // The main entry writes its own stylesheet into the page at run time, after
      // ours, so messages kept the library's font and colors (UIX-366). main.tsx
      // imports that stylesheet in the right order.
      { find: /^react-toastify$/, replacement: "react-toastify/unstyled" },
    ],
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
      // nginx routes identity-api.auth.maintainerd.local → auth:8081 (public surface).
      '/api': {
        target: 'https://identity-api.auth.maintainerd.local',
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
    // The shared jsdom setup, then this app's message layer (ARC-017).
    setupFiles: ['@maintainerd/auth-platform/test/setup', './src/i18n/index.ts'],
    css: false,
    testTimeout: 15000,
    coverage: {
      provider: 'v8',
      reporter: ['text', 'text-summary', 'lcov'],
      // A file of this app is matched by its path from here, one outside by its absolute path.
      include: [
        'src/components/**',
        'src/pages/**',
        'src/hooks/**',
        'src/services/**',
        'src/utils/**',
        'src/lib/**',
        'src/app/**',
        // The shared package's code this app runs, counted as when it was a copy here (ARC-017).
        path.resolve(__dirname, '../platform/src/**'),
      ],
      exclude: [
        '**/*.test.{ts,tsx}',
        '**/*.d.ts',
        'src/test/**',
        path.resolve(__dirname, '../platform/src/test/**'),
      ],
      allowExternal: true,
      // The floor CI enforces through `npm run test:cov` (TST-022 case 12): the
      // numbers measured on 2026-12-28, rounded down, with 90 on the OAuth flow
      // and the HTTP client. Vitest 5 counts every statement and branch of the
      // source, Vitest 3 counted lines, so older numbers do not compare. Raise them as coverage grows; never lower them.
      thresholds: {
        statements: 78,
        branches: 73,
        functions: 74,
        lines: 81,
        'src/utils/oauth*.ts': { statements: 90, branches: 90, functions: 90, lines: 90 },
        'src/services/api/client.ts': { statements: 90, branches: 90, functions: 90, lines: 90 },
      },
    },
  },
})
