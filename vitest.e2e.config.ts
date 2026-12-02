import { defineConfig } from 'vitest/config';

// Tests that drive a real browser. They need the browser of Playwright on this machine, so
// they have a command of their own (`pnpm e2e`) and are not part of `pnpm check`.
export default defineConfig({
  test: {
    include: ['tests/e2e/**/*.e2e.ts'],
    // Builds the command line, which writes the page the browser opens.
    globalSetup: ['tests/go-programs.ts'],
    passWithNoTests: false,
    testTimeout: 30_000,
    hookTimeout: 60_000,
    fileParallelism: false,
  },
});
