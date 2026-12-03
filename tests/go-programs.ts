import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, rmSync, statSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * The index, search and the command line are written in Go (ADR 0010). The tests here that
 * hold the explorer to them run the real programs: `atlas`, and `readpath`, which answers what
 * the read path says for a fixture or a small project. Both are built once, before any test.
 */
const REPOSITORY = fileURLToPath(new URL('../', import.meta.url));
const PROGRAMS = join(REPOSITORY, 'node_modules/.cache/context-atlas');

/** The command line, built from `cmd/atlas`. */
export const ATLAS = join(PROGRAMS, 'atlas');
/** The read path for tests, built from `internal/tools/readpath`. */
export const READ_PATH = join(PROGRAMS, 'readpath');
/** The writer of the large synthetic project, built from `internal/tools/largeproject`. */
export const LARGE_PROJECT = join(PROGRAMS, 'largeproject');

/** Every file under a directory; empty when it is none. */
function filesUnder(directory: string): string[] {
  let entries: string[];
  try {
    entries = readdirSync(directory, { recursive: true, encoding: 'utf8' });
  } catch {
    return [];
  }
  return entries
    .map((entry) => join(directory, entry))
    .filter((file) => statSync(file).isFile())
    .sort();
}

/**
 * Names, where the environment does not, the directories of the programs the tests run that
 * derive them from HOME, as they are before HOME moves: the browsers of Playwright, and the pnpm
 * of Corepack, which would otherwise be looked for in an empty home and downloaded again.
 */
function keepCachesWhereTheyAre(): void {
  const env = process.env;
  const cache =
    process.platform === 'darwin'
      ? join(homedir(), 'Library', 'Caches')
      : process.platform === 'win32'
        ? (env['LOCALAPPDATA'] ?? join(homedir(), 'AppData', 'Local'))
        : (env['XDG_CACHE_HOME'] ?? join(homedir(), '.cache'));
  env['PLAYWRIGHT_BROWSERS_PATH'] ??= join(cache, 'ms-playwright');
  env['COREPACK_HOME'] ??= join(
    env['XDG_CACHE_HOME'] ??
      env['LOCALAPPDATA'] ??
      join(homedir(), process.platform === 'win32' ? join('AppData', 'Local') : '.cache'),
    'node',
    'corepack',
  );
}

/** The home of one run of the tests. */
export interface TestHome {
  /** XDG_CONFIG_HOME of the run. */
  readonly config: string;
  /** HOME of the run. */
  readonly home: string;
  /** Removes the home of the run; says what was kept under its HOME, if anything was. */
  finish(): string | undefined;
}

/**
 * Points XDG_CONFIG_HOME and HOME of this process, and so of every program a test runs, at
 * directories of this run (ADR 0097, decision 7): `atlas` keeps a learner's file and the file of
 * projects under XDG_CONFIG_HOME, never in the home of whoever runs the tests, and no test can
 * reach that home through either variable. What another program of the machine writes into the
 * real home is not the tests' doing and fails nothing. A file kept under the HOME of the run is:
 * atlas ignored XDG_CONFIG_HOME, and would write into the real home of a person who sets it.
 */
export function startTestHome(): TestHome {
  keepCachesWhereTheyAre();
  const root = mkdtempSync(join(tmpdir(), 'atlas-tests-home-'));
  const config = join(root, 'config');
  const home = join(root, 'home');
  mkdirSync(config, { mode: 0o700 });
  mkdirSync(home, { mode: 0o700 });
  process.env['XDG_CONFIG_HOME'] = config;
  process.env['HOME'] = home;
  return {
    config,
    home,
    finish() {
      const kept = filesUnder(join(home, '.config', 'context-atlas'));
      rmSync(root, { recursive: true, force: true });
      return kept.length === 0
        ? undefined
        : `Something kept ${kept.join(', ')} under HOME although XDG_CONFIG_HOME was set: run as a person who sets it, it would have written into their real home.`;
    },
  };
}

/** Builds the programs, and runs the tests in a home of their own (`startTestHome`). */
export default function buildGoPrograms(): () => void {
  mkdirSync(PROGRAMS, { recursive: true });
  execFileSync(
    'go',
    [
      'build',
      '-o',
      `${PROGRAMS}/`,
      './cmd/atlas',
      './internal/tools/readpath',
      './internal/tools/largeproject',
    ],
    {
      cwd: REPOSITORY,
      stdio: 'inherit',
    },
  );
  const home = startTestHome();
  return () => {
    const problem = home.finish();
    if (problem !== undefined) throw new Error(problem);
  };
}
