import js from '@eslint/js';
import { defineConfig } from 'eslint/config';
import tseslint from 'typescript-eslint';

const NODE_BUILTINS = [
  'node:*',
  'fs',
  'fs/*',
  'path',
  'os',
  'child_process',
  'crypto',
  'http',
  'https',
  'net',
];

export default defineConfig(
  {
    ignores: [
      '**/node_modules/**',
      '**/dist/**',
      'coverage/**',
      'examples/*/source/**',
      '.claude/**',
    ],
  },
  js.configs.recommended,
  tseslint.configs.strictTypeChecked,
  {
    languageOptions: {
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
    },
  },
  {
    // What runs in the browser must not reach the outside world: the explorer is opened from a
    // file and must not make a request at all (M11). The index, search and the command line
    // are written in Go, where `internal/archtest` holds the same line for the core, the
    // pipeline, the queries and the domains (ADR 0010).
    files: ['packages/explorer/src/**/*.ts', 'packages/explorer/client/**/*.ts'],
    rules: {
      'no-restricted-imports': [
        'error',
        { patterns: [{ group: NODE_BUILTINS, message: 'This package must stay browser-safe.' }] },
      ],
      'no-restricted-globals': [
        'error',
        { name: 'fetch', message: 'This package has no network code.' },
        { name: 'XMLHttpRequest', message: 'This package has no network code.' },
        { name: 'WebSocket', message: 'This package has no network code.' },
        { name: 'EventSource', message: 'This package has no network code.' },
        { name: 'process', message: 'This package must stay browser-safe.' },
      ],
    },
  },
  {
    // The one request of the explorer: a question to the server a page was served from by
    // `atlas serve` (ADR 0048). The page of a file has no policy for it. The template test
    // holds the built page to that one call.
    files: ['packages/explorer/client/chat.ts'],
    rules: {
      'no-restricted-globals': [
        'error',
        { name: 'XMLHttpRequest', message: 'This package has no network code.' },
        { name: 'WebSocket', message: 'This package has no network code.' },
        { name: 'EventSource', message: 'This package has no network code.' },
        { name: 'process', message: 'This package must stay browser-safe.' },
      ],
    },
  },
  { files: ['**/*.js'], extends: [tseslint.configs.disableTypeChecked] },
);
