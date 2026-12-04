import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import reactRefresh from 'eslint-plugin-react-refresh'
import jsxA11y from 'eslint-plugin-jsx-a11y'
import tseslint from 'typescript-eslint'
import { defineConfig, globalIgnores } from 'eslint/config'

export default defineConfig([
  // dist + coverage are build/test output; src/components/ui is vendored shadcn
  // (prebuilt primitives we don't author), so none of them are linted.
  globalIgnores(['dist', 'coverage', 'src/components/ui']),
  {
    files: ['**/*.{ts,tsx}'],
    extends: [
      js.configs.recommended,
      tseslint.configs.recommended,
      reactHooks.configs['recommended-latest'],
      reactRefresh.configs.vite,
      // Keyboard and screen-reader rules for every page (UIX-017).
      jsxA11y.flatConfigs.recommended,
    ],
    languageOptions: {
      ecmaVersion: 2020,
      globals: globals.browser,
    },
  },
  // One service style (UIX-014): the envelope is unwrapped by _lib/unwrap.
  {
    files: ['src/services/api/**/*.ts'],
    ignores: ['src/services/api/_lib/**', '**/*.test.ts'],
    rules: {
      'no-restricted-syntax': ['error',
        {
          selector: "LogicalExpression[operator='&&'][left.property.name='success'][right.property.name='data']",
          message: 'Use unwrap() from services/api/_lib/unwrap instead of checking the envelope by hand (UIX-014).',
        },
        {
          selector: "IfStatement[test.type='UnaryExpression'][test.argument.property.name='success']",
          message: 'Use assertSuccess() from services/api/_lib/unwrap instead of checking the envelope by hand (UIX-014).',
        },
      ],
    },
  },
  // Pages and components reach the server through hooks (UIX-014); they may
  // import service types, plus the API config constants and error helpers.
  {
    files: ['src/pages/**/*.{ts,tsx}', 'src/components/**/*.{ts,tsx}'],
    // Sign-in, sign-out, boot and step-up are protocol flows, not data access;
    // they still call their services directly (UIX-011 / UIX-014 open part).
    ignores: [
      '**/*.test.{ts,tsx}',
      'src/pages/auth/**',
      'src/pages/login/**',
      'src/pages/logout/**',
      'src/components/auth/**',
      'src/components/stepup/**',
      'src/components/navigation/AppTopNav.tsx',
    ],
    rules: {
      '@typescript-eslint/no-restricted-imports': ['error', {
        patterns: [{
          regex: '^@/services/(?!api/(config|errors)$)',
          allowTypeImports: true,
          message: 'Use a hook from @/hooks; pages and components import service types only (UIX-014).',
        }],
      }],
    },
  },
])
