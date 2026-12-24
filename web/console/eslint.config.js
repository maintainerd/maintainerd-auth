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
  // dist + coverage are build/test output, so they are not linted.
  globalIgnores(['dist', 'coverage']),
  // Primitives, loading tiers and status messages come from the package
  // (UIX-210); a new copy under src/components/ui fails lint. Dropdown menu
  // content is the console's own, which leaves focus in a dialog an item opened.
  {
    files: ['**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': ['error', {
        paths: [{
          name: '@maintainerd/maintainerd-ui',
          importNames: ['DropdownMenuContent'],
          message: 'Import DropdownMenuContent from @/components/dropdown-menu: it does not take focus back from a dialog one of its items opened.',
        }],
        patterns: [{
          regex: '^@/components/ui/',
          message: 'Import primitives from @maintainerd/maintainerd-ui (UIX-210).',
        }],
      }],
    },
  },
  // The wrapper itself.
  {
    files: ['src/components/dropdown-menu/DropdownMenuContent.tsx'],
    rules: {
      'no-restricted-imports': ['error', {
        patterns: [{
          regex: '^@/components/ui/',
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
          // `if (!res.success)` and `!res.success || !res.data` alike (ARC-017).
          selector: "UnaryExpression[operator='!'][argument.property.name='success']",
          message: 'Use unwrap()/assertSuccess() from services/api/_lib/unwrap instead of checking the envelope by hand (ARC-017).',
        },
      ],
    },
  },
  // Pages and components reach the server through hooks (UIX-014); they may
  // import service types, plus the API config constants and error helpers.
  {
    files: ['src/pages/**/*.{ts,tsx}', 'src/components/**/*.{ts,tsx}'],
    // A page's own hooks folder is the hook layer for that page.
    ignores: ['**/*.test.{ts,tsx}', 'src/pages/**/hooks/**'],
    rules: {
      '@typescript-eslint/no-restricted-imports': ['error', {
        patterns: [{
          // The `@/services` barrel too, which used to slip past (ARC-017).
          regex: '^@/services(?!/api/(config|errors)$)',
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
