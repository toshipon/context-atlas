import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    include: ['packages/*/test/**/*.test.ts', 'tests/**/*.test.ts'],
    // Builds the Go programs that the tests of `tests/integration` run.
    globalSetup: ['tests/go-programs.ts'],
    passWithNoTests: false,
    // The slowest tests take about 1.3 s alone: the first drawing of the containers of the
    // big-picture fixture, whose search for the order that crosses least is kept after it is done
    // once (wikilayout.ts), and the learning conformance, which runs the Go read path. With every
    // file in parallel and `go test ./...` running beside them they took 4.1 s on 2026-12-03, too
    // near the default 5 s; 20 s still ends a test that hangs.
    testTimeout: 20_000,
  },
});
