import js from '@eslint/js'
import playwright from 'eslint-plugin-playwright'
import globals from 'globals'
import tseslint from 'typescript-eslint'
import { defineConfig, globalIgnores } from 'eslint/config'

// The suite's lint (`npm run lint`). The Playwright rules keep specs
// deterministic: no fixed waits, no focused or skipped tests left behind.
export default defineConfig([
  globalIgnores(['.stack', 'test-results', 'playwright-report']),
  {
    files: ['**/*.{ts,mjs,js}'],
    extends: [js.configs.recommended, tseslint.configs.recommended],
    languageOptions: { ecmaVersion: 2023, globals: globals.node },
    // `async ({}, use) => …` is how a Playwright fixture with no dependencies is written.
    rules: { 'no-empty-pattern': ['error', { allowObjectPatternsAsParameters: true }] },
  },
  {
    files: ['tests/**/*.ts'],
    extends: [playwright.configs['flat/recommended']],
    rules: {
      'playwright/no-wait-for-timeout': 'error',
      'playwright/no-focused-test': 'error',
      'playwright/no-skipped-test': ['error', { allowConditional: true }],
      'playwright/no-networkidle': 'error',
      // Route handlers and pollers branch on what the browser sent.
      'playwright/no-conditional-in-test': 'off',
      // Steps assert through helpers in lib/qa (expectExactlyOneWrite, expectAccessible, …).
      'playwright/expect-expect': ['error', { assertFunctionNames: ['expect*'] }],
    },
  },
])
