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
    // Never emit source maps in production — they would expose the original
    // TypeScript source and internal structure of the admin console.
    sourcemap: false,
    rollupOptions: {
      output: {
        // Split large third-party dependencies into dedicated vendor chunks so
        // the app shell and lazily-loaded route chunks stay small and the heavy
        // shared libraries are cached independently of app code.
        manualChunks: {
          'react-vendor': ['react', 'react-dom', 'react-router-dom'],
          // The message layer (UIX-018, UIX-117): cached apart from app code.
          'i18n-vendor': ['i18next', 'react-i18next', 'i18next-icu', 'intl-messageformat'],
          // The English catalog: one cacheable chunk, so the entry stays under budget.
          'i18n-catalog': ['./src/i18n/locales/en/index.ts'],
          'data-vendor': ['@tanstack/react-query', '@tanstack/react-table', 'axios'],
          'form-vendor': ['react-hook-form', '@hookform/resolvers', 'yup'],
          'ui-vendor': [
            '@radix-ui/react-avatar', '@radix-ui/react-checkbox', '@radix-ui/react-dialog',
            '@radix-ui/react-dropdown-menu', '@radix-ui/react-label', '@radix-ui/react-popover',
            '@radix-ui/react-select', '@radix-ui/react-separator',
            '@radix-ui/react-slot', '@radix-ui/react-switch', '@radix-ui/react-tabs',
            '@radix-ui/react-tooltip', 'cmdk', 'react-day-picker', 'lucide-react',
            '@tabler/icons-react',
          ],
          'util-vendor': ['date-fns', 'clsx', 'tailwind-merge', 'class-variance-authority'],
        },
      },
    },
  },
  /** Development server configuration */
  server: {
    allowedHosts: ['.auth.maintainerd.local'],
    watch: {
      ignored: ['**/coverage/**'],
    },
    proxy: {
      // Proxy internal API requests to the internal API (port 8080) via nginx
      // during development. nginx routes console-api.auth.maintainerd.local → auth:8080.
      '/api': {
        target: 'https://console-api.auth.maintainerd.local',
        changeOrigin: true,
        secure: false,
        configure: (proxy) => {
          proxy.on('error', (err) => {
            console.log('Proxy error:', err);
          });
        },
      },
      // Proxy public API requests to the public API (port 8081) via nginx during
      // development. nginx routes identity-api.auth.maintainerd.local → auth:8081.
      // Going through this proxy keeps the OAuth bootstrap calls (console client
      // lookup, token exchange, refresh) same-origin so they avoid cross-origin
      // CORS / browser cert-trust issues — mirroring the identity app.
      '/public-api': {
        target: 'https://identity-api.auth.maintainerd.local',
        changeOrigin: true,
        secure: false,
        rewrite: (path) => path.replace(/^\/public-api/, ''),
        configure: (proxy) => {
          proxy.on('error', (err) => {
            console.log('Public proxy error:', err);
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
      // The floor CI enforces through `npm run test:cov` (UIX-019): the numbers
      // measured on 2026-12-28, rounded down, with 90 on the OAuth flow and the
      // HTTP client (TST-022 case 12). Vitest 5 counts every statement and branch
      // of the source, Vitest 3 counted lines, so older numbers do not compare. Raise them as coverage grows; never lower
      // them to make a PR pass.
      thresholds: {
        statements: 68,
        branches: 72,
        functions: 55,
        lines: 70,
        'src/utils/oauthFlow.ts': { statements: 90, branches: 90, functions: 90, lines: 90 },
        'src/services/api/client.ts': { statements: 90, branches: 90, functions: 90, lines: 90 },
      },
    },
  },
})
