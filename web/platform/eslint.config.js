import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import jsxA11y from 'eslint-plugin-jsx-a11y'
import tseslint from 'typescript-eslint'
import i18next from 'eslint-plugin-i18next'
import { defineConfig, globalIgnores } from 'eslint/config'

// The apps' rules for the code both of them now import (ARC-017): the same
// copy sinks (UIX-018, UIX-117), a11y and envelope rules.
const copySinks = [
  {
    selector: "CallExpression[callee.name=/^(showSuccess|showError|showInfo|showWarning)$/] > :matches(Literal[raw=/^['\"]/], TemplateLiteral)",
    message: 'Toast copy comes from the catalog: pass t(...) (UIX-018).',
  },
  {
    selector: "CallExpression[callee.object.name='toast'] > :matches(Literal[raw=/^['\"]/], TemplateLiteral)",
    message: 'Toast copy comes from the catalog: pass t(...) (UIX-018).',
  },
]

export default defineConfig([
  globalIgnores(['coverage']),
  {
    files: ['**/*.{ts,tsx}'],
    extends: [
      js.configs.recommended,
      tseslint.configs.recommended,
      reactHooks.configs['recommended-latest'],
      jsxA11y.flatConfigs.recommended,
    ],
    languageOptions: {
      ecmaVersion: 2020,
      globals: globals.browser,
    },
  },
  // Shared code never reaches into an app (ARC-017): no `@/` alias.
  {
    files: ['src/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': ['error', {
        patterns: [{
          regex: '^@/',
          message: 'The platform package cannot import app code; take what it needs as an argument (ARC-017).',
        }],
      }],
    },
  },
  {
    files: ['src/components/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}'],
    plugins: { i18next },
    rules: {
      'no-restricted-syntax': ['error', ...copySinks],
      'i18next/no-literal-string': ['error', {
        mode: 'jsx-only',
        'jsx-attributes': {
          include: ['^(title|subtitle|description|label|placeholder|alt|heading|message|hint|helperText|tooltip|aria-label|aria-description|aria-roledescription|aria-valuetext)$', '^[a-z]+(Label|Text|Title|Message|Description|Placeholder)$'],
        },
        callees: { exclude: ['i18n(ext)?', 't'] },
        words: {
          exclude: ['[0-9!-/:-@[-`{-~]+', '[A-Z_-]+', '^[a-z0-9_./:#?=&-]+$'],
        },
      }],
    },
  },
  {
    files: ['src/lib/**/*.ts', 'src/api/**/*.ts'],
    ignores: ['**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-syntax': ['error', ...copySinks],
    },
  },
])
