import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, rmSync, statSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { isAbsolute, join } from 'node:path';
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

/** Every file under a directory, with its size and the time it was written; empty when it is none. */
export function filesUnder(directory: string): string[] {
  let entries: string[];
  try {
    entries = readdirSync(directory, { recursive: true, encoding: 'utf8' });
  } catch {
    return [];
  }
  return entries
    .map((entry) => join(directory, entry))
    .filter((file) => statSync(file).isFile())
    .map((file) => `${file} ${String(statSync(file).size)} ${String(statSync(file).mtimeMs)}`)
    .sort();
}

/**
 * Builds the programs, and points XDG_CONFIG_HOME of every program a test runs at a directory of
 * this run: `atlas` keeps a learner's file there (ADR 0097, amended), never in the home of whoever
 * runs the tests. The directory is removed when the run ends, and the run fails when what atlas
 * keeps in the real home changed while it ran.
 */
export default function buildGoPrograms(): () => void {
  const given = process.env['XDG_CONFIG_HOME'];
  const real = join(
    given !== undefined && isAbsolute(given) ? given : join(homedir(), '.config'),
    'context-atlas',
  );
  const before = filesUnder(real).join('\n');
  const home = mkdtempSync(join(tmpdir(), 'atlas-tests-home-'));
  process.env['XDG_CONFIG_HOME'] = home;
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
  return () => {
    rmSync(home, { recursive: true, force: true });
    const after = filesUnder(real).join('\n');
    if (after !== before) {
      throw new Error(
        `The tests changed ${real}, the home of whoever runs them:\nbefore:\n${before}\nafter:\n${after}`,
      );
    }
  };
}
