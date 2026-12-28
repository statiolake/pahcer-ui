import typescriptEslint from '@typescript-eslint/eslint-plugin';
import tsParser from '@typescript-eslint/parser';

export default [
  { ignores: ['**/dist/**'] },
  {
    files: ['**/*.ts'],
  },
  {
    plugins: {
      '@typescript-eslint': typescriptEslint,
    },

    languageOptions: {
      parser: tsParser,
      ecmaVersion: 2022,
      sourceType: 'module',
    },

    rules: {
      '@typescript-eslint/naming-convention': [
        'warn',
        {
          selector: 'import',
          format: ['camelCase', 'PascalCase'],
        },
      ],

      curly: 'warn',
      eqeqeq: ['warn', 'smart'],
      'no-throw-literal': 'warn',
      semi: 'warn',
    },
  },
  {
    files: ['packages/vscode-extension/src/presentation/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['**/infrastructure/**'],
              message: 'Presentation must use the core, not infrastructure.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['packages/vscode-extension/src/infrastructure/**/*.ts'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['**/presentation/**'],
              message: 'Infrastructure must not depend on presentation.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['packages/standalone/src/renderer/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['@pahcer/vscode-extension/**'],
              message: 'The standalone renderer talks to the core through its API only.',
            },
          ],
        },
      ],
    },
  },
];
