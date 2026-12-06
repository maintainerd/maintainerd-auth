import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import reactRefresh from 'eslint-plugin-react-refresh'
import jsxA11y from 'eslint-plugin-jsx-a11y'
import tseslint from 'typescript-eslint'
import i18next from 'eslint-plugin-i18next'
import { defineConfig, globalIgnores } from 'eslint/config'

// Calls whose string argument is copy a person reads (UIX-018).
const copySinks = [
  {
    selector: "CallExpression[callee.name=/^(showSuccess|showError|showInfo|showWarning)$/] > :matches(Literal[raw=/^['\"]/], TemplateLiteral)",
    message: 'Toast copy comes from the catalog: pass t(...) (UIX-018).',
  },
  {
    selector: "CallExpression[callee.object.name='toast'] > :matches(Literal[raw=/^['\"]/], TemplateLiteral)",
    message: 'Toast copy comes from the catalog: pass t(...) (UIX-018).',
  },
  {
    selector: "CallExpression[callee.name=/^set(Error|[A-Z]\\w*(Error|Message|Notice))$/][arguments.length=1] > :matches(Literal[raw=/^['\"]/], TemplateLiteral)",
    message: 'Messages shown to the user come from the catalog: pass t(...) (UIX-018).',
  },
  {
    selector: "CallExpression[callee.property.name=/^(required|email|url|min|max|matches|length|oneOf|notOneOf|typeError|integer|positive|lowercase|uppercase|trim)$/] > :matches(Literal[raw=/^['\"]/], TemplateLiteral)",
    message: 'Validation messages come from the catalog: pass lazyT(...) (UIX-018).',
  },
]

export default defineConfig([
  // dist + coverage are build/test output; src/components/ui is vendored shadcn
  // (prebuilt primitives we don't author), so none of them are linted.
  globalIgnores(['dist', 'coverage', 'src/components/ui']),
  // Primitives come from the package (UIX-210); src/components/ui keeps only
  // what the package does not export, so a new copy there fails lint.
  {
    files: ['**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': ['error', {
        patterns: [{
          regex: '^@/components/ui/(?!(app-splash|route-progress|skeleton-patterns)$)',
          message: 'Import primitives from @maintainerd/maintainerd-ui (UIX-210).',
        }],
      }],
    },
  },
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
    ignores: ['**/*.test.{ts,tsx}'],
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
  // No user-visible literal on any page or shared component (UIX-018): copy
  // comes from the catalog through t(). JSX text and the props a person reads
  // are checked, plus toasts, state messages, validation and object copy.
  {
    files: ['src/pages/**/*.{ts,tsx}', 'src/components/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}'],
    plugins: { i18next },
    rules: {
      'no-restricted-syntax': ['error', ...copySinks, {
        // Copy kept in an object a page renders ({ title: '…' }).
        selector: "Property[key.name=/^(message|title|subtitle|description|label|placeholder|text)$/] > :matches(Literal[value=/[A-Za-z]/], TemplateLiteral)",
        message: 'Copy comes from the catalog: use t(...) (UIX-018).',
      }],
      'i18next/no-literal-string': ['error', {
        mode: 'jsx-only',
        'jsx-attributes': {
          include: ['^(title|subtitle|description|label|placeholder|alt|heading|message|hint|helperText|tooltip|aria-label|aria-description|aria-roledescription|aria-valuetext)$', '^[a-z]+(Label|Text|Title|Message|Description|Placeholder)$'],
        },
        // Form field names and formatter presets, not copy.
        callees: { exclude: ['i18n(ext)?', 't', 'require', 'addEventListener', 'removeEventListener', 'postMessage', 'getElementById', 'dispatch', 'commit', 'includes', 'indexOf', 'endsWith', 'startsWith', 'register', 'watch', 'setValue', 'getValues', 'trigger', 'formatDateTime', 'formatRelative', 'formatNumber'] },
        words: {
          // Defaults (punctuation, CONSTANT_CASE), plus lowercase tokens with no
          // spaces: query keys, routes and enum values compared inside JSX.
          exclude: ['[0-9!-/:-@[-`{-~]+', '[A-Z_-]+', '^[a-z0-9_./:#?=&-]+$'],
        },
      }],
    },
  },
  // The same sinks in services, hooks and lib.
  {
    files: ['src/hooks/**/*.ts', 'src/lib/**/*.ts'],
    ignores: ['**/*.test.{ts,tsx}', 'src/test/**', 'src/pages/**', 'src/components/**'],
    rules: {
      'no-restricted-syntax': ['error', ...copySinks],
    },
  },
])
