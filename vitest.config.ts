import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    include: ['packages/*/test/**/*.test.ts', 'tests/**/*.test.ts'],
    // Builds the Go programs that the tests of `tests/integration` run.
    globalSetup: ['tests/go-programs.ts'],
    passWithNoTests: false,
    // Wiki render checks on big-picture/azure goldens sit near 5s alone; under parallel load
    // the default 5s flakes as TestTimeoutError.
    testTimeout: 20_000,
  },
});
