import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterEach, describe, expect, it } from 'vitest';
import { ATLAS, startTestHome } from '../go-programs.ts';

// ADR 0097, decision 7: the tests run in a home of their own, and fail only when what they ran
// kept a file under HOME although XDG_CONFIG_HOME was set, never for what another program of the
// machine wrote into the real home.

const NAMES = ['HOME', 'XDG_CONFIG_HOME', 'PLAYWRIGHT_BROWSERS_PATH', 'COREPACK_HOME'] as const;
const saved = Object.fromEntries(NAMES.map((name) => [name, process.env[name]]));
const made: string[] = [];

afterEach(() => {
  for (const name of NAMES) {
    const value = saved[name];
    if (value === undefined) Reflect.deleteProperty(process.env, name);
    else process.env[name] = value;
  }
  for (const directory of made.splice(0)) rmSync(directory, { recursive: true, force: true });
});

/** A stand-in for the home of whoever runs the tests, who sets no XDG_CONFIG_HOME. */
function realHome(): string {
  const real = mkdtempSync(join(tmpdir(), 'atlas-real-home-'));
  made.push(real);
  process.env['HOME'] = real;
  delete process.env['XDG_CONFIG_HOME'];
  return real;
}

describe('the home of the tests', () => {
  it('is where every test of this run is', () => {
    expect(process.env['XDG_CONFIG_HOME']).toContain('atlas-tests-home-');
    expect(homedir()).toContain('atlas-tests-home-');
  });

  it('fails nothing when another program writes into the real home', () => {
    const real = realHome();
    const home = startTestHome();
    // Another atlas of the same machine registers a project while the tests run.
    execFileSync(
      'sh',
      [
        '-c',
        'mkdir -p "$1/.config/context-atlas" && echo "{}" > "$1/.config/context-atlas/projects.json"',
        'sh',
        real,
      ],
      { env: { ...process.env, HOME: real } },
    );
    expect(home.finish()).toBeUndefined();
  });

  it('holds atlas to XDG_CONFIG_HOME', () => {
    const real = realHome();
    const home = startTestHome();
    const project = join(home.home, 'project');
    mkdirSync(project);
    execFileSync(ATLAS, ['init', '--dir', project], { stdio: 'pipe' });
    execFileSync(ATLAS, ['projects', 'add', 'p', '--dir', project], { stdio: 'pipe' });
    expect(existsSync(join(home.config, 'context-atlas', 'projects.json'))).toBe(true);
    expect(home.finish()).toBeUndefined();
    expect(existsSync(join(real, '.config'))).toBe(false);
  });

  it('fails the run when something kept a file under HOME', () => {
    realHome();
    const home = startTestHome();
    const ignored = join(home.home, '.config', 'context-atlas');
    mkdirSync(ignored, { recursive: true });
    writeFileSync(join(ignored, 'projects.json'), '{}');
    expect(home.finish()).toMatch(/projects\.json under HOME although XDG_CONFIG_HOME was set/);
  });
});
